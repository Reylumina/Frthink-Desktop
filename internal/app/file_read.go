package app

import (
	"fmt"
	"os"
)

// Import ceilings keep a mistaken pick from pulling a huge file into memory
// or blocking the UI for long. They match the limits the import dialogs state.
const (
	maxManuscriptBytes  int64 = 12 << 20
	maxCoverBytes       int64 = 8 << 20
	maxTranslationBytes int64 = 50 << 20
	maxImportTextBytes  int64 = 12 << 20
)

// readFileWithin reads path after checking its size. subject names the file in
// the messages the import dialogs show.
func readFileWithin(path string, maxBytes int64, subject string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("读取%s信息失败：%w", subject, err)
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("%s过大（超过 %d MB）", subject, maxBytes>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取%s失败：%w", subject, err)
	}
	return data, nil
}
