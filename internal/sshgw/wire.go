package sshgw

import (
	"encoding/json"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// C# returns a JSON object serialized into text content. Preserve the default
// System.Text.Json escaping of that inner string, including ASCII-only Unicode
// escapes, so the wire response can be compared without unwrapping the content.
func toolContent(value any, isError bool) object {
	var text string
	if isError {
		text = value.(string)
	} else {
		data, err := json.Marshal(value)
		if err != nil {
			panic(err)
		}
		text = dotnetJSON(data)
	}
	result := object{"content": []object{{"type": "text", "text": text}}}
	if isError {
		result["isError"] = true
	}
	return result
}

func dotnetJSON(data []byte) string {
	var b strings.Builder
	b.Grow(len(data))
	for i := 0; i < len(data); {
		switch data[i] {
		case '\\':
			switch data[i+1] {
			case '"':
				b.WriteString(`\u0022`)
				i += 2
			case 'u':
				b.WriteString(`\u`)
				b.WriteString(strings.ToUpper(string(data[i+2 : i+6])))
				i += 6
			default:
				b.Write(data[i : i+2])
				i += 2
			}
		case '\'', '+', '`', 0x7f:
			writeCodeUnit(&b, uint16(data[i]))
			i++
		default:
			if data[i] < utf8.RuneSelf {
				b.WriteByte(data[i])
				i++
				continue
			}
			r, n := utf8.DecodeRune(data[i:])
			if r <= 0xffff {
				writeCodeUnit(&b, uint16(r))
			} else {
				hi, lo := utf16.EncodeRune(r)
				writeCodeUnit(&b, uint16(hi))
				writeCodeUnit(&b, uint16(lo))
			}
			i += n
		}
	}
	return b.String()
}

func writeCodeUnit(b *strings.Builder, n uint16) {
	const hex = "0123456789ABCDEF"
	b.WriteString(`\u`)
	b.WriteByte(hex[n>>12])
	b.WriteByte(hex[n>>8&15])
	b.WriteByte(hex[n>>4&15])
	b.WriteByte(hex[n&15])
}
