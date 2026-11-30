package report

// The canvas directory: which versions are in it, and which files the latest one loads (the files that have to
// travel with the page for its frame to show anything).

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Version is one `v<N>.html` of the canvas directory.
type Version struct {
	N     int
	Label string // v3
	File  string // v3.html
}

var versionFile = regexp.MustCompile(`^v([1-9]\d*)\.html$`)

// listVersions is the versions in dir, lowest first.
func listVersions(dir string) ([]Version, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("cannot read the canvas directory %s: %s", dir, reason(err))
	}
	var vs []Version
	for _, e := range entries {
		if m := versionFile.FindStringSubmatch(e.Name()); m != nil && !e.IsDir() {
			n, _ := strconv.Atoi(m[1])
			vs = append(vs, Version{N: n, Label: "v" + m[1], File: e.Name()})
		}
	}
	if len(vs) == 0 {
		return nil, fmt.Errorf("the canvas directory %s has no v<N>.html", dir)
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].N < vs[j].N })
	return vs, nil
}

var (
	// tags whose src / href / poster / srcset / data load something (an <a href> is a link, not a load)
	loadingTag  = regexp.MustCompile(`(?is)<(link|img|script|source|video|audio|track|embed|iframe|image|use|input|object)\b([^>]*)>`)
	loadingAttr = regexp.MustCompile(`(?is)\b(src|href|poster|srcset|data|xlink:href)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	cssURL      = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)\s]*))\s*\)`)
	cssImport   = regexp.MustCompile(`(?i)@import\s+(?:"([^"]*)"|'([^']*)')`)
	schemeRe    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

// canvasFiles is the files (paths relative to dir, slash-separated) the page `start` loads, and the problems: a file
// that is not there, one outside dir, one addressed from the site root. The stylesheets it loads are read in turn.
func canvasFiles(dir, start string) (files []string, problems []string) {
	seen := map[string]bool{}
	var visit func(from string, text string, html bool)
	visit = func(from, text string, html bool) {
		var refs []string
		add := func(vals ...string) {
			for _, v := range vals {
				if v != "" {
					refs = append(refs, v)
				}
			}
		}
		if html {
			for _, tag := range loadingTag.FindAllStringSubmatch(text, -1) {
				for _, a := range loadingAttr.FindAllStringSubmatch(tag[2], -1) {
					val := a[2] + a[3] + a[4]
					if strings.EqualFold(a[1], "srcset") {
						for _, part := range strings.Split(val, ",") {
							if f := strings.Fields(part); len(f) > 0 {
								add(f[0])
							}
						}
						continue
					}
					add(val)
				}
			}
		}
		for _, m := range cssURL.FindAllStringSubmatch(text, -1) {
			add(m[1] + m[2] + m[3])
		}
		for _, m := range cssImport.FindAllStringSubmatch(text, -1) {
			add(m[1] + m[2])
		}
		for _, ref := range refs {
			ref = strings.TrimSpace(ref)
			if ref == "" || strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "//") || schemeRe.MatchString(ref) {
				continue
			}
			if i := strings.IndexAny(ref, "?#"); i >= 0 {
				ref = ref[:i]
			}
			if u, err := url.PathUnescape(ref); err == nil {
				ref = u
			}
			if ref == "" {
				continue
			}
			if strings.HasPrefix(ref, "/") {
				problems = append(problems, fmt.Sprintf("%s loads %s from the site root; the page is served from its own directory, so write the address relative to the canvas", from, ref))
				continue
			}
			rel := path.Join(path.Dir(from), ref)
			if rel == ".." || strings.HasPrefix(rel, "../") {
				problems = append(problems, fmt.Sprintf("%s loads %s, which is outside the canvas directory and cannot travel with the page", from, ref))
				continue
			}
			if seen[rel] {
				continue
			}
			full := filepath.Join(dir, filepath.FromSlash(rel))
			info, err := os.Stat(full)
			if err != nil || info.IsDir() {
				seen[rel] = true
				problems = append(problems, fmt.Sprintf("%s loads %s, which is not in the canvas directory", from, rel))
				continue
			}
			seen[rel] = true
			files = append(files, rel)
			if strings.EqualFold(path.Ext(rel), ".css") {
				if b, err := os.ReadFile(full); err == nil {
					visit(rel, string(b), false)
				}
			}
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, start))
	if err != nil {
		return nil, []string{fmt.Sprintf("cannot read %s: %s", start, reason(err))}
	}
	visit(start, string(b), true)
	sort.Strings(files)
	return files, problems
}
