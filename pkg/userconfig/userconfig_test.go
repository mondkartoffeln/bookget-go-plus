package userconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoadAndLegacyShape(t *testing.T) {
	tmp := t.TempDir()
	// os.UserConfigDir uses APPDATA on Windows and XDG_CONFIG_HOME on Linux.
	t.Setenv("APPDATA", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	wantDir := filepath.Join(tmp, "Downloads", "我的书")
	if err := Save(Config{DownloadDir: wantDir}); err != nil {
		t.Fatal(err)
	}
	got, found, err := Load()
	if err != nil || !found {
		t.Fatalf("Load: found=%v err=%v", found, err)
	}
	if got.DownloadDir != wantDir || got.Version != SchemaVersion {
		t.Fatalf("Load got %+v", got)
	}
}

func TestLoadFileMissingDistinguished(t *testing.T) {
	cfg, found, err := LoadFile(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil || found || cfg.DownloadDir != "" {
		t.Fatalf("missing file: %+v %v %v", cfg, found, err)
	}
}

func TestLegacyRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".bookget_pref.json")
	if err := os.WriteFile(p, []byte(`{"download_dir":"/tmp/我的书"}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, found, err := LoadLegacy(p)
	if err != nil || !found || got.DownloadDir != "/tmp/我的书" {
		t.Fatalf("legacy: %+v found=%v err=%v", got, found, err)
	}
}

func TestCorruptConfigIsReported(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{not-json"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, found, err := Load(); err == nil || !found {
		t.Fatalf("corrupt config: found=%v err=%v", found, err)
	}
}
