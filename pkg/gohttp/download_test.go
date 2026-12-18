package gohttp

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFastGetSinglePromotesCompleteFile(t *testing.T) {
	payload := bytes.Repeat([]byte("bookget-safe-file-"), 1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "one.bin")
	if _, err := FastGet(context.Background(), srv.URL, Options{DestFile: dest, Concurrency: 1, Timeout: 5}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("downloaded bytes differ: err=%v len=%d", err, len(got))
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatalf("part file left behind: %v", err)
	}
}

func TestFastGetTruncatedResponseLeavesNoFinalFile(t *testing.T) {
	payload := bytes.Repeat([]byte("x"), 500)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "500")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload[:100])
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "broken.jpg")
	if _, err := FastGet(context.Background(), srv.URL, Options{DestFile: dest, Concurrency: 1, Timeout: 5}); err == nil {
		t.Fatal("truncated response returned success")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("partial download was promoted to final: %v", err)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatalf("part file left after failure: %v", err)
	}
}

func TestFastGetChunkedRangeDownload(t *testing.T) {
	payload := make([]byte, 256*1024+123)
	for i := range payload {
		payload[i] = byte((i*31 + 7) % 251)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "book.bin", time.Time{}, bytes.NewReader(payload))
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "chunked.bin")
	if _, err := FastGet(context.Background(), srv.URL, Options{DestFile: dest, Concurrency: 4, Timeout: 5}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("chunked download differs: got %d bytes, want %d", len(got), len(payload))
	}
}

func TestFastGetConcurrentRequestWithoutRangeSupport(t *testing.T) {
	payload := bytes.Repeat([]byte("no-range-fallback-"), 2048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Deliberately ignore Range. Concurrency>1 must still end with the full
		// response and must not leave GetInfoOrDownload's temp one-byte file.
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "fallback.bin")
	if _, err := FastGet(context.Background(), srv.URL, Options{DestFile: dest, Concurrency: 4, Timeout: 5}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("no-range fallback differs: err=%v len=%d", err, len(got))
	}
}

func TestFastGetReplacesExistingInvalidFile(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			im.SetRGBA(x, y, color.RGBA{R: uint8(x * 30), G: uint8(y * 30), B: 100, A: 255})
		}
	}
	var payload bytes.Buffer
	if err := jpeg.Encode(&payload, im, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload.Bytes())
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "partial.jpg")
	if err := os.WriteFile(dest, []byte("not a complete jpeg"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := FastGet(context.Background(), srv.URL, Options{DestFile: dest, Concurrency: 1, Timeout: 5}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, payload.Bytes()) {
		t.Fatalf("invalid file was not replaced: err=%v got=%q", err, got)
	}
}
