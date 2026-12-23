// Package webkit is the look shared by Akvarelo, Akvokluzo and the
// appliance: colours, header, settings layout, icons and small helpers.
//
// The files are embedded, so they end up inside the binary of the program
// that imports the package; nothing is loaded at run time.
package webkit

import (
	"embed"
	"errors"
	"io/fs"
)

//go:embed kit.css kit.js
var files embed.FS

// With returns pages with kit.css and kit.js added at its root. A file of
// the same name in pages wins, so a changed kit can be tried out from disk.
func With(pages fs.FS) fs.FS { return overlay{pages} }

type overlay struct{ pages fs.FS }

func (o overlay) Open(name string) (fs.File, error) {
	f, err := o.pages.Open(name)
	if (name == "kit.css" || name == "kit.js") && errors.Is(err, fs.ErrNotExist) {
		return files.Open(name)
	}
	return f, err
}
