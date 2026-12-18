// Package engine carries the Python audio engine inside the application.
//
// The application has no project folder to read the engine from: on first
// launch it installs a private Python runtime and writes these files next to
// it (see internal/studio/bootstrap.go).
package engine

import "embed"

// Files holds the Python sources and the dependency list. They are written to
// the managed runtime folder before its dependencies are installed.
//
//go:embed worker.py channels.py messages.py prefetch.py requirements.txt
var Files embed.FS

// Names lists the embedded files, so a change to requirements.txt hashes the
// same set that gets written to disk.
func Names() []string {
	return []string{"worker.py", "channels.py", "messages.py", "prefetch.py", "requirements.txt"}
}
