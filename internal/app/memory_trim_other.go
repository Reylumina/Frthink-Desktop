//go:build !windows

package app

// trimOSProcessMemory is a no-op outside Windows; debug.FreeOSMemory already
// returns unused spans to the kernel.
func trimOSProcessMemory() {
}
