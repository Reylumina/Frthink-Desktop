package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	semverRE  = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	versionRE = regexp.MustCompile(`Version\s*=\s*"([^"]+)"`)
)

type releaseInfo struct {
	version string
	tag     string
	message string
	notes   string
}

func getRelease(p project) (releaseInfo, error) {
	source, err := os.ReadFile(p.versionFile())
	if err != nil {
		return releaseInfo{}, err
	}
	match := versionRE.FindStringSubmatch(string(source))
	if len(match) != 2 {
		return releaseInfo{}, errors.New("internal/version/version.go does not declare Version")
	}
	version := match[1]
	if !semverRE.MatchString(version) {
		return releaseInfo{}, fmt.Errorf("version %s is not semantic", version)
	}
	return releaseInfo{
		version: version,
		tag:     "v" + version,
		message: "Frthink " + version,
		notes:   p.releaseNotes(version),
	}, nil
}

func versionMismatches(p project, version string) ([]string, error) {
	var mismatches []string
	for _, path := range p.versionFiles() {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var manifest struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(data, &manifest); err != nil {
			return nil, err
		}
		if manifest.Version != version {
			rel, err := filepath.Rel(p.root, path)
			if err != nil {
				rel = path
			}
			mismatches = append(mismatches, fmt.Sprintf("%s says %s", filepath.ToSlash(rel), manifest.Version))
		}
	}
	changelog, err := os.ReadFile(p.changelog())
	if err != nil {
		return nil, err
	}
	entryRE := regexp.MustCompile(`(?m)^## \[` + regexp.QuoteMeta(version) + `\]`)
	if !entryRE.Match(changelog) {
		mismatches = append(mismatches, fmt.Sprintf("CHANGELOG.md has no %s entry", version))
	}
	return mismatches, nil
}

func gitOutput(p project, arguments ...string) (string, error) {
	command := append([]string{"git"}, arguments...)
	stdout, stderr, code, err := captureOutput(command, p.root, nil)
	if err != nil {
		return "", err
	}
	if code != 0 {
		detail := strings.TrimSpace(stderr)
		if detail == "" {
			detail = fmt.Sprintf("git %s failed", strings.Join(arguments, " "))
		}
		return "", fmt.Errorf("%s (exit %d)", detail, code)
	}
	return strings.TrimSpace(stdout), nil
}

func canonicalPath(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return absolute
	}
	return resolved
}

func assertGitRoot(p project) error {
	toplevel, err := gitOutput(p, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	if canonicalPath(toplevel) != canonicalPath(p.root) {
		return fmt.Errorf(
			"the Git history here belongs to %s, not to %s: the tag would name another tree",
			toplevel, p.root,
		)
	}
	return nil
}

func assertCleanTree(p project) error {
	status, err := gitOutput(p, "status", "--porcelain")
	if err != nil {
		return err
	}
	if status != "" {
		return errors.New("the tree has uncommitted changes: commit them before tagging")
	}
	return nil
}

func runRelease(p project, apply bool) error {
	release, err := getRelease(p)
	if err != nil {
		return err
	}
	mismatches, err := versionMismatches(p, release.version)
	if err != nil {
		return err
	}
	if len(mismatches) > 0 {
		return fmt.Errorf(
			"the version is written in four places and they disagree: %s",
			strings.Join(mismatches, "; "),
		)
	}
	if _, err := os.Stat(release.notes); err != nil {
		return fmt.Errorf("dist/RELEASE-%s.md is missing", release.version)
	}
	if err := assertGitRoot(p); err != nil {
		return err
	}
	if err := assertCleanTree(p); err != nil {
		return err
	}
	existing, err := gitOutput(p, "tag", "--list", release.tag)
	if err != nil {
		return err
	}
	if existing != "" {
		return fmt.Errorf("%s already exists", release.tag)
	}
	if !apply {
		fmt.Printf("would tag: %s\n", release.tag)
		fmt.Printf("message:   %s\n", release.message)
		fmt.Printf("notes:     dist/RELEASE-%s.md\n", release.version)
		return nil
	}
	if _, err := gitOutput(p, "tag", "-a", release.tag, "-m", release.message); err != nil {
		return err
	}
	fmt.Printf("tagged %s; publish it with: git push origin %s\n", release.tag, release.tag)
	return nil
}
