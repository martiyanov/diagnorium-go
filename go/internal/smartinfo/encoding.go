package smartinfo

import (
	"bytes"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// decodeText converts a DiskInfo.txt payload to UTF-8 text.
//
// Upstream CrystalDiskInfo writes /Copy output as UTF-8 without a BOM, but
// older builds, translated forks and re-saved files can be found as UTF-8
// with a BOM, UTF-16 with a BOM, or as legacy "ANSI" (Windows-1251 for
// Russian). UTF-8 is tried first. A payload that is not valid UTF-8 is
// decoded as Windows-1251; this is a best-effort fallback and other legacy
// code pages are not guessed.
func decodeText(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		data = data[3:]
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return strings.TrimPrefix(decodeUTF16(data[2:], true), "\uFEFF")
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return strings.TrimPrefix(decodeUTF16(data[2:], false), "\uFEFF")
	}
	if utf8.Valid(data) {
		return strings.TrimPrefix(string(data), "\uFEFF")
	}
	return strings.TrimPrefix(decodeCP1251(data), "\uFEFF")
}

// decodeUTF16 decodes b as UTF-16. A trailing odd byte is ignored.
func decodeUTF16(b []byte, littleEndian bool) string {
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if littleEndian {
			units = append(units, uint16(b[i])|uint16(b[i+1])<<8)
		} else {
			units = append(units, uint16(b[i])<<8|uint16(b[i+1]))
		}
	}
	return string(utf16.Decode(units))
}

// decodeCP1251 maps Windows-1251 bytes to UTF-8. Bytes below 0x80 are ASCII;
// the upper half is looked up in cp1251High. The single undefined byte (0x98)
// becomes U+FFFD. The table was generated from Python's cp1251 codec.
func decodeCP1251(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b) + len(b)/4)
	for _, c := range b {
		if c < 0x80 {
			sb.WriteByte(c)
			continue
		}
		r := cp1251High[c-0x80]
		if r == 0 {
			r = utf8.RuneError
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// cp1251High maps bytes 0x80..0xFF (index = byte - 0x80) to Unicode. Entries
// are zero only for undefined byte 0x98.
var cp1251High = [128]rune{
	0x0402, 0x0403, 0x201A, 0x0453, 0x201E, 0x2026, 0x2020, 0x2021, // 0x80
	0x20AC, 0x2030, 0x0409, 0x2039, 0x040A, 0x040C, 0x040B, 0x040F, // 0x88
	0x0452, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, // 0x90
	0, 0x2122, 0x0459, 0x203A, 0x045A, 0x045C, 0x045B, 0x045F, // 0x98
	0x00A0, 0x040E, 0x045E, 0x0408, 0x00A4, 0x0490, 0x00A6, 0x00A7, // 0xA0
	0x0401, 0x00A9, 0x0404, 0x00AB, 0x00AC, 0x00AD, 0x00AE, 0x0407, // 0xA8
	0x00B0, 0x00B1, 0x0406, 0x0456, 0x0491, 0x00B5, 0x00B6, 0x00B7, // 0xB0
	0x0451, 0x2116, 0x0454, 0x00BB, 0x0458, 0x0405, 0x0455, 0x0457, // 0xB8
	0x0410, 0x0411, 0x0412, 0x0413, 0x0414, 0x0415, 0x0416, 0x0417, // 0xC0
	0x0418, 0x0419, 0x041A, 0x041B, 0x041C, 0x041D, 0x041E, 0x041F, // 0xC8
	0x0420, 0x0421, 0x0422, 0x0423, 0x0424, 0x0425, 0x0426, 0x0427, // 0xD0
	0x0428, 0x0429, 0x042A, 0x042B, 0x042C, 0x042D, 0x042E, 0x042F, // 0xD8
	0x0430, 0x0431, 0x0432, 0x0433, 0x0434, 0x0435, 0x0436, 0x0437, // 0xE0
	0x0438, 0x0439, 0x043A, 0x043B, 0x043C, 0x043D, 0x043E, 0x043F, // 0xE8
	0x0440, 0x0441, 0x0442, 0x0443, 0x0444, 0x0445, 0x0446, 0x0447, // 0xF0
	0x0448, 0x0449, 0x044A, 0x044B, 0x044C, 0x044D, 0x044E, 0x044F, // 0xF8
}
