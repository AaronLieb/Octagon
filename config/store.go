package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ReadJSON decodes a file in the config directory into v. A missing file leaves
// v unchanged and is not an error.
func ReadJSON(fileName string, v any) error {
	path := GetConfigPath() + fileName
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s is not valid JSON, fix it by hand and try again: %w", path, err)
	}
	return nil
}

// WriteJSON replaces a file in the config directory with v encoded as JSON. It
// writes a temporary file and renames it, so a crash can't leave half a file.
func WriteJSON(fileName string, v any) error {
	return writeJSON(fileName, v, 0o644)
}

// WriteJSONPrivate is WriteJSON for secrets: only the owner can read the file.
func WriteJSONPrivate(fileName string, v any) error {
	return writeJSON(fileName, v, 0o600)
}

func writeJSON(fileName string, v any, mode os.FileMode) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}

	path := GetConfigPath() + fileName
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	// Renaming over a symlink would replace the link, so write to its target.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // fails harmlessly after a successful rename

	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Chmod(mode), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
