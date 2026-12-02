// Package version is the single place the product's name, version and
// publisher are written. Both programs and both mygo.json files read it, and a
// test keeps the four in step: a release that bumps one copy and forgets
// another shows a wrong version in the window or in the uninstall entry.
package version

const (
	// Version follows semantic versioning: a patch for a compatible fix, a
	// minor version for a compatible feature, and a major version only when
	// the archive format or a wire field changes incompatibly.
	Version = "0.5.46"
	// AppName is the product name, used in window titles, the uninstall entry
	// and the Start menu shortcut. It follows the iOS app, which the narrative
	// engine update renamed from Frthink to Trama.
	AppName = "Frthink"
	// Publisher is the company name shown beside the version.
	Publisher = "Frthink"
	// Executable is the application's file name inside the install directory.
	Executable = "Frthink.exe"
)
