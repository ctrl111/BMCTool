package webui_test

import (
	"io/fs"
	"testing"

	"github.com/bmctool/bmctool/internal/webui"
)

func TestEmbeddedIndexExists(t *testing.T) {
	sub, err := webui.FS()
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 10 {
		t.Fatalf("index.html too small: %d", len(data))
	}
	t.Logf("index.html bytes=%d", len(data))
	_ = fs.WalkDir(sub, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			t.Log("file:", path)
		}
		return nil
	})
}
