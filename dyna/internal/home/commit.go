package home

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// CommitResult is what Commit did: whether a commit was made, its SHA, and the lines to tell the caller.
type CommitResult struct {
	Committed bool
	SHA       string
	Lines     []string
}

type gitRun struct {
	out, err string
	code     int
}

func git(dir string, timeout time.Duration, args ...string) gitRun {
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	r := gitRun{out: so.String(), err: se.String()}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			r.code = ee.ExitCode()
		} else {
			r.code = -1
			r.err += err.Error()
		}
	}
	return r
}

func (r gitRun) text() string {
	if s := strings.TrimSpace(r.err); s != "" {
		return s
	}
	return strings.TrimSpace(r.out)
}

// gitRetry waits a second and tries once more when another session holds the index.
func gitRetry(dir string, args ...string) gitRun {
	r := git(dir, 0, args...)
	if r.code != 0 && strings.Contains(r.err, "index.lock") {
		time.Sleep(time.Second)
		r = git(dir, 0, args...)
	}
	return r
}

func must(r gitRun, what string) (string, error) {
	if r.code != 0 {
		return "", fmt.Errorf("%s失败：%s", what, r.text())
	}
	return strings.TrimSpace(r.out), nil
}

// Commit commits exactly files (relative to cwd, or absolute) to the branch checked out in home, then pulls
// --rebase and pushes when home has an origin. It refuses, and commits nothing, when a file is not inside home,
// home is not a git repository, git refuses, or the docs/ of a project the files belong to breaks one of the
// two rules of CheckDocs (a slug two files share, a `[[…]]` that points at no file).
func Commit(message string, files []string, cwd string, env Env) (CommitResult, error) {
	h := Dir(env)
	if message == "" {
		return CommitResult{}, errors.New("commit 要带提交消息：commit <消息> <文件>...")
	}
	if len(files) == 0 {
		return CommitResult{}, errors.New("commit 要列出文件：commit <消息> <文件>...")
	}
	if !exists(h) {
		return CommitResult{}, fmt.Errorf("home 不存在：%s", h)
	}
	mainHome, err := filepath.EvalSymlinks(h)
	if err != nil {
		return CommitResult{}, err
	}
	// The files are committed in the checkout of home they are in: home itself, or a worktree of home (a
	// multi-repository issue's workspace, whose branch is the issue branch). All of them in the same one.
	realHome := ""
	var reals []string
	for _, f := range files {
		p := f
		if !filepath.IsAbs(p) {
			p = filepath.Join(cwd, p)
		}
		real := realish(p)
		root := mainHome
		if wt, ok := WorktreeOf(nearestDir(real), env); ok {
			root = wt
		}
		if !strings.HasPrefix(real, root+string(filepath.Separator)) {
			return CommitResult{}, fmt.Errorf("%s 不在 home（%s）里，什么都没提交", f, h)
		}
		if realHome != "" && root != realHome {
			return CommitResult{}, fmt.Errorf("%s 在 %s，别的文件在 %s：一次只提交 home 的一个 checkout 里的文件，什么都没提交", f, root, realHome)
		}
		realHome = root
		reals = append(reals, real)
	}
	var paths []string
	for _, real := range reals {
		paths = append(paths, real[len(realHome)+1:])
	}
	if git(realHome, 0, "rev-parse", "--git-dir").code != 0 {
		return CommitResult{}, fmt.Errorf("%s 不是 git 仓库", h)
	}
	if err := guardConflictMarkersInPaths(realHome, paths); err != nil {
		return CommitResult{}, err
	}
	lines, err := guardDocs(realHome, paths)
	if err != nil {
		return CommitResult{}, err
	}

	var normalPaths, forcedPaths []string
	for _, rel := range paths {
		if isListedDesignTmpFile(realHome, rel) {
			forcedPaths = append(forcedPaths, rel)
		} else {
			normalPaths = append(normalPaths, rel)
		}
	}
	if len(normalPaths) > 0 {
		if _, err := must(gitRetry(realHome, append([]string{"--literal-pathspecs", "add", "--"}, normalPaths...)...), "git add "); err != nil {
			return CommitResult{}, err
		}
	}
	if len(forcedPaths) > 0 {
		if _, err := must(gitRetry(realHome, append([]string{"--literal-pathspecs", "add", "-f", "--"}, forcedPaths...)...), "git add -f "); err != nil {
			return CommitResult{}, err
		}
	}
	sha := ""
	status, err := must(git(realHome, 0, append([]string{"--literal-pathspecs", "status", "--porcelain", "--"}, paths...)...), "git status ")
	if err != nil {
		return CommitResult{}, err
	}
	if status == "" {
		lines = append(lines, "列出的文件没有改动，没提交")
	} else {
		if _, err := must(gitRetry(realHome, append([]string{"--literal-pathspecs", "commit", "-q", "-m", message, "--"}, paths...)...), "git commit "); err != nil {
			return CommitResult{}, err
		}
		if sha, err = must(git(realHome, 0, "rev-parse", "HEAD"), "git rev-parse "); err != nil {
			return CommitResult{}, err
		}
		lines = append(lines, fmt.Sprintf("已提交到 home：%s %s", sha[:7], strings.SplitN(message, "\n", 2)[0]))
	}

	if git(realHome, 0, "remote", "get-url", "origin").code == 0 {
		notPushed := func(why string) { lines = append(lines, "home 没推上去："+why) }
		branch := strings.TrimSpace(git(realHome, 0, "symbolic-ref", "--short", "HEAD").out)
		if branch == "" {
			notPushed("home 不在任何分支上")
		} else {
			onRemote := git(realHome, time.Minute, "ls-remote", "--exit-code", "--heads", "origin", branch)
			ok := true
			switch {
			case onRemote.code == 0:
				if pulled := git(realHome, time.Minute, "pull", "--rebase", "--autostash", "origin", branch); pulled.code != 0 {
					git(realHome, 0, "rebase", "--abort")
					notPushed("pull --rebase 失败：" + pulled.text())
					ok = false
				}
			case onRemote.code != 2:
				// 2 = reachable, no such branch yet: nothing to rebase onto, just push
				notPushed(onRemote.text())
				ok = false
			}
			if ok {
				if pushed := git(realHome, time.Minute, "push", "-u", "origin", branch); pushed.code == 0 {
					lines = append(lines, "已推送到 origin")
				} else {
					notPushed(pushed.text())
				}
			}
		}
	}
	return CommitResult{Committed: sha != "", SHA: sha, Lines: lines}, nil
}

