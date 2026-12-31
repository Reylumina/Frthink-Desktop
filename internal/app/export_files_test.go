package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestExportNamesCarryStampAndExtension(t *testing.T) {
	project := projectExportName("测试/书", "json")
	if strings.Contains(project, "/") || !strings.HasPrefix(project, "Frthink-测试-书-") {
		t.Fatalf("project export name = %q", project)
	}
	if !strings.HasSuffix(project, ".json") || !strings.Contains(project, "-20") {
		t.Fatalf("project export name = %q", project)
	}
	if got := exportName("书", "20261211-1530", "json"); got != "Frthink-书-20261211-1530.json" {
		t.Fatalf("exportName = %q", got)
	}
}

// Two books with the same title never overwrite each other in a batch export.
func TestUniqueExportPathAppendsANumber(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "书.json")
	if err := os.WriteFile(first, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	second := uniqueExportPath(dir, "书.json")
	if second != filepath.Join(dir, "书-2.json") {
		t.Fatalf("second path = %q", second)
	}
	if err := os.WriteFile(second, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if third := uniqueExportPath(dir, "书.json"); third != filepath.Join(dir, "书-3.json") {
		t.Fatalf("third path = %q", third)
	}
}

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

func TestReadFileWithinChecksSizeBeforeReading(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chapter.txt")
	if err := os.WriteFile(path, bytes.Repeat([]byte("正文"), 16), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readFileWithin(path, 32, "正文文件"); err == nil || !strings.Contains(err.Error(), "正文文件过大（超过 0 MB）") {
		t.Fatalf("oversized read err = %v", err)
	}

	data, err := readFileWithin(path, 1<<20, "正文文件")
	if err != nil || !bytes.Equal(data, bytes.Repeat([]byte("正文"), 16)) {
		t.Fatalf("read = %d bytes, %v", len(data), err)
	}

	if _, err := readFileWithin(filepath.Join(dir, "missing.txt"), 1<<20, "正文文件"); err == nil ||
		!strings.Contains(err.Error(), "读取正文文件信息失败") {
		t.Fatalf("missing read err = %v", err)
	}
}
