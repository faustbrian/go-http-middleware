// Package origin serializes HTTP Origin values with the WHATWG URL origin
// rules a browser applies, so that configured allowlists and received Origin
// fields are compared on one normal form. Hosts are lowercase IDNA ASCII,
// IPv6 literals are compressed lowercase hex without embedded IPv4, IPv4
// shorthand, hexadecimal and octal forms become dotted decimal, and default
// ports are dropped. The opaque origin "null" serializes as itself.
package origin

import (
	"errors"
	"math"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"

	"github.com/faustbrian/go-http-middleware/v2/internal/httpx"
)

// MaximumBytes bounds the raw origin bytes that are parsed.
const MaximumBytes = 2_048

// Received serializes a received Origin field value the way a browser would,
// so it can be compared with configured entries on one normal form.
func Received(raw string) (string, bool) { return serialize(raw, false) }

// Configured is Received for policy entries, which also rejects leading-zero
// IPv4 labels: browsers read them as octal, so an entry such as
// 192.168.001.010 would silently allow 192.168.1.8 instead.
func Configured(raw string) (string, bool) { return serialize(raw, true) }

// Exact reports whether raw is already the serialization a browser sends: it
// is a valid configured origin, Configured(raw) returns raw itself, and any
// port has no leading zero. It rejects every other spelling, such as an
// uppercase scheme or host, a default port, a zero-padded port, IPv4
// shorthand or an uncompressed IPv6 literal.
func Exact(raw string) bool {
	canonical, ok := Configured(raw)
	return ok && canonical == raw && CanonicalPort(raw)
}

// CanonicalPort reports whether raw has no port, or a port written as its
// decimal value without leading zeros, which is the only form a browser
// sends. Configured keeps a zero-padded port as written, so an entry such as
// https://example.com:08443 would never match the :8443 a browser sends.
func CanonicalPort(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	port := parsed.Port()
	if port == "" {
		return true
	}
	number, err := strconv.ParseUint(port, 10, 16)
	return err == nil && strconv.FormatUint(number, 10) == port
}

func serialize(raw string, configured bool) (string, bool) {
	if raw == "null" {
		return raw, true
	}
	if len(raw) == 0 {
		return "", false
	}
	if !httpx.ValidFieldValue(raw, MaximumBytes) {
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