// guardDocs refuses when the docs/ of a project that one of the paths (relative to home) takes in would have a
// duplicate slug or a dead link once this commit is made. A path takes a project's docs/ in when it is docs/
// itself, a file under it, or a directory above it (projects/<name>, projects). Only the files docs/ would hold
// then count (docsScope): the ones this commit would add or change, read from the work tree, and the tracked ones
// it leaves alone, read as HEAD holds them. A listed file the disk no longer has counts as gone; a draft nobody
// listed, or a file git ignores (other than an explicitly listed existing file under docs/design/tmp/), is not there.
//
// What docs/ already has wrong in HEAD (a dead link of the same file to the same slug, a slug the same files share)
// is not this commit's doing: it does not refuse the commit, it is only told in the lines returned.
//
// A docs/spec/index.md the paths take in has its table rewritten first to list the specs docs/ will hold
// (specIndexOf): `dyna spec index` lists every spec on the disk, other sessions' uncommitted drafts too. The
// rewrite is written to the disk only once every check has passed; the lines returned say what it changed.
func guardDocs(realHome string, rels []string) ([]string, error) {
	// the pathspecs each project's docs/ is taken in by, in the order the projects first come up
	var names []string
	specs := map[string][]string{}
	forced := map[string][]string{}
	for _, rel := range rels {
		for _, name := range projectsWhoseDocsAreTakenIn(realHome, rel) {
			if _, ok := specs[name]; !ok {
				names = append(names, name)
			}
			ps := listedPathspec(name, rel)
			specs[name] = append(specs[name], ps)
			if isListedDesignTmpFile(realHome, rel) {
				forced[name] = append(forced[name], ps)
			}
		}
	}
	type rewrite struct{ file, text string }
	var report, lines []string
	var rewrites []rewrite
	for _, name := range names {
		docs := filepath.Join(realHome, "projects", name, "docs")
		if !isDir(docs) {
			continue
		}
		scope, head, err := docsScope(realHome, name, specs[name], forced[name])
		if err != nil {
			return nil, err
		}
		if text, line, ok, err := specIndexOf(docs, "projects/"+name+"/docs/", specs[name], scope); err != nil {
			return nil, err
		} else if ok {
			scope[specIndexRel] = func() (string, error) { return text, nil }
			rewrites = append(rewrites, rewrite{filepath.Join(docs, filepath.FromSlash(specIndexRel)), text})
			lines = append(lines, line)
		}
		rep, err := CheckDocs(docs, scope)
		if err != nil {
			return nil, err
		}
		var had DocsReport
		if !rep.OK() && head != nil {
			headRep, err := CheckDocs(docs, head)
			if err != nil {
				return nil, err
			}
			rep, had = rep.Without(headRep)
		}
		if !rep.OK() {
			report = append(report, rep.Describe("projects/"+name+"/docs/"))
		}
		if !had.OK() {
			lines = append(lines, "HEAD 里已有的问题，不是这次提交带进来的，不挡这次提交（改它们要列出那些文件再提交）：\n"+had.Describe("projects/"+name+"/docs/"))
		}
	}
	if len(report) > 0 {
		return nil, nexterr.New("改掉上面列出的重名文件或链接（或把被链的文件一起列出、放回去），再跑 dyna home commit <消息> <文件>...",
			"home commit 拒绝：知识库没过检查，什么都没提交\n%s", strings.Join(report, "\n"))
	}
	for _, r := range rewrites {
		if err := os.WriteFile(r.file, []byte(r.text), 0o644); err != nil {
			return nil, err
		}
	}
	return lines, nil
}

