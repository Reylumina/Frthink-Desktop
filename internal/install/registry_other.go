//go:build !windows

package install

import "errors"

// WriteRegistry is Windows-only; non-Windows hosts return an unsupported error.
func (OSHost) WriteRegistry(key string, values []Value) error {
	return errors.New("registry is only supported on Windows")
}

func readRegistryString(key, name string) string {
	return ""
}
