package backup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"frthink/internal/core/store"
)

// SavedPath is the rollback record of one file or directory an import is about
// to overwrite.
type SavedPath struct {
	path    string
	existed bool
	isDir   bool
	saved   string
}

func (snap SavedPath) restore() error {
	if snap.path == "" {
		return nil
	}
	if err := os.RemoveAll(snap.path); err != nil {
		return err
	}
	if !snap.existed {
		return nil
	}
	if snap.isDir {
		return CopyDirTree(snap.saved, snap.path)
	}
	return CopyFileStreaming(snap.saved, snap.path)
}

type projectDirSnapshot struct {
	id       string
	existed  bool
	copyPath string
}

// Transaction stages rollback copies of every directory and file an import may
// touch, so a failure restores the previous library instead of leaving a
// half-written one.
type Transaction struct {
	store       *store.Store
	tempDir     string
	snapshotSeq int
	projects    []projectDirSnapshot
}

func (tx *Transaction) nextSnapshot(label string) string {
	tx.snapshotSeq++
	return filepath.Join(tx.tempDir, fmt.Sprintf("%s-%04d", label, tx.snapshotSeq))
}

// BeginTransaction validates every target id and snapshots the book
// directories that already exist before the import writes anything.
func BeginTransaction(st *store.Store, ids []string) (*Transaction, error) {
	for _, id := range ids {
		if err := store.ValidProjectID(id); err != nil {
			return nil, fmt.Errorf("书项目 id 无效：%w", err)
		}
	}
	tempDir, err := os.MkdirTemp(st.Root, ".full-import-rollback-")
	if err != nil {
		return nil, err
	}
	txn := &Transaction{store: st, tempDir: tempDir}
	for _, id := range ids {
		dir := st.ProjectDir(id)
		info, statErr := os.Stat(dir)
		switch {
		case statErr == nil:
			if !info.IsDir() {
				txn.Close()
				return nil, fmt.Errorf("书项目路径不是目录：%s", dir)
			}
			copyPath := txn.nextSnapshot("project")
			if err := CopyDirTree(dir, copyPath); err != nil {
				txn.Close()
				return nil, fmt.Errorf("备份书项目「%s」失败：%w", id, err)
			}
			txn.projects = append(txn.projects, projectDirSnapshot{id: id, existed: true, copyPath: copyPath})
		case os.IsNotExist(statErr):
			txn.projects = append(txn.projects, projectDirSnapshot{id: id})
		default:
			txn.Close()
			return nil, statErr
		}
	}
	return txn, nil
}

// CapturePath streams a file or directory into the transaction's rollback area
// before an import overwrites it.
func (tx *Transaction) CapturePath(path string) (SavedPath, error) {
	saved := tx.nextSnapshot("path")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return SavedPath{path: path}, nil
	}
	if err != nil {
		return SavedPath{}, err
	}
	if info.IsDir() {
		if err := CopyDirTree(path, saved); err != nil {
			return SavedPath{}, err
		}
		return SavedPath{path: path, existed: true, isDir: true, saved: saved}, nil
	}
	if !info.Mode().IsRegular() {
		return SavedPath{}, fmt.Errorf("无法备份非普通文件：%s", path)
	}
	if err := CopyFileStreaming(path, saved); err != nil {
		return SavedPath{}, err
	}
	return SavedPath{path: path, existed: true, saved: saved}, nil
}

// RollbackResult restores every captured project directory and path, newest
// first, and joins the original failure with any restore errors.
func (tx *Transaction) RollbackResult(cause error, snapshots ...SavedPath) error {
	var errs []error
	for _, item := range tx.projects {
		dir := tx.store.ProjectDir(item.id)
		if err := os.RemoveAll(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("清理书项目「%s」失败：%w", item.id, err))
		}
		if item.existed {
			if err := CopyDirTree(item.copyPath, dir); err != nil {
				errs = append(errs, fmt.Errorf("恢复书项目「%s」失败：%w", item.id, err))
			}
		}
	}
	for _, snapshot := range slices.Backward(snapshots) {
		if err := snapshot.restore(); err != nil {
			errs = append(errs, fmt.Errorf("恢复 %s 失败：%w", snapshot.path, err))
		}
	}
	if len(errs) > 0 {
		return errors.Join(cause, fmt.Errorf("回滚未完全成功：%w", errors.Join(errs...)))
	}
	return cause
}

// Close removes the transaction's staging directory. It is safe to call more
// than once.
func (tx *Transaction) Close() {
	if tx.tempDir != "" {
		_ = os.RemoveAll(tx.tempDir)
		tx.tempDir = ""
	}
}

// CopyDirTree copies a directory recursively through streaming file copies.
func CopyDirTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("源路径不是目录：%s", src)
	}
	if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		from := filepath.Join(src, entry.Name())
		to := filepath.Join(dst, entry.Name())
		if err := copyDirEntry(from, to, entry); err != nil {
			return err
		}
	}
	return nil
}

func copyDirEntry(from, to string, entry os.DirEntry) error {
	entryInfo, err := entry.Info()
	if err != nil {
		return err
	}
	if entryInfo.IsDir() {
		return CopyDirTree(from, to)
	}
	if !entryInfo.Mode().IsRegular() {
		return fmt.Errorf("无法复制非普通文件：%s", from)
	}
	return CopyFileStreaming(from, to)
}

// CopyFileStreaming copies one file through an atomic write so a rollback
// never leaves a truncated destination.
func CopyFileStreaming(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	return store.WriteFileAtomic(dst, func(w io.Writer) error {
		_, err := io.Copy(w, in)
		return err
	})
}
