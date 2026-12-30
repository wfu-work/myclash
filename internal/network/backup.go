package network

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Fully persist the original settings before writing the first system entry.
func saveBackup(path string, b any, update bool) error {
	var f *os.File
	var e error
	if update {
		f, e = os.CreateTemp(filepath.Dir(path), ".restore-*")
	} else {
		f, e = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	}
	if e != nil {
		return e
	}
	e = json.NewEncoder(f).Encode(b)
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e == nil && update {
		e = os.Rename(f.Name(), path)
	}
	if e != nil {
		os.Remove(f.Name())
	}
	return e
}
