package install

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tempWriteEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".frthink-tmp-") {
			out = append(out, entry.Name())
		}
	}
	return out
}

func TestWriteFileAtomicRetriesTransientRenameFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Frthink.exe")
	original := []byte("MZ-original")
	if err := os.WriteFile(path, original, 0o755); err != nil {
		t.Fatal(err)
	}
	replacement := []byte("MZ-replacement")
	attempts := 0
	var sleeps []time.Duration
	err := writeFileAtomic(path, replacement, func(oldpath, newpath string) error {
		if filepath.Dir(oldpath) != dir {
			t.Fatalf("temp dir = %q, want %q", filepath.Dir(oldpath), dir)
		}
		if newpath != path {
			t.Fatalf("rename target = %q, want %q", newpath, path)
		}
		attempts++
		if attempts <= 2 {
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			if !bytes.Equal(data, original) {
				t.Fatalf("original changed before a successful rename: %q", data)
			}
			return os.ErrPermission
		}
		return os.Rename(oldpath, newpath)
	}, func(delay time.Duration) {
		sleeps = append(sleeps, delay)
	})
	if err != nil {
		t.Fatal(err)
	}
	if attempts != 3 {
		t.Fatalf("rename attempts = %d, want 3", attempts)
	}
	if len(sleeps) != 2 || sleeps[0] <= 0 || sleeps[1] <= sleeps[0] {
		t.Fatalf("backoff delays = %v, want two increasing delays", sleeps)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, replacement) {
		t.Fatalf("replacement content = %q, want %q", data, replacement)
	}
	if leftovers := tempWriteEntries(t, dir); len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}

func TestWriteFileAtomicPersistentFailureKeepsOriginalAndCleansTemp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Frthink.exe")
	original := []byte("MZ-original")
	if err := os.WriteFile(path, original, 0o755); err != nil {
		t.Fatal(err)
	}
	renameErr := errors.New("access is denied")
	attempts := 0
	sleeps := 0
	err := writeFileAtomic(path, []byte("MZ-replacement"), func(string, string) error {
		attempts++
		return renameErr
	}, func(time.Duration) {
		sleeps++
	})
	if !errors.Is(err, renameErr) {
		t.Fatalf("error = %v, want %v", err, renameErr)
	}
	if attempts != atomicWriteAttempts {
		t.Fatalf("rename attempts = %d, want %d", attempts, atomicWriteAttempts)
	}
	if sleeps != atomicWriteAttempts-1 {
		t.Fatalf("sleeps = %d, want %d", sleeps, atomicWriteAttempts-1)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !bytes.Equal(data, original) {
		t.Fatalf("original was modified after failed rename: %q", data)
	}
	if leftovers := tempWriteEntries(t, dir); len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}

func TestOSHostWriteFileReplacesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Frthink.exe")
	if err := os.WriteFile(path, []byte("MZ-old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (OSHost{}).WriteFile(path, []byte("MZ-new")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "MZ-new" {
		t.Fatalf("content = %q, want MZ-new", data)
	}
	if leftovers := tempWriteEntries(t, dir); len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v", leftovers)
	}
}
