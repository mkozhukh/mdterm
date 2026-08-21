package mdterm

import "strings"

// OSC 8 hyperlinks (spec §13.3, §18.1).
//
// The destination travels inside a terminal control sequence, so any byte that
// could terminate or reshape that sequence is percent-encoded. What the reader
// sees is unaffected: only the metadata is rewritten.

const (
	osc8Prefix = "\x1b]8;;"
	osc8Suffix = "\x1b\\"

	// osc8Close ends the hyperlink region.
	osc8Close = osc8Prefix + osc8Suffix

	// maxDestBytes bounds the encoded destination (spec §18.2).
	maxDestBytes = 2048
)

// osc8Open builds the sequence that opens a hyperlink around what follows.
func osc8Open(dest string) string {
	return osc8Prefix + sanitizeDest(dest) + osc8Suffix
}

// sanitizeDest percent-encodes the bytes that must not reach the terminal raw:
// every control byte, space, DEL, and non-ASCII byte.
func sanitizeDest(dest string) string {
	if len(dest) > maxDestBytes {
		dest = dest[:maxDestBytes]
	}
	if !needsEncoding(dest) {
		return dest
	}
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(dest) + 8)
	for i := 0; i < len(dest); i++ {
		c := dest[i]
		if c <= ' ' || c >= 0x7f {
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0f])
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func needsEncoding(dest string) bool {
	for i := 0; i < len(dest); i++ {
		if c := dest[i]; c <= ' ' || c >= 0x7f {
			return true
		}
	}
	return false
}
