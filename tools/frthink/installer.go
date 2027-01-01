package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

const (
	mygoModule    = "github.com/egoist/mygo"
	checksumsName = "SHA256SUMS"
)

var versionSafeRE = regexp.MustCompile(`[^0-9A-Za-z._-]`)

func mygoModulePath(p project) (version, modulePath string, err error) {
	stdout, _, code, runErr := captureOutput(
		[]string{"go", "list", "-m", "-json", mygoModule},
		p.root,
		nil,
	)
	if runErr != nil {
		return "", "", runErr
	}
	if code != 0 {
		return "", "", fmt.Errorf("%s is not in the module graph", mygoModule)
	}
	var module struct {
		Version string
		Dir     string
	}
	if err := json.Unmarshal([]byte(stdout), &module); err != nil {
		return "", "", err
	}
	if module.Dir == "" {
		return "", "", fmt.Errorf("cannot resolve %s: %q", mygoModule, strings.TrimSpace(stdout))
	}
	return module.Version, module.Dir, nil
}

func mygoCLI(p project) (string, error) {
	version, modulePath, err := mygoModulePath(p)
	if err != nil {
		return "", err
	}
	cacheDir := filepath.Join(os.TempDir(), "frthink")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	safeVersion := versionSafeRE.ReplaceAllString(version, "_")
	exe := filepath.Join(cacheDir, fmt.Sprintf("mygo-%s%s", safeVersion, suffix))
	if info, err := os.Stat(exe); err == nil && !info.IsDir() {
		return exe, nil
	}
	if err := runCommand([]string{"go", "build", "-o", exe, "./cmd/mygo"}, modulePath, nil); err != nil {
		return "", err
	}
	if _, err := os.Stat(exe); err != nil {
		return "", errors.New("mygo CLI build failed")
	}
	return exe, nil
}

func importUpdaterKey() {
	if os.Getenv("MYGO_UPDATER_PRIVATE_KEY") != "" {
		return
	}
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return
	}
	keyFile := filepath.Join(appData, "mygo", "update-keys", "mygo-update.key")
	data, err := os.ReadFile(keyFile)
	if err != nil {
		return
	}
	_ = os.Setenv("MYGO_UPDATER_PRIVATE_KEY", strings.TrimSpace(string(data)))
}

