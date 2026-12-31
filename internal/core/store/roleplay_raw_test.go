package store

import (
	"bytes"
	"testing"
)

func TestRoleplayArchiveRawEncryptedRoundTrip(t *testing.T) {
	cipher, err := NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	st, err := New(t.TempDir(), cipher)
	if err != nil {
		t.Fatal(err)
	}
	const projectID = "proj-rp-1"
	if got, err := st.LoadRoleplayArchiveRaw(projectID); err != nil || got != nil {
		t.Fatalf("initial load = %v, %v; want nil, nil", got, err)
	}
	want := []byte(`{"formatVersion":2,"activeId":"s1","sessions":[]}`)
	if err := st.SaveRoleplayArchiveRaw(projectID, want); err != nil {
		t.Fatal(err)
	}
	got, err := st.LoadRoleplayArchiveRaw(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got %s, want %s", got, want)
	}
}
