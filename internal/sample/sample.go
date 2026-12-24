// Package sample holds three small invented cases.
package sample

import (
	"embed"
	"io/fs"
)

//go:embed data
var files embed.FS

// Names are the invented cases, one for each answer.
var Names = []string{"healthy", "damaged", "missing-ledger"}

// Folder returns the files of one case.
func Folder(name string) (fs.FS, error) { return fs.Sub(files, "data/"+name) }