func gzipFile(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(destination)
	if err != nil {
		return err
	}
	writer, err := gzip.NewWriterLevel(out, gzip.BestCompression)
	if err != nil {
		out.Close()
		return err
	}
	writer.ModTime = time.Time{}
	if _, err := io.Copy(writer, in); err != nil {
		writer.Close()
		out.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func sha256File(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func parseChecksums(text string) map[string]string {
	entries := make(map[string]string)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for line := range strings.SplitSeq(text, "\n") {
		digest, name, ok := strings.Cut(line, "  ")
		if !ok || name == "" || len(digest) != sha256.Size*2 || strings.ToLower(digest) != digest {
			continue
		}
		if _, err := hex.DecodeString(digest); err != nil {
			continue
		}
		entries[name] = digest
	}
	return entries
}

func formatChecksums(entries map[string]string) string {
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	slices.Sort(names)
	var builder strings.Builder
	for _, name := range names {
		fmt.Fprintf(&builder, "%s  %s\n", entries[name], name)
	}
	return builder.String()
}

func writeSHA256Sums(setupPath, manifestPath string) (string, error) {
	entries := make(map[string]string)
	if data, err := os.ReadFile(manifestPath); err == nil {
		entries = parseChecksums(string(data))
	} else if !os.IsNotExist(err) {
		return "", err
	}
	digest, err := sha256File(setupPath)
	if err != nil {
		return "", err
	}
	entries[filepath.Base(setupPath)] = digest
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(manifestPath, []byte(formatChecksums(entries)), 0o644); err != nil {
		return "", err
	}
	return manifestPath, nil
}

func isArtifact(name string) bool {
	if name == "Frthink.exe" {
		return true
	}
	if strings.HasPrefix(name, "update-") && strings.HasSuffix(name, ".json") {
		return true
	}
	return strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".delta")
}

func copyFile(source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chtimes(destination, info.ModTime(), info.ModTime())
	return nil
}

func moveFile(source, destination string) error {
	_ = os.Remove(destination)
	if err := os.Rename(source, destination); err == nil {
		return nil
	}
	if err := copyFile(source, destination); err != nil {
		return err
	}
	return os.Remove(source)
}

func stageArtifacts(p project, stage string) error {
	entries, err := os.ReadDir(p.dist())
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !isArtifact(entry.Name()) {
			continue
		}
		if err := copyFile(filepath.Join(p.dist(), entry.Name()), filepath.Join(stage, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func restoreStage(p project, stage string) error {
	info, err := os.Stat(p.dist())
	if err == nil && info.IsDir() {
		entries, readErr := os.ReadDir(stage)
		if readErr != nil {
			return readErr
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if moveErr := moveFile(filepath.Join(stage, entry.Name()), filepath.Join(p.dist(), entry.Name())); moveErr != nil {
				return moveErr
			}
		}
	}
	return nil
}

func runInstaller(p project) error {
	mygo, err := mygoCLI(p)
	if err != nil {
		return err
	}
	if err := buildPortableApp(p, mygo); err != nil {
		return err
	}
	app := filepath.Join(p.dist(), "Frthink.exe")
	if _, err := os.Stat(app); err != nil {
		return fmt.Errorf("missing %s", app)
	}
	tempDir, err := os.MkdirTemp("", "frthink-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)

	if err := stageArtifacts(p, tempDir); err != nil {
		return err
	}
	restore := func() {
		_ = restoreStage(p, tempDir)
	}
	defer restore()

	if err := writeInstallerPayload(p, app); err != nil {
		return err
	}
	setupPath, err := buildInstallerExecutable(p, mygo)
	if err != nil {
		return err
	}
	restore()
	if err := removeStaleInstallerOutputs(p); err != nil {
		return err
	}
	return reportInstallerArtifact(p, setupPath)
}

func buildPortableApp(p project, mygo string) error {
	importUpdaterKey()
	return runCommand([]string{mygo, "build", "-platform", "windows/amd64", "-skip-installer"}, p.root, nil)
}

func writeInstallerPayload(p project, app string) error {
	if err := os.Remove(filepath.Join(filepath.Dir(p.payload()), "app.exe")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return gzipFile(app, p.payload())
}

func buildInstallerExecutable(p project, mygo string) (string, error) {
	installerCommand := []string{
		mygo,
		"build",
		"-platform",
		"windows/amd64",
		"-skip-installer",
		p.join("cmd", "installer"),
	}
	if err := runCommand(installerCommand, p.root, nil); err != nil {
		return "", err
	}
	built := filepath.Join(p.dist(), "Frthink Setup.exe")
	if _, err := os.Stat(built); err != nil {
		return "", fmt.Errorf("missing %s", built)
	}
	setupPath := filepath.Join(p.dist(), "FrthinkSetup.exe")
	if err := moveFile(built, setupPath); err != nil {
		return "", err
	}
	return setupPath, nil
}

func removeStaleInstallerOutputs(p project) error {
	for _, stale := range []string{p.join("dist", "Frthink.exe"), p.join("dist", "FrthinkSetup.exe")} {
		if err := os.Remove(stale); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func reportInstallerArtifact(p project, setupPath string) error {
	if _, err := writeSHA256Sums(setupPath, p.checksumsPath()); err != nil {
		return err
	}
	info, err := os.Stat(setupPath)
	if err != nil {
		return err
	}
	digest, err := sha256File(setupPath)
	if err != nil {
		return err
	}
	fmt.Printf("dist/windows-amd64/FrthinkSetup.exe %d bytes\n", info.Size())
	fmt.Printf("sha256 %s\n", digest)
	return nil
}
