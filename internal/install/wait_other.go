//go:build !windows

package install

import "time"

// WaitForProcessExit reports success immediately on systems whose updater
// replaces files without holding an exclusive executable lock.
func WaitForProcessExit(int, time.Duration) bool {
	return true
}
