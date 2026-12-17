// Package canvas is `dyna design canvas`: a design canvas on upstream's infinite canvas. `init` makes a new one in
// a directory: upstream's canvas.js (with the annotate.js it loads) and LICENSE, byte for byte, and our first
// version v1.html with one example block. A canvas directory with v<N>.html and no canvas.js is an old canvas (one
// HTML per version, ?state= per state); init leaves it as it is.
package canvas

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/upstream"
)

// Script is the canvas script's file name in a canvas directory: having it is what makes a canvas a new one.
const Script = "canvas.js"

// ExampleID is the id of the example block in a new canvas's v1.html.
const ExampleID = "example-default--mobile"

//go:embed v1.html
var firstVersion []byte

//go:embed flow.js
var flowScript []byte

// version is a canvas version's page: v<N>.html.
var version = regexp.MustCompile(`^v[0-9]+\.html$`)

// Outcome is what Init found and did.
type Outcome int

const (
	// Created: the directory had no canvas; the files are written.
	Created Outcome = iota
	// AlreadyNew: the directory has canvas.js; nothing was written.
	AlreadyNew
)

// OldCanvasError is a directory with v<N>.html and no canvas.js: an old canvas, drawn on as it is.
type OldCanvasError struct {
	Dir      string
	Versions []string
}

func (e *OldCanvasError) Error() string {
	return fmt.Sprintf("%s 是旧画布（有 %s，没有 %s）：照旧画下去，不改成新画布；没有写任何文件", e.Dir, strings.Join(e.Versions, "、"), Script)
}

// file is one file a new canvas gets: its name in the directory and its bytes.
type file struct {
	name string
	data func() ([]byte, error)
}

func fromUpstream(path string) func() ([]byte, error) {
	return func() ([]byte, error) { return upstream.Read(path) }
}

// Files are the files Init writes, in order.
var files = []file{
	{Script, fromUpstream("canvas/canvas.js")},
	{"annotate.js", fromUpstream("canvas/annotate.js")}, // canvas.js loads it from beside itself (comments on blocks)
	{"flow.js", func() ([]byte, error) { return flowScript, nil }},
	{"LICENSE", fromUpstream("LICENSE")}, // MIT: goes wherever canvas.js goes
	{"v1.html", func() ([]byte, error) { return firstVersion, nil }},
}

// Init makes a new canvas in dir (creating dir when it is not there) and returns the files it wrote. It writes
// nothing when dir already has canvas.js (AlreadyNew), and nothing when dir is an old canvas (*OldCanvasError) or
// already holds a file it would write.
func Init(dir string) (Outcome, []string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, nil, err
	}
	have := map[string]bool{}
	var versions []string
	for _, e := range entries {
		have[e.Name()] = true
		if version.MatchString(e.Name()) {
			versions = append(versions, e.Name())
		}
	}
	if have[Script] {
		return AlreadyNew, nil, nil
	}
	if len(versions) > 0 {
		sort.Strings(versions)
		return 0, nil, &OldCanvasError{Dir: dir, Versions: versions}
	}
	var clash []string
	for _, f := range files {
		if have[f.name] {
			clash = append(clash, f.name)
		}
	}
	if len(clash) > 0 {
		return 0, nil, fmt.Errorf("%s 已有 %s，却没有 %s：不像画布目录，没有写任何文件；换一个空目录", dir, strings.Join(clash, "、"), Script)
	}
	data := make([][]byte, len(files))
	for i, f := range files {
		if data[i], err = f.data(); err != nil {
			return 0, nil, err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, nil, err
	}
	var wrote []string
	for i, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), data[i], 0o644); err != nil {
			return 0, wrote, err
		}
		wrote = append(wrote, f.name)
	}
	return Created, wrote, nil
}
