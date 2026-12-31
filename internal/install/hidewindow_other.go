//go:build !windows

package install

import "os/exec"

func hideWindow(_ *exec.Cmd) {
}
