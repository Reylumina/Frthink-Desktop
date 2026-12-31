package models

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func utf16Bytes(text string, littleEndian bool) []byte {
	units := utf16.Encode([]rune(text))
	data := make([]byte, 2*len(units))
	for i, unit := range units {
		if littleEndian {
			binary.LittleEndian.PutUint16(data[i*2:], unit)
		} else {
			binary.BigEndian.PutUint16(data[i*2:], unit)
		}
	}
	return data
}

func TestDecodeTextFileEncodings(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"utf8", []byte("第一行\r\n第二行\r第三行"), "第一行\n第二行\n第三行"},
		{"utf8 bom", append([]byte{0xEF, 0xBB, 0xBF}, []byte("第一行\n第二行")...), "第一行\n第二行"},
		{"utf16 le", append([]byte{0xFF, 0xFE}, utf16Bytes("第一行\r\n第二行", true)...), "第一行\n第二行"},
		{"utf16 be", append([]byte{0xFE, 0xFF}, utf16Bytes("第一行\r\n第二行", false)...), "第一行\n第二行"},
	}
	for _, tc := range cases {
		got, err := DecodeTextFile(tc.data)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Fatalf("%s = %q, want %q", tc.name, got, tc.want)
		}
		if strings.Contains(got, "\r") || strings.HasPrefix(got, "\uFEFF") {
			t.Fatalf("%s was not normalised: %q", tc.name, got)
		}
	}
}

func TestDecodeTextFileRejectsBadInput(t *testing.T) {
	if _, err := DecodeTextFile([]byte{0xFF, 0x00, 0x00}); err == nil {
		t.Fatal("invalid UTF-8 was accepted")
	}
	if _, err := DecodeTextFile([]byte("a\x00b")); err == nil {
		t.Fatal("NUL byte was accepted")
	}
}

func TestDecodeTextFileGB18030Fallback(t *testing.T) {
	src := "第一章 雨夜\r\n风吹过窗棂。"
	gbBytes, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeTextFile(gbBytes)
	if err != nil {
		t.Fatalf("DecodeTextFile(GB18030): %v", err)
	}
	want := "第一章 雨夜\n风吹过窗棂。"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
