package app

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// The suggested export name comes straight from the book title, so it has to survive the
// titles an author actually types: a slash from a "卷一/卷二" heading, a colon, a title
// that is only dots, a device name, and a title long enough to overflow the field.
func TestSafeFileNameAcceptsRealTitles(t *testing.T) {
	cases := map[string]string{
		"雨落在铁皮屋顶上":      "雨落在铁皮屋顶上",
		"卷一/卷二":         "卷一-卷二",
		"某城：某门":         "某城：某门",
		"某城:某门":         "某城-某门",
		`他说"走吧"`:        "他说-走吧-",
		"  前后有空格  ":     "前后有空格",
		"标题带\t制表符":      "标题带制表符",
		"雨。":            "雨。",
		"雨. ":           "雨",
		"":              models.UntitledTitle,
		"  ":            models.UntitledTitle,
		"...":           models.UntitledTitle,
		"..":            models.UntitledTitle,
		".":             models.UntitledTitle,
		"CON":           "CON_",
		"con.txt":       "con.txt_",
		"COM1":          "COM1_",
		"COM10":         "COM10",
		"NUL":           "NUL_",
		"aux":           "aux_",
		"LPT9":          "LPT9_",
		"控制字符\u0000在中间": "控制字符在中间",
	}
	for title, want := range cases {
		if got := safeFileName(title); got != want {
			t.Fatalf("safeFileName(%q) = %q, want %q", title, got, want)
		}
	}
}

// A long title is cut at 60 runes, and the cut cannot leave the trailing dot or space that
// Windows would silently remove.
func TestSafeFileNameTruncatesWithoutTrailingSpace(t *testing.T) {
	long := strings.Repeat("雨落在铁皮屋顶上", 20)
	got := safeFileName(long)
	if len([]rune(got)) != 60 {
		t.Fatalf("length = %d runes, want 60", len([]rune(got)))
	}
	trimmed := strings.Repeat("雨", 59) + ". "
	cut := safeFileName(trimmed)
	if strings.HasSuffix(cut, ".") || strings.HasSuffix(cut, " ") {
		t.Fatalf("the cut left %q", cut)
	}
	if len([]rune(cut)) != 59 {
		t.Fatalf("the cut produced %d runes, want 59", len([]rune(cut)))
	}
}
