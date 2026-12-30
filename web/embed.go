// Package web embeds the built frontend in the Go binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Pages is the page list shared by the server and the frontend.
//
//go:embed pages.json
var Pages []byte

func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // only possible if the embed pattern above is wrong
	}
	return sub
}
