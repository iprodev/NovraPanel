// SPDX-License-Identifier: AGPL-3.0-or-later

// Package web is the panel's page, built from this directory into dist.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Files is the built page, index.html at its top.
func Files() fs.FS {
	f, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return f
}
