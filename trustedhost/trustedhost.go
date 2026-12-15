// Package trustedhost rejects requests whose Host is not on an explicit
// allowlist. Start with New. It protects code that trusts Host, such as
// absolute URL construction, password-reset links, cache keys and the csrf
// package's Origin fallback, from attacker-chosen Host headers. It checks only
// r.Host. Hosts derived from forwarding headers, such as X-Forwarded-Host read
// through proxy.FromContext, are not checked and must be validated separately.
package trustedhost

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"golang.org/x/net/idna"

	"github.com/faustbrian/go-http-middleware/v2/internal/httpx"
)

// ErrInvalidPolicy identifies invalid trusted-host policy configuration.
var ErrInvalidPolicy = errors.New("trustedhost: invalid policy")

// ConfigError reports an invalid trusted-host policy field.
type ConfigError struct {
	// Field names the invalid policy field without echoing its configured value.
	Field string
}

// Error formats the policy-field diagnostic; constructors use fixed field labels.
func (e *ConfigError) Error() string { return fmt.Sprintf("trustedhost: invalid %s", e.Field) }

// Unwrap exposes ErrInvalidPolicy for errors.Is.
func (e *ConfigError) Unwrap() error { return ErrInvalidPolicy }

// Policy is copied during construction.
type Policy struct {
	// Hosts lists accepted hosts: a domain name, an IPv4 address or a bracketed IPv6 address, optionally with a
	// port, or "*.domain" for every subdomain of domain but not domain itself. An entry without a port accepts any
	// port. Domains are compared case-insensitively after IDNA conversion. At least one and at most 256 entries.
	Hosts []string
}

type entry struct {
	host     string
	port     string
	wildcard bool
}

const (
	maximumEntries = 256
	// maximumHostLength is the DNS name limit (RFC 1035 section 2.3.4).
	maximumHostLength = 253
	// maximumLabelLength is the DNS label limit (RFC 1035 section 2.3.4).
	maximumLabelLength = 63
)

// New validates the allowlist and returns middleware that, without calling the
// next handler, answers a missing or syntactically invalid Host with a fixed
// 400 Bad Request and a well-formed but unlisted Host with a fixed 421
// Misdirected Request (RFC 9110 section 15.5.20). A valid Host is a bracketed
// IPv6 address or dot-separated letter-digit-hyphen labels of 1 to 63 bytes,
// 253 bytes in all, with an optional trailing dot and an optional port.
func New(policy Policy) (func(http.Handler) http.Handler, error) {
	if len(policy.Hosts) == 0 || len(policy.Hosts) > maximumEntries {
		return nil, &ConfigError{Field: "hosts"}
	}
	entries := make([]entry, 0, len(policy.Hosts))
	for _, raw := range policy.Hosts {
		parsed, ok := parseEntry(raw)
		if !ok {
			return nil, &ConfigError{Field: "host"}
		}
		entries = append(entries, parsed)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, port, ok := splitHostPort(r.Host)
			if !ok || !validName(host) {
				httpx.SafeError(w, http.StatusBadRequest, "invalid host\n")
				return
			}
			if !allowed(entries, strings.ToLower(host), port) {
				httpx.SafeError(w, http.StatusMisdirectedRequest, "unrecognized host\n")
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

func parseEntry(raw string) (entry, bool) {
	wildcard := strings.HasPrefix(raw, "*.")
	host, port, ok := splitHostPort(strings.TrimPrefix(raw, "*."))
	if !ok || (wildcard && strings.HasPrefix(host, "[")) {
		return entry{}, false
	}
	if wildcard && !strings.Contains(host, ".") {
		return entry{}, false
	}
	if !strings.HasPrefix(host, "[") {
		if _, err := netip.ParseAddr(host); err != nil || wildcard {
			ascii, err := idna.Lookup.ToASCII(host)
			if err != nil || !validName(ascii) || strings.HasSuffix(ascii, ".") {
				return entry{}, false
			}
			host = strings.ToLower(ascii)
		}
	}
	return entry{host: host, port: port, wildcard: wildcard}, true
}

// splitHostPort separates an optional decimal port and returns IPv6 hosts in
// canonical bracketed form.
func splitHostPort(value string) (string, string, bool) {
	if value == "" {
		return "", "", false
	}
	host, port := value, ""
	if strings.HasPrefix(value, "[") {
		end := strings.IndexByte(value, ']')
		if end < 0 {
			return "", "", false
		}
		host = value[1:end]
		switch rest := value[end+1:]; {
		case rest == "":
		case strings.HasPrefix(rest, ":"):
			port = rest[1:]
			if port == "" {
				return "", "", false
			}
		default:
			return "", "", false
		}
		address, err := netip.ParseAddr(host)
		if err != nil || !address.Is6() || address.Zone() != "" {
			return "", "", false
		}
		host = "[" + address.String() + "]"
	} else if index := strings.LastIndexByte(value, ':'); index >= 0 {
		var err error
		if host, port, err = net.SplitHostPort(value); err != nil || host == "" || port == "" {
			return "", "", false
		}
	}
	if port != "" {
		if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
			return "", "", false
		}
		port = strings.TrimLeft(port, "0")
	}
	return host, port, true
}

// validName reports whether host is a canonical bracketed IPv6 address or a
// DNS name of letter-digit-hyphen labels (RFC 1123 section 2.1), allowing one
// trailing dot. Every label, including those a wildcard entry would match, is
// checked, so no unchecked bytes can sit in front of a wildcard suffix.
func validName(host string) bool {
	if strings.HasPrefix(host, "[") {
		return true // splitHostPort already parsed and re-serialized it.
	}
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > maximumHostLength {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > maximumLabelLength {
			return false
		}
		for index := range len(label) {
			char := label[index]
			letter := 'a' <= char && char <= 'z' || 'A' <= char && char <= 'Z'
			if !letter && (char < '0' || char > '9') && char != '-' {
				return false
			}
		}
	}
	return true
}

func allowed(entries []entry, host, port string) bool {
	for _, candidate := range entries {
		if candidate.port != "" && candidate.port != port {
			continue
		}
		if candidate.wildcard {
			if strings.HasSuffix(host, "."+candidate.host) && len(host) > len(candidate.host)+1 {
				return true
			}
			continue
		}
		if host == candidate.host {
			return true
		}
	}
	return false
}
