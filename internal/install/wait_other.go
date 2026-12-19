//go:build !windows

package install

import "time"

// WaitForProcessExit is a no-op on systems whose updater replaces files
// without holding an exclusive executable lock.
func WaitForProcessExit(int, time.Duration) {}
