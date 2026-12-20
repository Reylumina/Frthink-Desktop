// Package assets embeds the shipping artwork shared by the desktop app and the
// setup program.
package assets

import _ "embed"

// IconPNG is the square product mark used by both executables.
//
//go:embed icon-1024.png
var IconPNG []byte
