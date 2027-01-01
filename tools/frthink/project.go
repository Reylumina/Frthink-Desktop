package main

import (
	"fmt"
	"os"
	"path/filepath"
)

type project struct {
	root string
}

func newProject() (project, error) {
	root := os.Getenv("FRTHINK_ROOT")
	if root == "" {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return project{}, err
		}
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return project{}, err
	}
	return project{root: absolute}, nil
}

func (p project) join(parts ...string) string {
	return filepath.Join(append([]string{p.root}, parts...)...)
}

func (p project) goRoots() []string {
	return []string{"internal", "main.go", "cmd", "tools"}
}

func (p project) dist() string {
	return p.join("dist", "windows-amd64")
}

func (p project) payload() string {
	return p.join("cmd", "installer", "payload", "app.exe.gz")
}

func (p project) versionFile() string {
	return p.join("internal", "version", "version.go")
}

func (p project) versionFiles() []string {
	return []string{
		p.join("mygo.json"),
		p.join("cmd", "installer", "mygo.json"),
	}
}

func (p project) changelog() string {
	return p.join("CHANGELOG.md")
}

func (p project) releaseNotes(version string) string {
	return p.join("dist", fmt.Sprintf("RELEASE-%s.md", version))
}

func (p project) checksumsPath() string {
	return p.join("dist", "SHA256SUMS")
}
