// Package cors implements the server-facing portion of the Fetch CORS
// protocol under the repository-pinned Fetch authority, not a full browser
// implementation. Start with New; configured lists are copied, dynamic origin
// callbacks borrowed. CORS controls browser visibility, not authentication,
// request execution or CSRF protection; ordinary denied origins still reach next.
package cors

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"

	"github.com/faustbrian/go-http-middleware/v2/internal/httpx"
)

// ErrInvalidPolicy identifies invalid CORS policy configuration.
var ErrInvalidPolicy = errors.New("cors: invalid policy")

// ConfigError reports an invalid CORS policy field.
type ConfigError struct {
	// Field names the invalid policy field without echoing its configured value.
	Field string
}

// Error formats the policy-field diagnostic; constructors use fixed field labels.
func (e *ConfigError) Error() string { return fmt.Sprintf("cors: invalid %s", e.Field) }

// Unwrap exposes ErrInvalidPolicy for errors.Is.
func (e *ConfigError) Unwrap() error { return ErrInvalidPolicy }

// Policy is normalized and copied during construction.
type Policy struct {
	// AllowedOrigins is copied into canonical http/https/null origins or wildcard; empty denies unless AllowOrigin admits.
	AllowedOrigins []string
	// AllowOrigin is borrowed synchronous caller policy for unmatched origins; errors deny, panics propagate, context is advisory.
	AllowOrigin func(context.Context, string) (bool, error)
	// AllowedMethods is copied, case-sensitive; empty defaults to GET/HEAD. Credentialed wildcard is rejected.
	AllowedMethods []string
	// AllowedHeaders is copied, case-insensitive; credentialed wildcard is rejected.
	AllowedHeaders []string
	// ExposedHeaders is copied and emitted in configured order; credentialed wildcard is rejected.
	ExposedHeaders []string
	// AllowCredentials emits true and prohibits configured wildcards; it does not authenticate requests.
	AllowCredentials bool
	// AllowPrivateNetwork opts into the private-network preflight extension, not general Fetch conformance.
	AllowPrivateNetwork bool
	// MaxAgeSeconds is in [0,86400]; zero omits the header.
	MaxAgeSeconds int
	// PassPreflight forwards accepted preflights instead of ending with 204.
	PassPreflight bool
	// MaxHeaderValues defaults to 64, maximum 256; caps each configured list and selected preflight items.
	MaxHeaderValues int
	// MaxHeaderBytes defaults to 8192, maximum 1 MiB; caps relevant incoming CORS field bytes, not all headers.
	MaxHeaderBytes int
}

type compiled struct {
	origins         map[string]bool
	wildcard        bool
	dynamic         func(context.Context, string) (bool, error)
	methods         map[string]bool
	methodsWildcard bool
	headers         map[string]bool
	headersWildcard bool
	exposed         string
	credentials     bool
	privateNetwork  bool
	maxAge          int
	pass            bool
	maxValues       int
	maxBytes        int
}

const maximumRawOriginBytes = 2_048

