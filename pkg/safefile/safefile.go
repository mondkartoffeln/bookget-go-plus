// Package safefile contains file helpers shared by downloads and local state.
//
// The helpers deliberately do not depend on bookget's downloader packages. This
// keeps them usable from adapters without an import cycle.
package safefile

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// PartPath returns the temporary path used while a file is being downloaded.
// It is intentionally beside the final file so the final rename stays on the
// same filesystem and is atomic on both Windows and Unix.
func PartPath(final string) string {
	return final + ".part"
}

// ValidateFile checks that a file is usable before it is treated as complete.
// JPEG, PNG and GIF are decoded completely; PDFs get a header/trailer check.
// For other file types a non-empty regular file is the best generic check we
// can make without knowing the site-specific format.
func ValidateFile(path string) error {
	return validateFile(path, path)
}

// validateFile lets PromoteFile classify a .part by its intended final name.
// Otherwise arbitrary text named image.jpg.part would count as "unknown file"
// and a broken JPEG could be promoted just because the server sent text.
func validateFile(path, nameForType string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s: 不是普通文件", path)
	}
	if fi.Size() <= 0 {
		return fmt.Errorf("%s: 文件为空", path)
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	head := make([]byte, 512)
	n, readErr := io.ReadFull(f, head)
	if readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF) && !errors.Is(readErr, io.EOF) {
		return readErr
	}
	head = head[:n]

	ext := strings.ToLower(filepath.Ext(nameForType))
	isImageExt := ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".gif"
	// Part files have an extension ending in ".part"; sniff their contents.
	isImageMagic := bytes.HasPrefix(head, []byte{0xff, 0xd8, 0xff}) ||
		bytes.HasPrefix(head, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) ||
		bytes.HasPrefix(head, []byte("GIF8"))
	if isImageExt || isImageMagic {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if _, _, err := image.Decode(f); err != nil {
			return fmt.Errorf("%s: 图片不完整或无法解码: %w", path, err)
		}
		return nil
	}

	isPDF := ext == ".pdf" || bytes.HasPrefix(head, []byte("%PDF-"))
	if isPDF {
		if !bytes.HasPrefix(head, []byte("%PDF-")) {
			return fmt.Errorf("%s: 不是 PDF（缺少 %%PDF- 文件头）", path)
		}
		// %%EOF may be preceded by a little trailing whitespace, but should be
		// in the final 2 KiB. This catches the common truncated-download case
		// without adding a PDF library dependency.
		tailLen := int64(2048)
		if fi.Size() < tailLen {
			tailLen = fi.Size()
		}
		if _, err := f.Seek(-tailLen, io.SeekEnd); err != nil {
			return err
		}
		tail := make([]byte, tailLen)
		if _, err := io.ReadFull(f, tail); err != nil {
			return err
		}
		if !bytes.Contains(tail, []byte("%%EOF")) {
			return fmt.Errorf("%s: PDF 不完整（文件末尾没有 %%%%EOF）", path)
		}
	}
	return nil
}

// PromoteFile promotes temp to final only after temp validates. It never
// replaces a valid file that already exists at final.
func PromoteFile(temp, final string) error {
	if err := validateFile(temp, final); err != nil {
		return err
	}
	if _, err := os.Stat(final); err == nil {
		if ValidateFile(final) == nil {
			_ = os.Remove(temp)
			return nil
		}
		// An invalid leftover must not block a valid fresh download.
		if err := os.Remove(final); err != nil {
			return fmt.Errorf("%s: 清理旧的损坏文件失败: %w", final, err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(temp, final); err != nil {
		// Some Windows filesystem/AV combinations briefly deny a rename.
		// Retry once after closing (the caller has already closed) and then
		// report a clear, actionable error.
		if retryErr := os.Rename(temp, final); retryErr != nil {
			return fmt.Errorf("%s: 原子改名失败: %w", final, retryErr)
		}
	}
	return nil
}

// WriteFileAtomic replaces a small state file without exposing a half-written
// JSON document to a concurrent process.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// EnsureWritableDir creates dir and verifies that this process can actually
// create files there. os.MkdirAll succeeding is not enough on a read-only
// existing directory.
func EnsureWritableDir(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return errors.New("下载目录为空")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".bookget-write-test-*")
	if err != nil {
		return fmt.Errorf("%s: 目录不可写: %w", dir, err)
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}
