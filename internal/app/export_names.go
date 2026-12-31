package app

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// exportStamp is the sortable local-time suffix shared by every export name.
func exportStamp() string {
	return time.Now().Format("20060102-1504")
}

// exportName builds one export filename: English fixed words, the book title
// kept verbatim so the file is recognizable, and the shared stamp.
func exportName(title, stamp, ext string) string {
	return "Frthink-" + safeFileName(title) + "-" + stamp + "." + ext
}

// projectExportName suggests a name for a single-book export.
func projectExportName(title, ext string) string {
	return exportName(title, exportStamp(), ext)
}

// uniqueExportPath appends -2, -3 … when a title repeats on the shelf, so one
// batch export never overwrites another book. A stat failure other than
// "already there" returns the candidate: the write reports the real error
// instead of the export spinning forever on an unreadable directory.
func uniqueExportPath(dir, name string) string {
	path := filepath.Join(dir, name)
	ext := filepath.Ext(name)
	base := name[:len(name)-len(ext)]
	for i := 2; i <= 999; i++ {
		if _, err := os.Stat(path); err != nil {
			return path
		}
		path = filepath.Join(dir, fmt.Sprintf("%s-%d%s", base, i, ext))
	}
	return path
}
