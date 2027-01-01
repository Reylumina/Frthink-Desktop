package models

import (
	"errors"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// ErrTextEncoding is returned when a text file cannot be decoded as UTF-8,
// BOM-marked UTF-16, or GB18030.
var ErrTextEncoding = errors.New("无法识别文件编码，请使用 UTF-8、UTF-16 或 GB18030 纯文本")

// DecodeTextFile decodes a plain-text import and normalises line endings.
// It accepts UTF-8 with or without a BOM, UTF-16 LE/BE with a BOM, and falls
// back to GB18030 for non-UTF-8 byte sequences.
func DecodeTextFile(data []byte) (string, error) {
	text, err := decodeTextBytes(data)
	if err != nil {
		return "", err
	}
	if strings.ContainsRune(text, '\x00') {
		return "", errors.New("文件内容包含无效空字符，无法作为纯文本导入")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimPrefix(text, "\uFEFF")
	return text, nil
}

func decodeTextBytes(data []byte) (string, error) {
	if text, matched, err := decodeBOMText(data); matched || err != nil {
		return text, err
	}
	if utf8.Valid(data) {
		return string(data), nil
	}
	return decodeGB18030Text(data)
}

func decodeBOMText(data []byte) (text string, matched bool, err error) {
	switch {
	case len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF:
		if !utf8.Valid(data[3:]) {
			return "", true, ErrTextEncoding
		}
		return string(data[3:]), true, nil
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE:
		return decodeUTF16(data[2:], true), true, nil
	case len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF:
		return decodeUTF16(data[2:], false), true, nil
	default:
		return "", false, nil
	}
}

func decodeGB18030Text(data []byte) (string, error) {
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err != nil || !utf8.Valid(decoded) {
		return "", ErrTextEncoding
	}
	return string(decoded), nil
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
