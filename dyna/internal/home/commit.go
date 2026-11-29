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
	"strconv"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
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
	realHome, err := filepath.EvalSymlinks(h)
	if err != nil {
		return CommitResult{}, err
	}
	var paths []string
	for _, f := range files {
		p := f
		if !filepath.IsAbs(p) {
			p = filepath.Join(cwd, p)
		}
		real := realish(p)
		if !strings.HasPrefix(real, realHome+string(filepath.Separator)) {
			return CommitResult{}, fmt.Errorf("%s 不在 home（%s）里，什么都没提交", f, h)
		}
		paths = append(paths, real[len(realHome)+1:])
	}
	if git(realHome, 0, "rev-parse", "--git-dir").code != 0 {
		return CommitResult{}, fmt.Errorf("%s 不是 git 仓库", h)
	}
	if err := guardDocs(realHome, paths); err != nil {
		return CommitResult{}, err
	}

	if _, err := must(gitRetry(realHome, append([]string{"add", "--"}, paths...)...), "git add "); err != nil {
		return CommitResult{}, err
	}
	var lines []string
	sha := ""
	status, err := must(git(realHome, 0, append([]string{"status", "--porcelain", "--"}, paths...)...), "git status ")
	if err != nil {
		return CommitResult{}, err
	}
	if status == "" {
		lines = append(lines, "列出的文件没有改动，没提交")
	} else {
		if _, err := must(gitRetry(realHome, append([]string{"commit", "-q", "-m", message, "--"}, paths...)...), "git commit "); err != nil {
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
// listed, or a file git ignores, is not there.
func guardDocs(realHome string, rels []string) error {
	// the pathspecs each project's docs/ is taken in by, in the order the projects first come up
	var names []string
	specs := map[string][]string{}
	for _, rel := range rels {
		for _, name := range projectsWhoseDocsAreTakenIn(realHome, rel) {
			if _, ok := specs[name]; !ok {
				names = append(names, name)
			}
			specs[name] = append(specs[name], listedPathspec(name, rel))
		}
	}
	var report []string
	for _, name := range names {
		docs := filepath.Join(realHome, "projects", name, "docs")
		if !isDir(docs) {
			continue
		}
		scope, err := docsScope(realHome, name, specs[name])
		if err != nil {
			return err
		}
		rep, err := CheckDocs(docs, scope)
		if err != nil {
			return err
		}
		if !rep.OK() {
			report = append(report, rep.Describe("projects/"+name+"/docs/"))
		}
	}
	if len(report) == 0 {
		return nil
	}
	return nexterr.New("改掉上面列出的重名文件或链接（或把被链的文件一起列出、放回去），再跑 dyna home commit <消息> <文件>...",
		"home commit 拒绝：知识库没过检查，什么都没提交\n%s", strings.Join(report, "\n"))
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

// docsScope is the files (relative to the project's docs/) that docs/ holds once a commit of the pathspecs is
// made, each with where its text is read from:
//   - under a pathspec: what `git add` of it would put in the commit (tracked, or untracked and not ignored) and
//     the disk still has, read from the work tree. A listed file the disk no longer has is gone: the commit
//     deletes it.
//   - not under any pathspec: what HEAD holds. `git commit -- <paths>` leaves such a file as HEAD has it, whatever
//     another session did to it in the work tree since (edited, deleted, staged), so that is the text that counts.
func docsScope(realHome, project string, pathspecs []string) (map[string]DocText, error) {
	docsRel := "projects/" + project + "/docs"
	scope := map[string]DocText{}
	listed := func(f string) bool {
		for _, s := range pathspecs {
			if f == s || strings.HasPrefix(f, s+"/") {
				return true
			}
		}
		return false
	}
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
		return nil, err
	}
	for _, f := range inCommit {
		if _, err := os.Lstat(filepath.Join(realHome, filepath.FromSlash(f))); err != nil {
			continue // in the index but gone from the disk: this commit deletes it
		}
		scope[strings.TrimPrefix(f, docsRel+"/")] = nil // nil: read from the work tree
	}

	if git(realHome, 0, "rev-parse", "--verify", "-q", "HEAD").code != 0 {
		return scope, nil // no commit yet: nothing is tracked
	}
	inHead, err := namesOf(git(realHome, 0, "--literal-pathspecs", "ls-tree", "-r", "-z", "--name-only", "HEAD", "--", docsRel), "git ls-tree ")
	if err != nil {
		return nil, err
	}
	var heads []string
	for _, f := range inHead {
		if !listed(f) {
			heads = append(heads, f)
		}
	}
	texts, err := headTexts(realHome, heads)
	if err != nil {
		return nil, err
	}
	for _, f := range heads {
		rel := strings.TrimPrefix(f, docsRel+"/")
		if text, ok := texts[f]; ok {
			scope[rel] = func() (string, error) { return text, nil }
		} else {
			scope[rel] = nil // not markdown: only its name counts
		}
	}
	return scope, nil
}

// headTexts reads the markdown files among paths (relative to home) as HEAD holds them, in one git process.
func headTexts(realHome string, paths []string) (map[string]string, error) {
	var want []string
	for _, p := range paths {
		if strings.HasSuffix(p, ".md") {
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
