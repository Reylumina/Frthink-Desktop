package models

import (
	"errors"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ErrTextEncoding is returned when a text file is neither UTF-8 nor a
// BOM-marked UTF-16 file. GB18030 needs a separate decoder and is rejected
// with the same error rather than decoded incorrectly.
var ErrTextEncoding = errors.New("无法识别文件编码，请使用 UTF-8 或 UTF-16 纯文本")

// DecodeTextFile decodes a plain-text import and normalises line endings.
// It accepts UTF-8 with or without a BOM, and UTF-16 LE/BE with a BOM.
func DecodeTextFile(data []byte) (string, error) {
	var text string
	switch {
	case len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF:
		if !utf8.Valid(data[3:]) {
			return "", ErrTextEncoding
		}
		text = string(data[3:])
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE:
		text = decodeUTF16(data[2:], true)
	case len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF:
		text = decodeUTF16(data[2:], false)
	default:
		if !utf8.Valid(data) {
			return "", ErrTextEncoding
		}
		text = string(data)
	}
	if strings.ContainsRune(text, '\x00') {
		return "", errors.New("文件内容包含无效空字符，无法作为纯文本导入")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimPrefix(text, "\uFEFF")
	return text, nil
}

func decodeUTF16(data []byte, littleEndian bool) string {
	if len(data)%2 != 0 {
		data = data[:len(data)-1]
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if littleEndian {
			units = append(units, uint16(data[i])|uint16(data[i+1])<<8)
		} else {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		}
	}
	return string(utf16.Decode(units))
}
