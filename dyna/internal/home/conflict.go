package home

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

type conflictHit struct {
	rel   string
	lines []int
}

func formatConflictHits(hits []conflictHit) string {
	sort.Slice(hits, func(i, j int) bool { return hits[i].rel < hits[j].rel })
	lines := make([]string, len(hits))
	for i, h := range hits {
		lines[i] = fmt.Sprintf("  %s:%s", h.rel, spec.FormatConflictLines(h.lines))
	}
	return strings.Join(lines, "\n")
}

// guardConflictMarkersInPaths refuses when any existing non-binary file covered by paths in realHome
// contains unresolved git conflict markers.
func guardConflictMarkersInPaths(realHome string, paths []string) error {
	seen := map[string]bool{}
	var candidates []string
	add := func(rel string) {
		rel = filepath.ToSlash(filepath.Clean(rel))
		if rel == "" || rel == "." || seen[rel] {
			return
		}
		seen[rel] = true
		candidates = append(candidates, rel)
	}

	r := git(realHome, 0, append([]string{"--literal-pathspecs", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}, paths...)...)
	if r.code == 0 {
		for _, f := range splitNull(r.out) {
			add(f)
		}
	}
	for _, p := range paths {
		if isListedDesignTmpFile(realHome, p) {
			add(p)
		}
	}

	var hits []conflictHit
	for _, rel := range candidates {
		abs := filepath.Join(realHome, filepath.FromSlash(rel))
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			continue
		}
		b, err := os.ReadFile(abs)
		if err != nil || spec.IsBinary(b) {
			continue
		}
		if bad := spec.ConflictMarkerLines(string(b), isMarkdown(rel)); len(bad) > 0 {
			hits = append(hits, conflictHit{rel: rel, lines: bad})
		}
	}
	if len(hits) == 0 {
		return nil
	}
	return nexterr.New(
		"解完上面列出的冲突标记后再跑 dyna home commit <消息> <文件>...",
		"home commit 拒绝：以下文件有未解决的冲突标记，什么都没提交\n%s",
		formatConflictHits(hits),
	)
}

// checkConflictMarkersInGitRef reads each rel from git object `<refPrefix><rel>` (`:` for index, `branch:` for a branch)
// and returns any unresolved conflict marker hits.
func checkConflictMarkersInGitRef(dir, refPrefix string, rels []string) ([]conflictHit, error) {
	var hits []conflictHit
	for _, rel := range rels {
		if rel == "" {
			continue
		}
		r := git(dir, 0, "show", refPrefix+rel)
		if r.code != 0 {
			return nil, fmt.Errorf("读取 %s%s 失败：%s", refPrefix, rel, r.text())
		}
		if spec.IsBinary([]byte(r.out)) {
			continue
		}
		if bad := spec.ConflictMarkerLines(r.out, isMarkdown(rel)); len(bad) > 0 {
			hits = append(hits, conflictHit{rel: rel, lines: bad})
		}
	}
	return hits, nil
}

func splitNull(s string) []string {
	var out []string
	for _, p := range strings.Split(s, "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
