package safefile

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testJPEG(t *testing.T, shade uint8) []byte {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			im.SetRGBA(x, y, color.RGBA{R: shade, G: uint8(x * 7), B: uint8(y * 9), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, im, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestValidateFileJPEGAndPDF(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "page.jpg")
	if err := os.WriteFile(good, testJPEG(t, 30), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFile(good); err != nil {
		t.Fatalf("valid JPEG rejected: %v", err)
	}
	part := filepath.Join(dir, "page.jpg.part")
	if err := os.WriteFile(part, testJPEG(t, 30), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFile(part); err != nil {
		t.Fatalf("valid JPEG with .part extension rejected: %v", err)
	}

	short := filepath.Join(dir, "short.jpg")
	data := testJPEG(t, 30)
	if err := os.WriteFile(short, data[:len(data)/2], 0644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFile(short); err == nil {
		t.Fatal("truncated JPEG was accepted")
	}
	empty := filepath.Join(dir, "empty.jpg")
	if err := os.WriteFile(empty, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFile(empty); err == nil {
		t.Fatal("empty file was accepted")
	}

	pdf := filepath.Join(dir, "book.pdf")
	if err := os.WriteFile(pdf, []byte("%PDF-1.4\n1 0 obj\nendobj\ntrailer\n%%EOF\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFile(pdf); err != nil {
		t.Fatalf("valid tiny PDF rejected: %v", err)
	}
	if err := os.WriteFile(pdf, []byte("%PDF-1.4\nnot finished"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFile(pdf); err == nil {
		t.Fatal("truncated PDF was accepted")
	}
}

func TestPromoteReplacesBadFileAndKeepsGoodFile(t *testing.T) {
	dir := t.TempDir()
	final := filepath.Join(dir, "page.jpg")
	if err := os.WriteFile(final, []byte("old broken"), 0644); err != nil {
		t.Fatal(err)
	}
	tmp := PartPath(final)
	good := testJPEG(t, 70)
	if err := os.WriteFile(tmp, good, 0644); err != nil {
		t.Fatal(err)
	}
	if err := PromoteFile(tmp, final); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(final)
	if err != nil || !bytes.Equal(got, good) {
		t.Fatalf("bad file was not replaced: err=%v bytes=%d", err, len(got))
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("temp still exists: %v", err)
	}

	first := testJPEG(t, 10)
	second := testJPEG(t, 200)
	if err := os.WriteFile(final, first, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmp, second, 0644); err != nil {
		t.Fatal(err)
	}
	if err := PromoteFile(tmp, final); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(final)
	if !bytes.Equal(got, first) {
		t.Fatal("PromoteFile overwrote a valid final file")
	}
}

func TestWriteFileAtomicAndWritableCheck(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "state.json")
	if err := WriteFileAtomic(path, []byte(`{"ok":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "ok") {
		t.Fatalf("atomic file unreadable: %v %q", err, data)
	}
	if err := EnsureWritableDir(filepath.Join(dir, "new-dir")); err != nil {
		t.Fatal(err)
	}
}