// New canonicalizes configured origins and validates wildcard/credential policy.
// Malformed/denied preflights short circuit; ordinary requests with those origins
// continue without granting CORS access. Wildcard also admits opaque null origin;
// without wildcard, an exact entry or approving dynamic callback can admit null.
// Dynamic callback
// errors deny and panics propagate; callbacks run synchronously with advisory
// context, without imposed latency or concurrency safety. No request body is read.
func New(policy Policy) (func(http.Handler) http.Handler, error) {
	configuration, err := compile(policy)
	if err != nil {
		return nil, err
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			preflight := r.Method == http.MethodOptions &&
				len(r.Header.Values("Access-Control-Request-Method")) != 0
			if corsHeaderBytes(r.Header) > configuration.maxBytes {
				if preflight {
					httpx.SafeError(w, http.StatusBadRequest, "invalid CORS preflight\n")
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			originValues := r.Header.Values("Origin")
			if len(originValues) == 0 {
				next.ServeHTTP(w, r)
				return
			}
			if !configuration.wildcard {
				httpx.AddVary(w.Header(), "Origin")
			}
			if len(originValues) != 1 || len(originValues) > configuration.maxValues {
				if preflight {
					httpx.SafeError(w, http.StatusBadRequest, "invalid CORS preflight\n")
					return
				}
				serveVary(next, w, r, configuration.wildcard)
				return
			}
			origin, ok := canonicalOrigin(originValues[0])
			if !ok {
				if preflight {
					httpx.SafeError(w, http.StatusBadRequest, "invalid CORS preflight\n")
					return
				}
				serveVary(next, w, r, configuration.wildcard)
				return
			}
			allowed := configuration.wildcard
			if configuration.origins[origin] {
				allowed = true
			}
			if !allowed && configuration.dynamic != nil {
				accepted, dynamicErr := configuration.dynamic(r.Context(), origin)
				allowed = dynamicErr == nil && accepted
			}
			if !allowed {
				if preflight {
					httpx.SafeError(w, http.StatusForbidden, "CORS preflight denied\n")
					return
				}
				serveVary(next, w, r, configuration.wildcard)
				return
			}
			allowOrigin := origin
			if configuration.wildcard {
				allowOrigin = "*"
			}
			apply := func(header http.Header) {
				if !configuration.wildcard {
					httpx.AddVary(header, "Origin")
				}
				header.Set("Access-Control-Allow-Origin", allowOrigin)
				if configuration.credentials {
					header.Set("Access-Control-Allow-Credentials", "true")
				}
				if configuration.exposed != "" {
					header.Set("Access-Control-Expose-Headers", configuration.exposed)
				}
			}
			apply(w.Header())
			if !preflight {
				next.ServeHTTP(httpx.WithPolicy(w, apply), r)
				return
			}
			if !configuration.preflight(w, r) {
				return
			}
			if configuration.pass {
				next.ServeHTTP(httpx.WithPolicy(w, apply), r)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}, nil
}

func serveVary(next http.Handler, w http.ResponseWriter, r *http.Request, wildcard bool) {
	if wildcard {
		next.ServeHTTP(w, r)
		return
	}
	apply := func(header http.Header) { httpx.AddVary(header, "Origin") }
	next.ServeHTTP(httpx.WithPolicy(w, apply), r)
}

func compile(policy Policy) (compiled, error) {
	result := compiled{origins: map[string]bool{}, methods: map[string]bool{}, headers: map[string]bool{}, dynamic: policy.AllowOrigin, credentials: policy.AllowCredentials, privateNetwork: policy.AllowPrivateNetwork, maxAge: policy.MaxAgeSeconds, pass: policy.PassPreflight, maxValues: policy.MaxHeaderValues, maxBytes: policy.MaxHeaderBytes}
	if result.maxValues == 0 {
		result.maxValues = 64
	}
	if result.maxBytes == 0 {
		result.maxBytes = 8192
	}
	if result.maxValues < 1 || result.maxValues > 256 || policy.MaxAgeSeconds < 0 || policy.MaxAgeSeconds > 86400 {
		return compiled{}, &ConfigError{Field: "limit"}
	}
	if result.maxBytes < 1 || result.maxBytes > 1<<20 {
		return compiled{}, &ConfigError{Field: "header bytes"}
	}
	if len(policy.AllowedOrigins) > result.maxValues || len(policy.AllowedMethods) > result.maxValues || len(policy.AllowedHeaders) > result.maxValues || len(policy.ExposedHeaders) > result.maxValues {
		return compiled{}, &ConfigError{Field: "values"}
	}
	for _, origin := range policy.AllowedOrigins {
		if origin == "*" {
			result.wildcard = true
			continue
		}
		canonical, ok := canonicalConfiguredOrigin(origin)
		if !ok {
			return compiled{}, &ConfigError{Field: "origin"}
		}
		result.origins[canonical] = true
	}
	if result.wildcard && policy.AllowCredentials {
		return compiled{}, &ConfigError{Field: "credentialed wildcard"}
	}
	methods := policy.AllowedMethods
	if len(methods) == 0 {
		methods = []string{http.MethodGet, http.MethodHead}
	}
	for _, method := range methods {
		if !validToken(method) {
			return compiled{}, &ConfigError{Field: "method"}
		}
		if method == "*" {
			result.methodsWildcard = true
		} else {
			result.methods[method] = true
		}
	}
	for _, header := range policy.AllowedHeaders {
		if !validToken(header) {
			return compiled{}, &ConfigError{Field: "header"}
		}
		if header == "*" {
			result.headersWildcard = true
		} else {
			result.headers[strings.ToLower(header)] = true
		}
	}
	for _, header := range policy.ExposedHeaders {
		if !validToken(header) {
			return compiled{}, &ConfigError{Field: "exposed header"}
		}
	}
	if policy.AllowCredentials && (result.methodsWildcard || result.headersWildcard || contains(policy.ExposedHeaders, "*")) {
		return compiled{}, &ConfigError{Field: "credentialed wildcard"}
	}
	result.exposed = strings.Join(policy.ExposedHeaders, ", ")
	return result, nil
}

func (c compiled) preflight(w http.ResponseWriter, r *http.Request) bool {
	httpx.AddVary(w.Header(), "Access-Control-Request-Method", "Access-Control-Request-Headers")
	methodValue, _, _ := singular(r.Header, "Access-Control-Request-Method", 128)
	if !validToken(methodValue) {
		clearCORS(w.Header())
		httpx.SafeError(w, http.StatusBadRequest, "invalid CORS preflight\n")
		return false
	}
	method := methodValue
	if !c.methodsWildcard && !c.methods[method] {
		clearCORS(w.Header())
		httpx.SafeError(w, http.StatusForbidden, "CORS preflight denied\n")
		return false
	}
	requestedValues := r.Header.Values("Access-Control-Request-Headers")
	requested := splitHeaderList(requestedValues, c.maxValues, c.maxBytes)
	if requested == nil && len(requestedValues) != 0 {
		clearCORS(w.Header())
		httpx.SafeError(w, http.StatusBadRequest, "invalid CORS preflight\n")
		return false
	}
	for _, header := range requested {
		if !c.headersWildcard && !c.headers[strings.ToLower(header)] {
			clearCORS(w.Header())
			httpx.SafeError(w, http.StatusForbidden, "CORS preflight denied\n")
			return false
		}
	}
	w.Header().Set("Access-Control-Allow-Methods", method)
	if len(requested) != 0 {
		w.Header().Set("Access-Control-Allow-Headers", strings.Join(requested, ", "))
	}
	if c.maxAge != 0 {
		w.Header().Set("Access-Control-Max-Age", strconv.Itoa(c.maxAge))
	}
	privateValue, privatePresent, privateValid := singular(r.Header, "Access-Control-Request-Private-Network", 8)
	if !privateValid {
		clearCORS(w.Header())
		httpx.SafeError(w, http.StatusBadRequest, "invalid CORS preflight\n")
		return false
	}
	if privatePresent && privateValue == "true" {
		if !c.privateNetwork {
			clearCORS(w.Header())
			httpx.SafeError(w, http.StatusForbidden, "CORS private network denied\n")
			return false
		}
		w.Header().Set("Access-Control-Allow-Private-Network", "true")
	}
	if privatePresent && privateValue != "true" {
		clearCORS(w.Header())
		httpx.SafeError(w, http.StatusBadRequest, "invalid CORS preflight\n")
		return false
	}
	return true
}
func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func singular(header http.Header, name string, maximum int) (string, bool, bool) {
	values := header.Values(name)
	if len(values) == 0 {
		return "", false, true
	}
	if len(values) != 1 {
		return "", true, false
	}
	value := strings.TrimSpace(values[0])
	if value == "" || len(value) > maximum || strings.Contains(value, ",") {
		return "", true, false
	}
	return value, true, true
}

// canonicalOrigin serializes a received Origin value the way a browser would.
func canonicalOrigin(raw string) (string, bool) { return serializeOrigin(raw, false) }

// canonicalConfiguredOrigin is canonicalOrigin for policy entries, which also
// rejects leading-zero IPv4 labels: browsers read them as octal, so an entry
// such as 192.168.001.010 would silently allow 192.168.1.8 instead.
func canonicalConfiguredOrigin(raw string) (string, bool) { return serializeOrigin(raw, true) }

func serializeOrigin(raw string, configured bool) (string, bool) {
	if raw == "null" {
		return raw, true
	}
	if len(raw) == 0 {
		return "", false
	}
	if !httpx.ValidFieldValue(raw, maximumRawOriginBytes) {
		return "", false
	}
	if strings.TrimSpace(raw) != raw {
		return "", false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if parsed.User != nil || parsed.Opaque != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Path != "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", false
	}
	host, ok := canonicalHost(parsed.Host, parsed.Hostname(), configured)
	if !ok {
		return "", false
	}
	port := parsed.Port()
	if strings.HasSuffix(parsed.Host, ":") {
		return "", false
	}
	if port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return "", false
		}
	}
	if (parsed.Scheme == "http" && port == "80") || (parsed.Scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	return parsed.Scheme + "://" + host, true
}

// canonicalHost returns the WHATWG URL host serialization a browser places in
// Origin: bracketed IPv6 in compressed lowercase hex without embedded IPv4,
// IPv4 in dotted decimal after the shorthand, hexadecimal and octal forms are
// parsed, and other hosts as lowercase IDNA ASCII. A host whose last label is
// numeric must be a valid IPv4 address, as the URL parser requires.
func canonicalHost(authority, hostname string, rejectOctal bool) (string, bool) {
	if hostname == "" {
		return "", false
	}
	if strings.HasPrefix(authority, "[") {
		address, err := netip.ParseAddr(hostname)
		if err != nil || !address.Is6() || address.Zone() != "" {
			return "", false
		}
		return "[" + serializeIPv6(address.As16()) + "]", true
	}
	ascii, err := idna.Lookup.ToASCII(hostname)
	if err != nil {
		return "", false
	}
	ascii = strings.ToLower(ascii)
	if !endsInNumber(ascii) {
		return ascii, true
	}
	if rejectOctal && hasOctalLabel(ascii) {
		return "", false
	}
	return parseIPv4(ascii)
}

// hasOctalLabel reports whether an IPv4 host has a label with a leading zero
// that the URL parser would read as octal.
func hasOctalLabel(host string) bool {
	for _, label := range ipv4Labels(host) {
		if len(label) > 1 && label[0] == '0' && label[1] != 'x' {
			return true
		}
	}
	return false
}

// ipv4Labels splits a host on dots, dropping one trailing empty label.
func ipv4Labels(host string) []string {
	labels := strings.Split(host, ".")
	if len(labels) > 1 && labels[len(labels)-1] == "" {
		labels = labels[:len(labels)-1]
	}
	return labels
}

func endsInNumber(host string) bool {
	labels := ipv4Labels(host)
	last := labels[len(labels)-1]
	if last == "" {
		return false
	}
	if strings.Trim(last, "0123456789") == "" {
		return true
	}
	_, ok := parseIPv4Number(last)
	return ok
}

func parseIPv4(host string) (string, bool) {
	labels := ipv4Labels(host)
	if len(labels) > 4 {
		return "", false
	}
	numbers := make([]uint64, len(labels))
	for index, label := range labels {
		number, ok := parseIPv4Number(label)
		if !ok {
			return "", false
		}
		numbers[index] = number
	}
	last := len(numbers) - 1
	for _, number := range numbers[:last] {
		if number > 255 {
			return "", false
		}
	}
	if numbers[last] >= 1<<(8*(5-len(numbers))) {
		return "", false
	}
	address := numbers[last]
	for index, number := range numbers[:last] {
		address += number << (8 * (3 - index))
	}
	octets := make([]string, 4)
	for index := range octets {
		octets[index] = strconv.FormatUint(address>>(8*(3-index))&0xff, 10)
	}
	return strings.Join(octets, "."), true
}

func parseIPv4Number(label string) (uint64, bool) {
	if label == "" {
		return 0, false
	}
	base := 10
	switch {
	case strings.HasPrefix(label, "0x") || strings.HasPrefix(label, "0X"):
		label, base = label[2:], 16
	case len(label) > 1 && label[0] == '0':
		label, base = label[1:], 8
	}
	if label == "" {
		return 0, true
	}
	// Check every digit first: ParseUint reports ErrRange before it reaches a
	// later invalid character, which would turn a domain label into a number.
	digits := "0123456789"
	switch base {
	case 8:
		digits = "01234567"
	case 16:
		digits = "0123456789abcdefABCDEF"
	}
	if strings.Trim(label, digits) != "" {
		return 0, false
	}
	number, err := strconv.ParseUint(label, base, 64)
	if errors.Is(err, strconv.ErrRange) {
		// An in-syntax value too large for uint64 is still a number; the
		// caller rejects it as out of range.
		return math.MaxUint64, true
	}
	if err != nil {
		return 0, false
	}
	return number, true
}

// serializeIPv6 compresses the first longest run of two or more zero pieces
// and never uses embedded IPv4 notation, as the WHATWG URL serializer does.
func serializeIPv6(address [16]byte) string {
	var pieces [8]uint16
	for index := range pieces {
		pieces[index] = uint16(address[2*index])<<8 | uint16(address[2*index+1])
	}
	compressStart, compressLength := -1, 1
	for start := 0; start < len(pieces); {
		if pieces[start] != 0 {
			start++
			continue
		}
		end := start
		for end < len(pieces) && pieces[end] == 0 {
			end++
		}
		if end-start > compressLength {
			compressStart, compressLength = start, end-start
		}
		start = end
	}
	var builder strings.Builder
	for index := 0; index < len(pieces); index++ {
		if index == compressStart {
			builder.WriteString("::")
			index += compressLength - 1
			continue
		}
		if index != 0 && index != compressStart+compressLength {
			builder.WriteByte(':')
		}
		builder.WriteString(strconv.FormatUint(uint64(pieces[index]), 16))
	}
	return builder.String()
}

func splitHeaderList(values []string, maximum, maxBytes int) []string {
	var result []string
	remaining := maxBytes
	for _, line := range values {
		parts, ok := httpx.SplitDelimited(line, ',', remaining, maximum-len(result))
		if !ok {
			return nil
		}
		remaining -= len(line)
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" || !validToken(part) {
				return nil
			}
			result = append(result, http.CanonicalHeaderKey(part))
		}
	}
	return result
}

func corsHeaderBytes(header http.Header) int {
	total := 0
	for _, name := range []string{"Origin", "Access-Control-Request-Method", "Access-Control-Request-Headers", "Access-Control-Request-Private-Network"} {
		for _, value := range header.Values(name) {
			total += len(value)
		}
	}
	return total
}
func validToken(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	for _, char := range value {
		if !strings.ContainsRune("!#$%&'*+-.^_`|~0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", char) {
			return false
		}
	}
	return true
}
func clearCORS(header http.Header) {
	for _, name := range []string{"Access-Control-Allow-Origin", "Access-Control-Allow-Credentials", "Access-Control-Expose-Headers", "Access-Control-Allow-Methods", "Access-Control-Allow-Headers", "Access-Control-Max-Age", "Access-Control-Allow-Private-Network"} {
		header.Del(name)
	}
}
