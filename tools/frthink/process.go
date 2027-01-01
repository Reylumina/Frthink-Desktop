package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func commandEnv(extra map[string]string) []string {
	if len(extra) == 0 {
		return nil
	}
	env := os.Environ()
	filtered := make([]string, 0, len(env)+len(extra))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if _, overridden := extra[key]; overridden {
			continue
		}
		filtered = append(filtered, entry)
	}
	for key, value := range extra {
		filtered = append(filtered, key+"="+value)
	}
	return filtered
}

func runCommand(command []string, cwd string, extraEnv map[string]string) error {
	if len(command) == 0 {
		return errors.New("empty command")
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = cwd
	cmd.Env = commandEnv(extraEnv)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if exitError, ok := errors.AsType[*exec.ExitError](err); ok {
			return fmt.Errorf("%s failed with exit code %d", strings.Join(command, " "), exitError.ExitCode())
		}
		return err
	}
	return nil
}

func captureCombined(command []string, cwd string, extraEnv map[string]string) (int, string, error) {
	if len(command) == 0 {
		return -1, "", errors.New("empty command")
	}
	var output bytes.Buffer
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = cwd
	cmd.Env = commandEnv(extraEnv)
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	if err == nil {
		return 0, output.String(), nil
	}
	if exitError, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitError.ExitCode(), output.String(), nil
	}
	return -1, "", err
}

func captureOutput(command []string, cwd string, extraEnv map[string]string) (string, string, int, error) {
	if len(command) == 0 {
		return "", "", -1, errors.New("empty command")
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = cwd
	cmd.Env = commandEnv(extraEnv)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0, nil
	}
	if exitError, ok := errors.AsType[*exec.ExitError](err); ok {
		return stdout.String(), stderr.String(), exitError.ExitCode(), nil
	}
	return "", "", -1, err
}
