// Package trustedhost rejects requests whose Host is not on an explicit
// allowlist. Start with New. It protects code that trusts Host, such as
// absolute URL construction, password-reset links, cache keys and the csrf
// package's Origin fallback, from attacker-chosen Host headers. It reads only
// the request target host and does not consult forwarding headers.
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
)

// New validates the allowlist and returns middleware that answers a request
// whose Host is missing or unlisted with a fixed 421 Misdirected Request
// (RFC 9110 section 15.5.20) without calling the next handler.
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
			if !allowed(entries, r.Host) {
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
			if err != nil || ascii == "" || len(ascii) > maximumHostLength || strings.Contains(ascii, "*") {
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

func allowed(entries []entry, requestHost string) bool {
	host, port, ok := splitHostPort(requestHost)
	if !ok {
		return false
	}
	host = strings.ToLower(host)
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
