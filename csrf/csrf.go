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

	"github.com/faustbrian/go-http-middleware/v2/internal/httpx"
	"github.com/faustbrian/go-http-middleware/v2/internal/origin"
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
	// TrustedOrigins admits unsafe requests from these http(s)://host[:port] origins. Entries and the received Origin
	// are compared after the same browser serialization the cors package uses, so case, default ports and IP-literal
	// spelling do not matter. IPv4 labels or ports with a leading zero, "null" and "*" are rejected; at most 256.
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

const maximumEntries = 256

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
	trusted := make(map[string]bool, len(policy.TrustedOrigins))
	for _, raw := range policy.TrustedOrigins {
		canonical, ok := origin.Configured(raw)
		if !ok || canonical == "null" || !origin.CanonicalPort(raw) {
			return nil, &ConfigError{Field: "trusted origin"}
		}
		trusted[canonical] = true
	}
	protection := http.NewCrossOriginProtection()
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
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := protection.Check(r); err != nil && !trustedOrigin(trusted, r.Header) {
				deny.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

// trustedOrigin reports whether the request carries exactly one Origin whose
// browser serialization is a trusted origin. Trusted origins are checked here
// rather than registered with CrossOriginProtection, which compares raw bytes.
func trustedOrigin(trusted map[string]bool, header http.Header) bool {
	values := header.Values("Origin")
	if len(values) != 1 {
		return false
	}
	canonical, ok := origin.Received(values[0])
	return ok && trusted[canonical]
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
