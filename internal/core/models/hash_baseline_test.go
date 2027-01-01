package models_test

import (
	"testing"

	"frthink/internal/core/models"
)

func TestSHA256Hex(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "empty",
			want: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		},
		{
			name: "known vector",
			text: "abc",
			want: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		},
		{
			name: "utf8",
			text: "浮空城",
			want: "57b6da6dac375eeadbe9df6f071b7cdb1aee2510ba5769c43d875ed3d306c1d2",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := models.SHA256Hex(testCase.text); got != testCase.want {
				t.Fatalf("SHA256Hex(%q) = %s, want %s", testCase.text, got, testCase.want)
			}
		})
	}
}