const specIndexRel = "spec/index.md"

var specRow = regexp.MustCompile(`^\|\s*\[\[([^\[\]|]+)\]\]`)

// specIndexOf is the text docs/spec/index.md is committed with when the pathspecs take it in, the disk has it and it
// has its table: the table lists the specs scope holds (docs/spec/<slug>/<slug>.md), each read the way scope says,
// and everything around the table stays as the disk has it. ok is false when there is nothing to rewrite; line says
// which rows the rewrite took out and put in.
func specIndexOf(docs, prefix string, pathspecs []string, scope map[string]DocText) (text, line string, ok bool, err error) {
	if _, in := scope[specIndexRel]; !in || !underAny(prefix+specIndexRel, pathspecs) {
		return "", "", false, nil
	}
	b, err := os.ReadFile(filepath.Join(docs, filepath.FromSlash(specIndexRel)))
	if err != nil {
		return "", "", false, err
	}
	disk := string(b)
	if !spec.HasIndexTable(disk) {
		return "", "", false, nil
	}
	specs := map[string]string{}
	for rel, read := range scope {
		parts := strings.Split(rel, "/")
		if len(parts) != 3 || parts[0] != "spec" || parts[2] != parts[1]+".md" {
			continue
		}
		if read == nil {
			read = func() (string, error) {
				b, err := os.ReadFile(filepath.Join(docs, filepath.FromSlash(rel)))
				return string(b), err
			}
		}
		md, err := read()
		if err != nil {
			return "", "", false, err
		}
		specs[parts[1]] = md
	}
	text = spec.IndexOf(disk, specs)
	if text == disk {
		return "", "", false, nil
	}
	rowsOf := func(t string) map[string]bool {
		out := map[string]bool{}
		for _, l := range strings.Split(t, "\n") {
			if m := specRow.FindStringSubmatch(l); m != nil {
				out[strings.TrimSpace(m[1])] = true
			}
		}
		return out
	}
	before, after := rowsOf(disk), rowsOf(text)
	var out, in []string
	for s := range before {
		if !after[s] {
			out = append(out, "[["+s+"]]")
		}
	}
	for s := range after {
		if !before[s] {
			in = append(in, "[["+s+"]]")
		}
	}
	sort.Strings(out)
	sort.Strings(in)
	line = prefix + specIndexRel + " 的表按这次提交里会有的 spec 重写"
	if len(out) > 0 {
		line += "；去掉 " + strings.Join(out, "、") + "（这次提交里没有这份 spec，它提交时再列进来）"
	}
	if len(in) > 0 {
		line += "；加上 " + strings.Join(in, "、")
	}
	return text, line, true, nil
}

// underAny tells a path (relative to home) that one of the pathspecs is or is a directory above.
func underAny(f string, pathspecs []string) bool {
	for _, s := range pathspecs {
		if f == s || strings.HasPrefix(f, s+"/") {
			return true
		}
	}
	return false
}

// listedPathspec is where a listed path reaches into a project's docs/: itself when it is docs/ or below, the
// whole docs/ when it is above.
func listedPathspec(project, rel string) string {
	clean := filepath.ToSlash(filepath.Clean(rel))
	docs := "projects/" + project + "/docs"
	if clean == docs || strings.HasPrefix(clean, docs+"/") {
		return clean
	}
	return docs
}

func isListedDesignTmpFile(realHome, rel string) bool {
	parts := strings.Split(filepath.ToSlash(filepath.Clean(rel)), "/")
	if len(parts) < 6 || parts[0] != "projects" || parts[2] != "docs" || parts[3] != "design" || parts[4] != "tmp" {
		return false
	}
	info, err := os.Stat(filepath.Join(realHome, filepath.FromSlash(rel)))
	return err == nil && !info.IsDir()
}

