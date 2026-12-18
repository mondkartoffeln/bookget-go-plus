// Package userconfig stores Bookget's per-user settings outside the program
// directory, so an installed executable can be read-only and moved freely.
package userconfig

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"bookget/pkg/safefile"
)

const (
	SchemaVersion = 1
	DirName       = "bookget"
	FileName      = "config.json"
)

type Config struct {
	Version     int    `json:"version"`
	DownloadDir string `json:"download_dir"`
}

// Dir is the per-user configuration directory:
//   - Windows: %AppData%\bookget
//   - Linux:   $XDG_CONFIG_HOME/bookget or ~/.config/bookget
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, DirName), nil
}

func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, FileName), nil
}

// Load returns (config, found, error). A missing file is not an error.
func Load() (Config, bool, error) {
	path, err := Path()
	if err != nil {
		return Config{}, false, err
	}
	return LoadFile(path)
}

func LoadFile(path string) (Config, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, false, nil
	}
	if err != nil {
		return Config{}, false, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, true, err
	}
	if cfg.Version != 0 && cfg.Version != SchemaVersion {
		return Config{}, true, errors.New("配置文件版本不受支持")
	}
	cfg.Version = SchemaVersion
	return cfg, true, nil
}

func Save(cfg Config) error {
	path, err := Path()
	if err != nil {
		return err
	}
	cfg.Version = SchemaVersion
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return safefile.WriteFileAtomic(path, data, 0600)
}

// Legacy is the preference shape used by the original local fork.
type Legacy struct {
	DownloadDir string `json:"download_dir"`
}

// LoadLegacy reads the old executable-directory preference when it exists.
// The caller decides whether a successful value should be migrated and saved.
func LoadLegacy(path string) (Legacy, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Legacy{}, false, nil
	}
	if err != nil {
		return Legacy{}, false, err
	}
	var legacy Legacy
	if err := json.Unmarshal(data, &legacy); err != nil {
		return Legacy{}, true, err
	}
	return legacy, true, nil
}

// DefaultDownloadDir is used when the user has not supplied a directory in
// this run and has no saved preference. It never uses an account name in
// source code and avoids the executable directory.
func DefaultDownloadDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "Downloads", "bookget")
	}
	if cwd, err := os.Getwd(); err == nil {
		return filepath.Join(cwd, "downloads")
	}
	return filepath.Join(".", "downloads")
}
