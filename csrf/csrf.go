// Package csrf rejects cross-origin state-changing browser requests by wrapping
// net/http's CrossOriginProtection. Start with New. It follows the OWASP CSRF
// Prevention Cheat Sheet's Fetch Metadata policy: Sec-Fetch-Site decides when
// present, and the Origin header compared with Host is the fallback. Requests
// with neither header pass, which is net/http's default rather than OWASP's
// recommendation for sensitive endpoints. It needs no session or token state,
// and it is not authentication or CORS.
package csrf

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"

	"github.com/faustbrian/go-http-middleware/v2/internal/httpx"
)

// ErrInvalidPolicy identifies invalid CSRF policy configuration.
var ErrInvalidPolicy = errors.New("csrf: invalid policy")

// ConfigError reports an invalid CSRF policy field.
type ConfigError struct {
	// Field names the invalid policy field without echoing its configured value.
	Field string
}

// Error formats the policy-field diagnostic; constructors use fixed field labels.
func (e *ConfigError) Error() string { return fmt.Sprintf("csrf: invalid %s", e.Field) }

// Unwrap exposes ErrInvalidPolicy for errors.Is.
func (e *ConfigError) Unwrap() error { return ErrInvalidPolicy }

// Policy is copied during construction; Deny is borrowed.
type Policy struct {
	// TrustedOrigins admits unsafe requests whose Origin header equals one entry exactly. Each entry must be the
	// browser serialization lowercase http(s)://host[:port] with no default port, path or user information; at most 256.
	TrustedOrigins []string
	// BypassPatterns are net/http ServeMux patterns, such as "POST /webhooks/{id}", whose direct matches skip the
	// check entirely. Use them only for endpoints that accept no ambient credentials (cookies, HTTP authentication or
	// client certificates) and authenticate callers explicitly, such as signed webhooks; a credentialed cross-origin
	// API belongs in TrustedOrigins. A trailing slash or a method-less pattern bypasses a whole subtree or every
	// method, so "/" or "POST /" disables protection for the whole site. At most 256.
	BypassPatterns []string
	// Deny handles rejected requests; nil writes a fixed 403 Forbidden. It runs synchronously and panics propagate.
	Deny http.Handler
}

const (
	maximumEntries      = 256
	maximumOriginLength = 2_048
)

// New validates the policy and returns middleware that rejects unsafe-method
// requests (anything except GET, HEAD and OPTIONS) that a browser marks as
// cross-origin. Sec-Fetch-Site same-origin or none is allowed, and same-site or
// cross-site is rejected. Without Sec-Fetch-Site, an Origin whose host differs
// from the request Host is rejected; run trustedhost before this middleware so
// that Host comparison only ever sees an expected host. Safe methods always pass
// and must not change state. No request body is read.
func New(policy Policy) (func(http.Handler) http.Handler, error) {
	if len(policy.TrustedOrigins) > maximumEntries {
		return nil, &ConfigError{Field: "trusted origins"}
	}
	if len(policy.BypassPatterns) > maximumEntries {
		return nil, &ConfigError{Field: "bypass patterns"}
	}
	protection := http.NewCrossOriginProtection()
	for _, origin := range policy.TrustedOrigins {
		if !canonicalOrigin(origin) {
			return nil, &ConfigError{Field: "trusted origin"}
		}
		if err := protection.AddTrustedOrigin(origin); err != nil {
			return nil, &ConfigError{Field: "trusted origin"}
		}
	}
	for _, pattern := range policy.BypassPatterns {
		if !addBypass(protection, pattern) {
			return nil, &ConfigError{Field: "bypass pattern"}
		}
	}
	deny := policy.Deny
	if deny == nil {
		deny = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			httpx.SafeError(w, http.StatusForbidden, "cross-origin request denied\n")
		})
	}
	protection.SetDenyHandler(deny)
	return protection.Handler, nil
}

// addBypass reports whether ServeMux accepted the pattern; it panics on
// malformed or conflicting patterns, which become a configuration error here.
func addBypass(protection *http.CrossOriginProtection, pattern string) (accepted bool) {
	if pattern == "" {
		return false
	}
	defer func() {
		if recover() != nil {
			accepted = false
		}
	}()
	protection.AddInsecureBypassPattern(pattern)
	return true
}

// canonicalOrigin reports whether raw is already the serialization a browser
// sends in Origin. CrossOriginProtection compares origins byte for byte, so any
// other spelling of an allowed origin would never match and is rejected.
func canonicalOrigin(raw string) bool {
	if raw == "" || len(raw) > maximumOriginLength {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.Opaque != "" ||
		parsed.Path != "" || parsed.RawPath != "" || parsed.ForceQuery || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	hostname, port := parsed.Hostname(), parsed.Port()
	if hostname == "" || strings.HasSuffix(parsed.Host, ":") ||
		(parsed.Scheme == "http" && port == "80") || (parsed.Scheme == "https" && port == "443") {
		return false
	}
	if port != "" {
		if number, err := strconv.ParseUint(port, 10, 16); err != nil || strconv.FormatUint(number, 10) != port {
			return false
		}
	}
	host := hostname
	if strings.HasPrefix(parsed.Host, "[") {
		address, err := netip.ParseAddr(hostname)
		if err != nil || !address.Is6() || address.Is4In6() || address.Zone() != "" {
			return false
		}
		host = "[" + address.String() + "]"
	} else if lastLabelNumeric(hostname) {
		address, err := netip.ParseAddr(hostname)
		if err != nil || !address.Is4() {
			return false
		}
	} else if ascii, err := idna.Lookup.ToASCII(hostname); err != nil || ascii != hostname || strings.ToLower(hostname) != hostname {
		return false
	}
	serialized := parsed.Scheme + "://" + host
	if port != "" {
		serialized += ":" + port
	}
	return serialized == raw
}

// lastLabelNumeric reports whether a browser's URL parser would treat host as
// an IPv4 address, which it then serializes in dotted decimal.
func lastLabelNumeric(host string) bool {
	trimmed := strings.TrimSuffix(host, ".")
	last := trimmed[strings.LastIndexByte(trimmed, '.')+1:]
	return last != "" && (strings.Trim(last, "0123456789") == "" || strings.HasPrefix(strings.ToLower(last), "0x"))
}