// docsScope is the files (relative to the project's docs/) that docs/ holds once a commit of the pathspecs is
// made, each with where its text is read from:
//   - under a pathspec: what `git add` of it would put in the commit (tracked, or untracked and not ignored) and
//     the disk still has, read from the work tree. A listed file the disk no longer has is gone: the commit
//     deletes it.
//   - in forced: explicitly listed existing files under docs/design/tmp/, read from the work tree even when
//     git ignores that directory.
//   - not under any pathspec: what HEAD holds. `git commit -- <paths>` leaves such a file as HEAD has it, whatever
//     another session did to it in the work tree since (edited, deleted, staged), so that is the text that counts.
//
// head is the files docs/ holds in HEAD, each read as HEAD holds it; nil when there is no commit yet.
func docsScope(realHome, project string, pathspecs, forced []string) (scope, head map[string]DocText, err error) {
	docsRel := "projects/" + project + "/docs"
	scope = map[string]DocText{}
	listed := func(f string) bool { return underAny(f, pathspecs) }
	namesOf := func(r gitRun, what string) ([]string, error) {
		if r.code != 0 {
			return nil, fmt.Errorf("%s失败：%s", what, r.text())
		}
		var out []string
		for _, f := range strings.Split(r.out, "\x00") {
			if strings.HasPrefix(f, docsRel+"/") {
				out = append(out, f)
			}
		}
		return out, nil
	}

	inCommit, err := namesOf(git(realHome, 0, append([]string{"--literal-pathspecs", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}, pathspecs...)...), "git ls-files ")
	if err != nil {
		return nil, nil, err
	}
	for _, f := range inCommit {
		if _, err := os.Lstat(filepath.Join(realHome, filepath.FromSlash(f))); err != nil {
			continue // in the index but gone from the disk: this commit deletes it
		}
		scope[strings.TrimPrefix(f, docsRel+"/")] = nil // nil: read from the work tree
	}
	for _, f := range forced {
		if !strings.HasPrefix(f, docsRel+"/") {
			continue
		}
		if _, err := os.Stat(filepath.Join(realHome, filepath.FromSlash(f))); err != nil {
			continue
		}
		scope[strings.TrimPrefix(f, docsRel+"/")] = nil
	}

	if git(realHome, 0, "rev-parse", "--verify", "-q", "HEAD").code != 0 {
		return scope, nil, nil // no commit yet: nothing is tracked
	}
	inHead, err := namesOf(git(realHome, 0, "--literal-pathspecs", "ls-tree", "-r", "-z", "--name-only", "HEAD", "--", docsRel), "git ls-tree ")
	if err != nil {
		return nil, nil, err
	}
	texts, err := headTexts(realHome, inHead)
	if err != nil {
		return nil, nil, err
	}
	head = map[string]DocText{}
	for _, f := range inHead {
		rel := strings.TrimPrefix(f, docsRel+"/")
		var read DocText // nil: not markdown, only its name counts
		if text, ok := texts[f]; ok {
			read = func() (string, error) { return text, nil }
		}
		head[rel] = read
		if !listed(f) {
			scope[rel] = read
		}
	}
	return scope, head, nil
}

// headTexts reads the markdown files among paths (relative to home) as HEAD holds them, in one git process.
func headTexts(realHome string, paths []string) (map[string]string, error) {
	var want []string
	for _, p := range paths {
		if isMarkdown(p) {
			want = append(want, p)
		}
	}
	out := map[string]string{}
	if len(want) == 0 {
		return out, nil
	}
	var in strings.Builder
	for _, p := range want {
		in.WriteString("HEAD:" + p + "\n")
	}
	cmd := exec.Command("git", "cat-file", "--batch")
	cmd.Dir = realHome
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.Stdin = strings.NewReader(in.String())
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git cat-file 失败：%s %v", strings.TrimSpace(se.String()), err)
	}
	r := bufio.NewReader(&so)
	for _, p := range want {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("git cat-file 的输出读不下去：%v", err)
		}
		fields := strings.Fields(header)
		if len(fields) != 3 { // "<name> missing"
			return nil, fmt.Errorf("git cat-file 读不到 HEAD:%s：%s", p, strings.TrimSpace(header))
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, fmt.Errorf("git cat-file 的输出读不懂：%s", strings.TrimSpace(header))
		}
		body := make([]byte, size+1) // the content and the newline that ends it
		if _, err := io.ReadFull(r, body); err != nil {
			return nil, fmt.Errorf("git cat-file 的输出读不下去：%v", err)
		}
		out[p] = string(body[:size])
	}
	return out, nil
}

// projectsWhoseDocsAreTakenIn names the projects whose docs/ a path relative to home covers.
func projectsWhoseDocsAreTakenIn(realHome, rel string) []string {
	parts := strings.Split(filepath.ToSlash(filepath.Clean(rel)), "/")
	switch {
	case parts[0] == ".", len(parts) == 1 && parts[0] == "projects":
		entries, _ := os.ReadDir(filepath.Join(realHome, "projects"))
		var names []string
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
		return names
	case parts[0] != "projects":
		return nil
	case len(parts) == 2, parts[2] == "docs":
		return []string{parts[1]}
	}
	return nil
}
