// Package storepage holds the store page, the Flutter web build from
// frontend/, embedded into the humhive binary (D27 in
// plans/first-workflow-skeleton.md).
//
// The build goes in dist/, which `rake page:build` fills (`rake build`
// builds the page and then bin/humhive, the binary to run). Git tracks only
// dist/placeholder.txt there, so go build and go test work without Flutter:
// a binary built that way has no store page (no index.html), and the store
// says so at /. The build never writes a file of that name, so building the
// page leaves git status clean. The store doesn't serve the placeholder.
package storepage

import (
	"embed"
	"io/fs"
)

// Placeholder is the one file in dist/ that git tracks.
const Placeholder = "placeholder.txt"

// all: so files whose names start with . or _ are kept, should a build have
// any.
//
//go:embed all:dist
var dist embed.FS

// Files returns the build, with index.html at its root once the page has
// been built.
func Files() fs.FS {
	// fs.Sub only fails for an invalid directory name, which "dist" isn't.
	files, _ := fs.Sub(dist, "dist")
	return files
}
