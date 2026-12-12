// Package upstream is github.com/ibelick/skills' skills/extract-taste (MIT, Julien Thibeaut), vendored byte for
// byte with the repository's LICENSE: canvas/canvas.js (the infinite canvas a design canvas runs on, with
// canvas/annotate.js beside it), measure.mjs (measures an outside reference), canvas/index.html (the taste-card
// example) and SKILL.md (kept to compare against, never shipped as ours). The directory is not called skills/ so
// skill-lint does not take that SKILL.md for one of ours.
//
// UPSTREAM.json beside the files says where they came from and each file's sha256; a test holds the files to it.
// To follow upstream: overwrite the files, update UPSTREAM.json, run the tests; when a test goes red, change our
// side, not the files. The daily release workflow opens an issue when upstream's directory moves past path_commit
// (scripts/canvas-upstream.mjs).
package upstream

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
)

//go:embed extract-taste
var embedded embed.FS

// ManifestFile is the record of where the vendored files came from, in the same directory as them.
const ManifestFile = "UPSTREAM.json"

// Manifest is UPSTREAM.json.
type Manifest struct {
	Repo       string `json:"repo"`
	Path       string `json:"path"`
	Commit     string `json:"commit"`      // upstream's main when the files were taken
	PathCommit string `json:"path_commit"` // the last upstream commit that changed Path
	SyncedAt   string `json:"synced_at"`
	License    string `json:"license"`
	// Files is each vendored file (path inside the directory) to its sha256, hex.
	Files map[string]string `json:"files"`
}

// Files is the vendored directory: the upstream files and UPSTREAM.json, paths relative to it.
func Files() fs.FS {
	sub, err := fs.Sub(embedded, "extract-taste")
	if err != nil {
		panic(err)
	}
	return sub
}

// Read is one vendored file, by its path inside the directory (e.g. "canvas/canvas.js").
func Read(name string) ([]byte, error) { return fs.ReadFile(Files(), name) }

// ReadManifest is UPSTREAM.json of a vendored directory.
func ReadManifest(fsys fs.FS) (Manifest, error) {
	var m Manifest
	raw, err := fs.ReadFile(fsys, ManifestFile)
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("%s: %v", ManifestFile, err)
	}
	return m, nil
}

// Verify holds a vendored directory to its UPSTREAM.json: one line per file whose sha256 differs, per file the
// manifest lists that is not there, and per file there that the manifest does not list. None means untouched.
func Verify(fsys fs.FS) []string {
	m, err := ReadManifest(fsys)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	seen := map[string]bool{}
	err = fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || path == ManifestFile {
			return nil
		}
		seen[path] = true
		want, listed := m.Files[path]
		if !listed {
			problems = append(problems, fmt.Sprintf("%s: not upstream's (UPSTREAM.json does not list it)", path))
			return nil
		}
		raw, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		if got := hex.EncodeToString(sum[:]); got != want {
			problems = append(problems, fmt.Sprintf("%s: changed since it was taken from upstream (sha256 %s, UPSTREAM.json says %s)", path, got, want))
		}
		return nil
	})
	if err != nil {
		problems = append(problems, err.Error())
	}
	var missing []string
	for path := range m.Files {
		if !seen[path] {
			missing = append(missing, fmt.Sprintf("%s: listed in UPSTREAM.json but missing", path))
		}
	}
	sort.Strings(missing)
	return append(problems, missing...)
}
