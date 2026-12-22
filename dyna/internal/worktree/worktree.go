// Package worktree is the `worktree` module: make, list and remove the git worktrees sessions work in, and the
// guard that stops a hand-written `git worktree remove` (it neither unlocks nor deletes the branch).
//
// Where a worktree goes and which branch it gets are this package's own rules: beside the main checkout, in
// `<main checkout's parent>/<repository name>-worktrees/<name>`, on `issue/<name>`, from `origin/<base>`.
package worktree

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/gitrun"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// Deps is what the commands reach outside the process through.
type Deps struct {
	Stdin  io.Reader
	Stdout io.Writer
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

func leaf(use, short, caller, next string, run func(cmd *cobra.Command, args []string) error) *cobra.Command {
	c := &cobra.Command{Use: use, Short: short, SilenceUsage: true, SilenceErrors: true, RunE: run}
	registry.Mark(c, caller, next)
	return c
}

// Command is the `worktree` module.
func Command(d Deps) *cobra.Command {
	root := registry.Group("worktree", "git worktree 的建、列、删（删时先解锁、再删 worktree、再删分支），和拦手写 git worktree remove 的护栏")
	root.AddCommand(addCommand(d), embedCommand(d), listCommand(d), removeCommand(d), guardCommand(d))
	return root
}

const repoUsage = "主 checkout 的目录（建和删用同一个路径）；不给就用当前目录"

// entry is one worktree as `git worktree list --porcelain` reports it.
type entry struct {
	Path     string
	Branch   string // short name; empty when detached
	Detached bool
	Locked   bool
}

func listEntries(repo string) ([]entry, error) {
	out, err := gitrun.Run(repo, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var all []entry
	var cur *entry
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			all = append(all, entry{Path: strings.TrimPrefix(line, "worktree ")})
			cur = &all[len(all)-1]
		case cur == nil:
		case strings.HasPrefix(line, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case line == "detached":
			cur.Detached = true
		case line == "locked" || strings.HasPrefix(line, "locked "):
			cur.Locked = true
		}
	}
	return all, nil
}

// realPath is p with symlinks resolved when it exists, so two spellings of one directory compare equal.
func realPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// findEntry is the worktree at path, if the repository lists one there.
func findEntry(all []entry, path string) (entry, int, bool) {
	want := realPath(path)
	for i, e := range all {
		if realPath(e.Path) == want {
			return e, i, true
		}
	}
	return entry{}, -1, false
}

// mainCheckout is the main checkout of the repository that dir (or the current directory) belongs to. When dir
// is itself the main checkout it is returned as spelled, so adding and removing use the same path.
func mainCheckout(dir string) (string, error) {
	out, err := gitrun.Run(dir, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir", "--show-toplevel")
	if err != nil {
		return "", nexterr.New("dyna worktree list --repo <主 checkout>", "%s 不在一个 git 仓库里：%v", dirOrCwd(dir), err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 3 {
		return "", fmt.Errorf("读不懂 git rev-parse 的输出：%q", out)
	}
	gitDir, common, top := lines[0], lines[1], lines[2]
	if realPath(gitDir) != realPath(common) { // inside a linked worktree
		return filepath.Dir(common), nil
	}
	if dir != "" && realPath(dir) == realPath(top) {
		abs, _ := filepath.Abs(dir)
		return abs, nil
	}
	return top, nil
}

func dirOrCwd(dir string) string {
	if dir != "" {
		return dir
	}
	wd, _ := os.Getwd()
	return wd
}

func refExists(repo, ref string) bool {
	_, err := gitrun.Run(repo, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// ---------- add ----------

func addCommand(d Deps) *cobra.Command {
	c := leaf("add [名字]", "在主 checkout 旁边建 worktree（<上一级>/<仓库名>-worktrees/<名字>），打印它的路径；分支默认 issue/<名字>，已有就接上，路径上已经是目标 worktree 就直接给回（只复用已有 --path 时可省略名字）",
		registry.CallerSession, "dyna worktree add <名字> --repo <主 checkout> --base <基准分支>", func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			repo, _ := f.GetString("repo")
			base, _ := f.GetString("base")
			branch, _ := f.GetString("branch")
			path, _ := f.GetString("path")
			detach, _ := f.GetBool("detach")
			at, _ := f.GetString("at")
			var name string
			if len(args) > 0 {
				name = args[0]
			}
			return add(d, addOpts{repo: repo, name: name, base: base, branch: branch, path: path, detach: detach, at: at})
		})
	c.Args = cobra.MaximumNArgs(1)
	c.Flags().String("repo", "", repoUsage)
	c.Flags().String("base", "", "基准分支（DEVELOPMENT.md「分支」节写的，带不带 origin/ 前缀均可）；新建分支或游离 worktree 时从 origin/<基准分支> 起，必须给")
	c.Flags().String("branch", "", "分支名；不给就是 issue/<名字>（issue 已经有分支就写它；省略名字复用已有 worktree 时需给它或 --detach）")
	c.Flags().String("path", "", "worktree 的路径；不给就是 <主 checkout 的上一级>/<仓库名>-worktrees/<名字>（省略名字复用已有 worktree 时必须给）")
	c.Flags().Bool("detach", false, "不建分支，游离在 origin/<基准分支> 上（triage 会话用）")
	c.Flags().String("at", "", "跟 --detach 一起用：游离在这个提交上，不读 --base；本地找不到先 fetch origin 再找（上线自查检出合并提交用）")
	return c
}

type addOpts struct {
	repo, name, base, branch, path, at string
	detach                             bool
}

func add(d Deps, o addOpts) error {
	const next = "dyna worktree add <名字> --repo <主 checkout> --base <基准分支>"
	if o.at != "" && !o.detach {
		name := o.name
		if name == "" {
			name = "<名字>"
		}
		return nexterr.New("dyna worktree add "+name+" --repo <主 checkout> --detach --at "+o.at,
			"--at 只跟 --detach 一起用：它检出的是游离在某个提交上的 worktree，建分支用 --base")
	}
	if o.name == "" {
		if o.path == "" {
			return nexterr.New(next, "新建 worktree 要给 <名字>；复用已有 worktree 时省略名字，需同时提供 --path 与 --branch（或 --detach）")
		}
		if o.branch == "" && !o.detach {
			return nexterr.New("dyna worktree add --path "+o.path+" --branch <分支>",
				"省略名字复用已有 worktree 时，必须提供 --branch 或 --detach")
		}
	}
	main, err := mainCheckout(o.repo)
	if err != nil && o.name == "" && o.repo == "" && o.path != "" {
		if _, statErr := os.Stat(o.path); statErr == nil {
			if m, mErr := mainCheckout(o.path); mErr == nil {
				main, err = m, nil
			}
		}
	}
	if err != nil {
		return err
	}
	path := o.path
	if path == "" {
		path = filepath.Join(filepath.Dir(main), filepath.Base(main)+"-worktrees", o.name)
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	branch := o.branch
	if branch == "" && !o.detach {
		branch = "issue/" + o.name
	}

	if _, err := os.Lstat(path); err == nil {
		all, err := listEntries(main)
		if err != nil {
			return err
		}
		e, _, ok := findEntry(all, path)
		switch {
		case ok && o.detach && e.Detached, ok && !o.detach && e.Branch == branch:
			fmt.Fprintln(d.out(), path)
			return nil
		case ok:
			return nexterr.New("dyna worktree list --repo "+main, "%s 已经是一个 worktree，但不是 %s", path, describe(o.detach, branch))
		}
		return nexterr.New("dyna worktree list --repo "+main, "%s 已经存在，不是这个仓库的 worktree，没有动它", path)
	}
	if o.name == "" {
		return nexterr.New("dyna worktree add <名字> --path "+path+" --repo "+main+" --base <基准分支>",
			"%s 还不是已有 worktree；新建 worktree 需要提供 <名字>", path)
	}

	var gargs []string
	switch {
	case o.detach && o.at != "":
		sha, err := resolveCommit(main, o.at)
		if err != nil {
			return err
		}
		gargs = []string{"worktree", "add", "-q", "--detach", path, sha}
	case o.detach:
		ref, err := baseRef(main, o.base, next)
		if err != nil {
			return err
		}
		gargs = []string{"worktree", "add", "-q", "--detach", path, ref}
	case refExists(main, "refs/heads/"+branch):
		gargs = []string{"worktree", "add", "-q", path, branch}
	case refExists(main, "refs/remotes/origin/"+branch):
		gargs = []string{"worktree", "add", "-q", "--track", "-b", branch, path, "origin/" + branch}
	default:
		ref, err := baseRef(main, o.base, next)
		if err != nil {
			return err
		}
		gargs = []string{"worktree", "add", "-q", path, "-b", branch, ref}
	}
	if err := addRetryingLocks(main, path, branch, gargs); err != nil {
		return err
	}
	fmt.Fprintln(d.out(), path)
	return nil
}

// lockWait and lockTries bound how long add waits on a git lock another session holds.
var (
	lockWait  = time.Second
	lockTries = 5
)

func isLockErr(err error) bool {
	m := err.Error()
	return strings.Contains(m, ".lock") || strings.Contains(m, "could not lock")
}

// addRetryingLocks runs the worktree add, waiting out a lock file another session holds: several sessions opened
// in one clone make their worktrees at about the same moment, and git takes `.git/config.lock` and the like. A
// failed try can leave part of the work done (the branch made, its upstream not written), so each retry first
// looks at what is already there and does only the rest.
func addRetryingLocks(main, path, branch string, gargs []string) error {
	tracking := strings.Contains(strings.Join(gargs, " "), "--track")
	upstreamDone := !tracking
	var err error
	for i := 0; i < lockTries; i++ {
		if i > 0 {
			time.Sleep(lockWait)
			all, lerr := listEntries(main)
			_, _, made := findEntry(all, path)
			switch {
			case lerr != nil:
			case made && upstreamDone:
				return nil
			case made:
				gargs = nil
			case branch != "" && refExists(main, "refs/heads/"+branch):
				gargs = []string{"worktree", "add", "-q", path, branch}
			}
		}
		if gargs != nil {
			if _, err = gitrun.Run(main, gargs...); err != nil {
				if !isLockErr(err) {
					return err
				}
				continue
			}
			if strings.Contains(strings.Join(gargs, " "), "--track") {
				upstreamDone = true // git wrote it itself
			}
		}
		if !upstreamDone {
			if _, err = gitrun.Run(main, "branch", "--set-upstream-to=origin/"+branch, branch); err != nil {
				if !isLockErr(err) {
					return err
				}
				gargs = nil
				continue
			}
		}
		return nil
	}
	return err
}

func describe(detach bool, branch string) string {
	if detach {
		return "游离的"
	}
	return "分支 " + branch + " 的"
}

// resolveCommit is the full SHA of rev, fetching origin once when the checkout does not have it yet (a merge
// commit made on GitHub only reaches a local checkout through a fetch).
func resolveCommit(main, rev string) (string, error) {
	find := func() (string, bool) {
		out, err := gitrun.Run(main, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
		return strings.TrimSpace(out), err == nil && strings.TrimSpace(out) != ""
	}
	if sha, ok := find(); ok {
		return sha, nil
	}
	if _, err := gitrun.Run(main, "fetch", "-q", "origin"); err != nil {
		return "", nexterr.New("检查网络和 origin，再重跑 dyna worktree add", "本地没有提交 %s，从 origin 取也失败了：%v", rev, err)
	}
	if sha, ok := find(); ok {
		return sha, nil
	}
	return "", nexterr.New("核对提交号（合并提交看 dyna pr view），再重跑 dyna worktree add", "本地和 origin 都找不到提交 %s，没有建 worktree", rev)
}

var commitSHARe = regexp.MustCompile(`(?i)^[0-9a-f]{7,40}$`)

// baseRef is origin/<base>, which must exist.
func baseRef(main, base, next string) (string, error) {
	base = strings.TrimPrefix(strings.TrimSpace(base), "origin/")
	if base == "" {
		return "", nexterr.New(next, "要新建分支（或游离 worktree），--base 要给：从 origin/<基准分支> 起；基准分支看 DEVELOPMENT.md「分支」节")
	}
	ref := "origin/" + base
	if !refExists(main, "refs/remotes/"+ref) {
		if commitSHARe.MatchString(base) {
			return "", nexterr.New("dyna worktree add <名字> --repo "+main+" --detach --at "+base,
				"%s 不存在，%s 看起来是提交号；若要检出某个提交，请改用 --detach --at %s，没有建 worktree", ref, base, base)
		}
		return "", nexterr.New("git -C "+main+" fetch origin，再重跑 dyna worktree add", "%s 不存在，没有建 worktree", ref)
	}
	return ref, nil
}

// ---------- list ----------

func listCommand(d Deps) *cobra.Command {
	c := leaf("list", "列出这个仓库的 worktree：路径、分支（游离的写 (detached)）、锁（locked），用制表符隔开",
		registry.CallerSession, "dyna worktree list --repo <主 checkout>", func(cmd *cobra.Command, args []string) error {
			repo, _ := cmd.Flags().GetString("repo")
			main, err := mainCheckout(repo)
			if err != nil {
				return err
			}
			all, err := listEntries(main)
			if err != nil {
				return err
			}
			for _, e := range all {
				br := e.Branch
				if br == "" {
					br = "(detached)"
				}
				lock := ""
				if e.Locked {
					lock = "locked"
				}
				fmt.Fprintf(d.out(), "%s\t%s\t%s\n", e.Path, br, lock)
			}
			return nil
		})
	c.Args = cobra.NoArgs
	c.Flags().String("repo", "", repoUsage)
	return c
}

// ---------- remove ----------

func removeCommand(d Deps) *cobra.Command {
	c := leaf("remove <路径>", "删 worktree：先停掉当前目录在里面的进程（调用者自己和它的上级除外）、解锁、再删 worktree、再删它的分支（--keep-branch 保留）；里面有没提交的改动就拒绝（--force 才删）。里面嵌着别的仓库的 worktree（dyna worktree embed 建的）先删它们和它们的分支，任一个有没提交的改动或没推上去的提交就拒绝。home 上多仓库 issue 的分支有既不在 origin 也不在主分支上的提交时拒绝（--keep-branch 留着分支才删）",
		registry.CallerSession, "dyna worktree list --repo <主 checkout>", func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			repo, _ := f.GetString("repo")
			keep, _ := f.GetBool("keep-branch")
			force, _ := f.GetBool("force")
			return remove(d, repo, args[0], keep, force)
		})
	c.Args = cobra.ExactArgs(1)
	c.Flags().String("repo", "", repoUsage+"；不给就从 worktree 自己找到它的主 checkout")
	c.Flags().Bool("keep-branch", false, "不删分支（默认删，不论合并没合并：该不该删由调用方判断）")
	c.Flags().Bool("force", false, "里面有没提交的改动也删")
	return c
}

// Remove is `dyna worktree remove` for another module (closing a session's workspace), printing to out.
func Remove(out io.Writer, repo, path string, keepBranch, force bool) error {
	return remove(Deps{Stdout: out}, repo, path, keepBranch, force)
}

func remove(d Deps, repo, path string, keepBranch, force bool) error {
	const list = "dyna worktree list --repo <主 checkout>"
	if repo == "" {
		if _, err := os.Stat(path); err != nil {
			return nexterr.New(list, "%s 不存在，不知道它属于哪个仓库：给 --repo <主 checkout>", path)
		}
		repo = path
	}
	main, err := mainCheckout(repo)
	if err != nil {
		return err
	}
	all, err := listEntries(main)
	if err != nil {
		return err
	}
	e, idx, ok := findEntry(all, path)
	if !ok {
		return nexterr.New("dyna worktree list --repo "+main, "%s 不是 %s 的 worktree，没有删任何东西", path, main)
	}
	if idx == 0 {
		return nexterr.New("dyna worktree list --repo "+main, "%s 是主 checkout，不是能删的 worktree", path)
	}

	// Everything that can refuse is checked before anything is changed.
	if e.Branch != "" && !keepBranch {
		if isBase(main, e.Branch) {
			return nexterr.New("dyna worktree remove "+path+" --keep-branch", "分支 %s 是基准分支，不跟着 worktree 删；只删 worktree 就加 --keep-branch", e.Branch)
		}
		// A multi-repository issue's branch of home (bound to its project) carries the issue's knowledge until the
		// issue closes and dyna merges it into home's main: commits that are neither on a remote nor on main exist
		// only here.
		if bound, err := gitrun.Run(main, "config", "--get", "branch."+e.Branch+".idea-loop-project"); err == nil && strings.TrimSpace(bound) != "" {
			only, err := gitrun.Run(main, "log", "--oneline", e.Branch, "--not", "--remotes", "HEAD")
			if err != nil {
				return err
			}
			if s := strings.TrimSpace(only); s != "" {
				return nexterr.New("在 "+e.Path+" 里 dyna git push 推上去再重跑；只删 worktree、留着分支就加 --keep-branch",
					"home 的 issue 分支 %s 有既不在 origin 也不在主分支上的提交（issue 关闭时要合进 home 主分支），没有删任何东西：\n%s", e.Branch, indent(s))
			}
		}
	}
	if !force {
		status, err := gitrun.Run(e.Path, "status", "--porcelain")
		if err != nil {
			return err
		}
		if s := strings.TrimSpace(status); s != "" {
			return nexterr.New("先提交或丢掉这些改动再重跑；确定不要了就 dyna worktree remove "+path+" --force",
				"%s 里有没提交的改动，没有删任何东西：\n%s", e.Path, indent(s))
		}
	}
	// Code repositories embedded in it (an issue's workspace in home): each must be clean and pushed.
	common, err := gitrun.Run(main, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	ns, err := nestedIn(e.Path, strings.TrimSpace(common))
	if err != nil {
		return err
	}
	if err := refuseNested(path, ns, keepBranch, force); err != nil {
		return err
	}

	// What the session left running in the worktree (servers, test runs, agents) goes before the worktree does.
	if err := stopProcsInside(d.out(), e.Path); err != nil {
		return err
	}
	if err := removeNested(d.out(), ns, keepBranch, force); err != nil {
		return err
	}
	if e.Locked {
		if _, err := gitrun.Run(main, "worktree", "unlock", e.Path); err != nil {
			return err
		}
	}
	rargs := []string{"worktree", "remove"}
	if force {
		rargs = append(rargs, "--force")
	}
	if _, err := gitrun.Run(main, append(rargs, e.Path)...); err != nil {
		if strings.Contains(err.Error(), "does not point back") {
			return nexterr.New(fmt.Sprintf("确认 git -C %s status --porcelain 没有输出后，删掉目录 %s，再 git -C %s worktree prune；之后要删分支就 git -C %s branch -D %s",
				e.Path, e.Path, main, main, e.Branch),
				"git 认为 %s 和主 checkout 互相对不上（同一个目录用了两个路径），没有删任何东西：%v", e.Path, err)
		}
		return err
	}
	// Worktrees that lived inside it (a live check's build under .tmp/) are gone with it; drop their registrations.
	_, _ = gitrun.Run(main, "worktree", "prune")
	fmt.Fprintf(d.out(), "已删除 worktree %s\n", e.Path)
	switch {
	case e.Branch == "":
	case keepBranch:
		fmt.Fprintf(d.out(), "保留分支 %s\n", e.Branch)
	default:
		if _, err := gitrun.Run(main, "branch", "-q", "-D", e.Branch); err != nil {
			return nexterr.Plain("worktree 已经删了，分支 %s 没删掉：%v", e.Branch, err)
		}
		fmt.Fprintf(d.out(), "已删除分支 %s\n", e.Branch)
	}
	return nil
}

// isBase says whether branch is one the repository's work is based on, which no worktree removal may delete.
func isBase(main, branch string) bool {
	if branch == "main" || branch == "master" {
		return true
	}
	out, err := gitrun.Run(main, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	return err == nil && strings.TrimPrefix(strings.TrimSpace(out), "origin/") == branch
}

func indent(s string) string {
	lines := strings.Split(s, "\n")
	const max = 10
	if len(lines) > max {
		lines = append(lines[:max], fmt.Sprintf("…还有 %d 行", len(lines)-max))
	}
	return "  " + strings.Join(lines, "\n  ")
}
