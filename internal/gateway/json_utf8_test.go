package gateway

import (
	"bytes"
	"encoding/json"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

// jsonWithInvalidUTF8Normalized compares a hand-written JSON encoding with
// encoding/json's, allowing only equivalent JSON encodings of non-ASCII
// Unicode: Go 1.27's encoding/json writes a literal U+FFFD for an invalid
// UTF-8 byte while the hand writers escape it as \ufffd, and either may
// write other non-ASCII code points literally or as \u escapes (surrogate
// pairs included). Both sides must first be valid UTF-8 JSON (or valid JSON
// data payloads in an SSE line); invalid JSON and strings such as "\\ufffd"
// are left exactly as they are.
func jsonWithInvalidUTF8Normalized(b []byte) []byte {
	if json.Valid(b) {
		return normalizeJSONStringEscapes(b)
	}
	if !bytes.Contains(b, []byte("data:")) {
		return b
	}
	var out []byte
	for rest := b; len(rest) > 0; {
		nl := bytes.IndexByte(rest, '\n')
		line, next := rest, []byte(nil)
		if nl >= 0 {
			line, next = rest[:nl], rest[nl+1:]
		}
		end := len(line)
		var endingStart int
		if end > 0 && line[end-1] == '\r' {
			end--
		}
		endingStart = end
		if bytes.HasPrefix(line[:end], []byte("data:")) {
			j := len("data:")
			for j < end && (line[j] == ' ' || line[j] == '\t') {
				j++
			}
			payload := line[j:end]
			if json.Valid(payload) {
				out = append(out, line[:j]...)
				out = append(out, normalizeJSONStringEscapes(payload)...)
				out = append(out, line[endingStart:]...)
				if nl >= 0 {
					out = append(out, '\n')
				}
				rest = next
				continue
			}
		}
		if nl >= 0 {
			out = append(out, line...)
			out = append(out, '\n')
		} else {
			out = append(out, line...)
		}
		rest = next
	}
	return out
}

// normalizeJSONStringEscapes rewrites non-ASCII \u escapes in the strings of
// valid JSON b as literal UTF-8, combining valid surrogate pairs. Other
// escapes and all ASCII spellings remain byte for byte as written.
func normalizeJSONStringEscapes(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		if b[i] != '"' {
			out = append(out, b[i])
			i++
			continue
		}
		out = append(out, '"')
		i++
		for i < len(b) {
			c := b[i]
			if c == '"' {
				out = append(out, '"')
				i++
				break
			}
			if c != '\\' {
				out = append(out, c)
				i++
				continue
			}
			if i+1 >= len(b) {
				out = append(out, b[i:]...)
				i = len(b)
				break
			}
			if b[i+1] == 'u' && i+6 <= len(b) {
				u, ok := parseHex4(b[i+2 : i+6])
				if ok {
					if u >= 0xD800 && u <= 0xDBFF && i+12 <= len(b) && b[i+6] == '\\' && b[i+7] == 'u' {
						if lo, ok := parseHex4(b[i+8 : i+12]); ok && lo >= 0xDC00 && lo <= 0xDFFF {
							out = utf8.AppendRune(out, utf16.DecodeRune(rune(u), rune(lo)))
							i += 12
							continue
						}
					}
					if u > 0x7f {
						if u >= 0xD800 && u <= 0xDFFF {
							out = append(out, b[i:i+6]...)
						} else {
							out = utf8.AppendRune(out, rune(u))
						}
						i += 6
						continue
					}
					out = append(out, b[i:i+6]...)
					i += 6
					continue
				}
			}
			out = append(out, b[i:i+2]...)
			i += 2
		}
	}
	return out
}

func parseHex4(b []byte) (rune, bool) {
	var r rune
	for _, c := range b {
		r <<= 4
		switch {
		case c >= '0' && c <= '9':
			r |= rune(c - '0')
		case c >= 'a' && c <= 'f':
			r |= rune(c-'a') + 10
		case c >= 'A' && c <= 'F':
			r |= rune(c-'A') + 10
		default:
			return 0, false
		}
	}
	return r, true
}

func TestNormalizerValidatesJSONAndKeepsEscapes(t *testing.T) {
	same := func(name string, got, want []byte) {
		t.Helper()
		if !bytes.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	diff := func(name string, got, want []byte) {
		t.Helper()
		if bytes.Equal(got, want) {
			t.Errorf("%s: both normalized to %q", name, got)
		}
	}
	// A JSON string holding a backslash and "ufffd" is not an escape.
	backslash := []byte(`"\\ufffd"`)
	same("escaped backslash", jsonWithInvalidUTF8Normalized(backslash), backslash)
	replacement := jsonWithInvalidUTF8Normalized([]byte(`"\ufffd"`))
	same("escaped replacement", replacement, []byte("\"\uFFFD\""))
	diff("escaped backslash vs replacement", jsonWithInvalidUTF8Normalized(backslash), replacement)
	same("literal replacement", jsonWithInvalidUTF8Normalized([]byte("\"\uFFFD\"")), replacement)

	// Valid surrogate pairs and other non-ASCII \u escapes equal their
	// literal UTF-8 spellings once the JSON is valid.
	same("surrogate pair", jsonWithInvalidUTF8Normalized([]byte(`"\ud83d\ude00"`)), []byte("\"😀\""))
	same("line separator", jsonWithInvalidUTF8Normalized([]byte(`"\u2028"`)), []byte("\"\u2028\""))
	// ASCII escapes keep their spelling, so HTML escaping still shows.
	ascii := []byte(`"\u003cb\u003e"`)
	same("ASCII escape", jsonWithInvalidUTF8Normalized(ascii), ascii)

	// Invalid JSON is never rewritten, and invalid escapes stay distinct
	// from the valid replacement escape.
	invalid := []byte(`"\q"`)
	same("invalid escape", jsonWithInvalidUTF8Normalized(invalid), invalid)
	diff("invalid vs valid", jsonWithInvalidUTF8Normalized(invalid), replacement)
	unfinished := []byte(`{"a":"\ufffd`)
	same("invalid JSON", jsonWithInvalidUTF8Normalized(unfinished), unfinished)

	// SSE data lines: valid JSON payloads normalize, invalid ones do not.
	sseBad := []byte("event: x\ndata: {\"a\":\"\\q\"}\n\n")
	same("invalid SSE payload", jsonWithInvalidUTF8Normalized(sseBad), sseBad)
	sse := []byte("data: {\"a\":\"\\ufffd\",\"b\":\"\\\\ufffd\"}\r\n")
	same("valid SSE payload", jsonWithInvalidUTF8Normalized(sse),
		[]byte("data: {\"a\":\"\uFFFD\",\"b\":\"\\\\ufffd\"}\r\n"))
}
