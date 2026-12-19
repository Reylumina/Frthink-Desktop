package main

import "testing"

func TestSilentFlagsAndWaitPID(t *testing.T) {
	for _, arg := range []string{"/S", "-s", "--silent", "/quiet"} {
		if !silentRequested([]string{arg}) {
			t.Fatalf("%q did not request silent mode", arg)
		}
	}
	if silentRequested([]string{"/S", "install"}) != true || silentRequested([]string{"install"}) {
		t.Fatal("silent flag detection is wrong")
	}
	if got := waitPID([]string{"/S", "--wait-pid=1234"}); got != 1234 {
		t.Fatalf("waitPID(=) = %d, want 1234", got)
	}
	if got := waitPID([]string{"--wait-pid", "5678"}); got != 5678 {
		t.Fatalf("waitPID(space) = %d, want 5678", got)
	}
	if got := waitPID([]string{"/S"}); got != 0 {
		t.Fatalf("waitPID(no flag) = %d, want 0", got)
	}
}
