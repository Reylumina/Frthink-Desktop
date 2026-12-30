package workspace

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"frthink/internal/core/store"
)

// CrashReportFile is the filename written under the data root when a fatal
// panic is recovered at the top level.
const CrashReportFile = "last_crash.txt"

// WriteCrashReport persists a timestamped panic report and stack trace to
// filepath.Join(root, CrashReportFile) using an atomic write.
func WriteCrashReport(root string, recovered any, stack []byte) error {
	if strings.TrimSpace(root) == "" {
		return fmt.Errorf("empty crash report root")
	}
	var b strings.Builder
	b.WriteString("timestamp: ")
	b.WriteString(time.Now().Format(time.RFC3339Nano))
	b.WriteByte('\n')
	fmt.Fprintf(&b, "panic: %v\n", recovered)
	if len(stack) > 0 {
		b.WriteString("\nstack:\n")
		b.Write(stack)
		if stack[len(stack)-1] != '\n' {
			b.WriteByte('\n')
		}
	}
	path := filepath.Join(root, CrashReportFile)
	return store.WriteFileAtomic(path, func(w io.Writer) error {
		_, err := io.WriteString(w, b.String())
		return err
	})
}
