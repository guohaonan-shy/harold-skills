package upstream

import (
	"strings"
	"testing"
	"testing/fstest"
)

// The vendored files are upstream's, byte for byte: UPSTREAM.json records each one's sha256, and nobody edits
// them by hand (spec: follow upstream by overwriting the files and updating UPSTREAM.json, never by editing them).
func TestTheEmbeddedFilesAreTheOnesUpstreamJSONRecords(t *testing.T) {
	if problems := Verify(Files()); len(problems) > 0 {
		t.Fatalf("the vendored upstream files drifted from UPSTREAM.json:\n%s", strings.Join(problems, "\n"))
	}
}

func TestUpstreamJSONSaysWhereTheFilesCameFrom(t *testing.T) {
	m, err := ReadManifest(Files())
	if err != nil {
		t.Fatal(err)
	}
	if m.Repo != "ibelick/skills" || m.Path != "skills/extract-taste" {
		t.Errorf("repo/path: %q %q", m.Repo, m.Path)
	}
	for name, v := range map[string]string{"commit": m.Commit, "path_commit": m.PathCommit} {
		if len(v) != 40 {
			t.Errorf("%s is not a full commit sha: %q", name, v)
		}
	}
	if m.SyncedAt == "" || !strings.HasPrefix(m.License, "MIT") {
		t.Errorf("synced_at %q, license %q", m.SyncedAt, m.License)
	}
	for _, f := range []string{"canvas/canvas.js", "canvas/annotate.js", "LICENSE", "measure.mjs"} {
		if _, ok := m.Files[f]; !ok {
			t.Errorf("UPSTREAM.json does not list %s", f)
		}
	}
}

// A copy of the vendored set with one change made to it.
func tampered(t *testing.T, change func(fstest.MapFS)) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	for _, name := range []string{ManifestFile, "LICENSE", "SKILL.md", "measure.mjs", "canvas/canvas.js", "canvas/annotate.js", "canvas/index.html"} {
		raw, err := Read(name)
		if err != nil {
			t.Fatal(err)
		}
		m[name] = &fstest.MapFile{Data: raw}
	}
	change(m)
	return m
}

func TestOneCharacterChangedInAVendoredFileIsCaughtByName(t *testing.T) {
	m := tampered(t, func(m fstest.MapFS) {
		b := append([]byte{}, m["canvas/canvas.js"].Data...)
		b[10] ^= 1
		m["canvas/canvas.js"].Data = b
	})
	got := strings.Join(Verify(m), "\n")
	if !strings.Contains(got, "canvas/canvas.js") || strings.Contains(got, "measure.mjs") {
		t.Fatalf("want only canvas/canvas.js named, got:\n%s", got)
	}
}

func TestAFileTooManyOrTooFewIsCaughtByName(t *testing.T) {
	extra := tampered(t, func(m fstest.MapFS) { m["canvas/extra.js"] = &fstest.MapFile{Data: []byte("x")} })
	if got := strings.Join(Verify(extra), "\n"); !strings.Contains(got, "canvas/extra.js") {
		t.Fatalf("an extra file is not reported: %q", got)
	}
	missing := tampered(t, func(m fstest.MapFS) { delete(m, "measure.mjs") })
	if got := strings.Join(Verify(missing), "\n"); !strings.Contains(got, "measure.mjs") {
		t.Fatalf("a missing file is not reported: %q", got)
	}
}
