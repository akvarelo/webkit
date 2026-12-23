package webkit

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestWith(t *testing.T) {
	web := With(fstest.MapFS{"index.html": {Data: []byte("page")}})
	for _, name := range []string{"index.html", "kit.css", "kit.js"} {
		if b, err := fs.ReadFile(web, name); err != nil || len(b) == 0 {
			t.Errorf("%s: %d bytes, %v", name, len(b), err)
		}
	}
	if _, err := web.Open("webkit.go"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("webkit.go: %v, want not found", err)
	}
	own := With(fstest.MapFS{"kit.css": {Data: []byte("own")}})
	if b, _ := fs.ReadFile(own, "kit.css"); string(b) != "own" {
		t.Errorf("kit.css = %.20q, want the page's own file", b)
	}
}
