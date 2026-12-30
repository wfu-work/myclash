//go:build bundled

package client

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBundledCoreExtraction(t *testing.T) {
	root := t.TempDir()
	extract := func() string {
		t.Helper()
		path, err := extractCore(root)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	path := extract()
	if (runtime.GOOS == "windows") != (filepath.Ext(path) == ".exe") {
		t.Fatalf("wrong executable name: %s", path)
	}
	// Reuse the same file, even when the running Windows core holds it open.
	t.Run("reuse", func(t *testing.T) {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		before, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		cached, err := extractCore(root)
		if err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(cached)
		if err != nil || !os.SameFile(before, after) {
			t.Fatalf("valid core was replaced: %v", err)
		}
	})
	if err := os.WriteFile(path, []byte("invalid"), 0700); err != nil {
		t.Fatal(err)
	}
	repaired, err := os.Open(extract())
	if err != nil {
		t.Fatal(err)
	}
	defer repaired.Close()
	if !matchesHash(repaired, coreHash) {
		t.Fatal("corrupted core was not replaced")
	}
}
