package archive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"frthink/internal/core/models"
)

// sampleArchive writes one exported project to a temporary .frthink file.
func sampleArchive(t *testing.T) string {
	t.Helper()
	project := models.NewProject("读档")
	payload := models.NewProjectPayload()
	payload.Manuscript = "雨落在铁皮屋顶上。"
	data, err := Export(project, payload, nil, "", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "book.frthink")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// ReadFile is what both import buttons call, so its three refusals have to hold: a
// missing path, a path that is not a file, and a size over the limit.
func TestReadFileGuards(t *testing.T) {
	path := sampleArchive(t)
	backups, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 || backups[0].Project.Title != "读档" {
		t.Fatalf("backups = %+v", backups)
	}

	if _, err := ReadFile(filepath.Join(t.TempDir(), "missing.frthink")); err == nil {
		t.Fatal("a missing file was read")
	}
	if _, err := ReadFile(t.TempDir()); err == nil {
		t.Fatal("a directory was read as an archive")
	}

	// The size guard has to fire before the read, so a sparse file is enough: the test
	// must not allocate the size it is checking for.
	large := filepath.Join(t.TempDir(), "large.frthink")
	file, err := os.Create(large)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(MaxBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFile(large); err == nil || !strings.Contains(err.Error(), "300 MiB") {
		t.Fatalf("an oversized archive returned %v", err)
	}
}

// ReadFull feeds the import flow, and each refusal has to name what the author actually
// picked: a single-book archive brought to the full-restore button is a wrong button, and
// a full envelope with no settings is a damaged file.
func TestReadFullGuards(t *testing.T) {
	path := sampleArchive(t)
	if _, err := ReadFull(path); err == nil || !strings.Contains(err.Error(), "这不是全量备份") {
		t.Fatalf("a project envelope was accepted as a full backup: %v", err)
	}
	if _, err := ReadFull(filepath.Join(t.TempDir(), "missing.frthink")); err == nil {
		t.Fatal("a missing file was read")
	}

	withoutSettings, err := encodeEnvelope(FullFormat, fullPayload{
		FormatVersion: PayloadVersion,
		CreatedAt:     time.Now().UnixMilli(),
	})
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(t.TempDir(), "broken.frthink")
	if err := os.WriteFile(broken, withoutSettings, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFull(broken); err == nil || !strings.Contains(err.Error(), "没有设置") {
		t.Fatalf("a full envelope without settings returned %v", err)
	}
}

// An envelope that is not JSON, and one whose payload is not base64, both have to fail
// with a message the import path shows the author.
func TestParseRejectsBrokenEnvelopes(t *testing.T) {
	cases := map[string]string{
		"not json":   "not an archive",
		"no payload": `{"format":"writing-workspace-backup","version":1,"compression":"gzip+base64","payload":""}`,
		"bad base64": `{"format":"writing-workspace-backup","version":1,"compression":"gzip+base64","payload":"@@@"}`,
		"bad format": `{"format":"other","version":1,"compression":"gzip+base64","payload":""}`,
	}
	for name, data := range cases {
		if _, err := Parse([]byte(data)); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}
