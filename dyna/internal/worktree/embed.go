package worktree

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/gitrun"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/repos"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// A multi-repository project's issue works in a worktree of home (its workspace). Its code repositories are
// worktrees nested in it, at <workspace>/<仓库名>, on the workspace's branch; home's info/exclude (shared by every
// worktree of home, never committed) names them so home's git status does not see them.

func embedCommand(d Deps) *cobra.Command {
	c := leaf("embed <spec 文件>", "多仓库项目进实现时：给 spec「涉及仓库」的每个仓库在 spec 所在的 home worktree 里建 <工作区>/<仓库名> 的 worktree，分支同工作区的分支，从「仓库」表的主分支起；已建的不重复建；仓库名写进 home 的 info/exclude。打印每个仓库 worktree 的路径",
		registry.CallerSession, "dyna worktree embed <工作区>/projects/<名字>/docs/spec/<slug>/<slug>.md", func(cmd *cobra.Command, args []string) error {
			return embed(d, args[0])
		})
	c.Args = cobra.ExactArgs(1)
	return c
}

func embed(d Deps, specFile string) error {
	const next = "dyna worktree embed <工作区>/projects/<名字>/docs/spec/<slug>/<slug>.md"
	abs, err := filepath.Abs(specFile)
	if err != nil {
		return err
	}
	md, err := os.ReadFile(abs)
	if err != nil {
		return nexterr.New(next, "读不到 spec %s：%v", specFile, err)
	}
	docs := filepath.Dir(filepath.Dir(filepath.Dir(abs)))
	table, err := repos.Read(docs)
	if err != nil {
		return err
	}
	if len(table) == 0 {
		return nexterr.Plain("%s 旁边的 ISSUE_TRACKER.md 没有「仓库」表：这是单仓库项目，代码就在会话的 worktree 里，不嵌仓库", docs)
	}
	names, ok := spec.InvolvedRepos(string(md))
	if !ok || len(names) == 0 {
		return nexterr.New("dyna spec check "+docs, "%s 没有「%s」一节或没列仓库：先补上，再嵌仓库", specFile, spec.InvolvedSection)
	}

	// the workspace: the worktree of home the spec is in, on its issue branch
	out, err := gitrun.Run(filepath.Dir(abs), "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir")
	if err != nil {
		return nexterr.Plain("%s 不在 git 仓库里：%v", specFile, err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 3 {
		return fmt.Errorf("读不懂 git rev-parse 的输出：%q", out)
	}
	ws, gitDir, common := lines[0], lines[1], lines[2]
	if realPath(gitDir) == realPath(common) {
		return nexterr.Plain("%s 在 home 本身里，不在 issue 的工作区（home 的 worktree）里：仓库只嵌进工作区", specFile)
	}
	branchOut, err := gitrun.Run(ws, "symbolic-ref", "--short", "HEAD")
	branch := strings.TrimSpace(branchOut)
	if err != nil || branch == "" {
		return nexterr.Plain("工作区 %s 不在分支上：嵌入的仓库要跟它同一条 issue 分支", ws)
	}

	// Everything that can refuse is checked before anything is made.
	var picked []repos.Repo
	for _, n := range names {
		r, ok := repos.Find(table, n)
		if !ok {
			return nexterr.New("dyna spec check "+docs, "「%s」里的仓库 %s 不在 ISSUE_TRACKER.md 的「仓库」表里，什么都没建", spec.InvolvedSection, n)
		}
		if err := r.Locate(); err != nil {
			return err
		}
		picked = append(picked, r)
	}
	if err := exclude(common, picked); err != nil {
		return err
	}
	for _, r := range picked {
		if err := add(d, addOpts{repo: r.Path, name: r.Name, base: r.Branch, branch: branch, path: filepath.Join(ws, r.Name)}); err != nil {
			return nexterr.Plain("仓库 %s 没嵌进去：%v", r.Name, err)
		}
	}
	return nil
}

// exclude adds `/<仓库名>/` for each repository to <home's git dir>/info/exclude, once.
func exclude(common string, rs []repos.Repo) error {
	file := filepath.Join(common, "info", "exclude")
	b, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	text := string(b)
	have := map[string]bool{}
	for _, l := range strings.Split(text, "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var add []string
	for _, r := range rs {
		if line := "/" + r.Name + "/"; !have[line] {
			add = append(add, line)
			have[line] = true
		}
	}
	if len(add) == 0 {
		return nil
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	text += "# 嵌进 issue 工作区的仓库（dyna worktree embed）\n" + strings.Join(add, "\n") + "\n"
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(text), 0o644)
}

// nested is a code repository's worktree that lives directly inside another worktree (an issue's workspace).
type nested struct {
	main  string // that repository's main checkout
	entry entry
}

// nestedIn are the worktrees of other repositories directly inside dir: a child directory whose .git is a file
// (a linked worktree) of a repository other than repoCommon.
func nestedIn(dir, repoCommon string) ([]nested, error) {
	kids, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	var out []nested
	for _, k := range kids {
		if !k.IsDir() {
			continue
		}
		child := filepath.Join(dir, k.Name())
		if st, err := os.Lstat(filepath.Join(child, ".git")); err != nil || st.IsDir() {
			continue
		}
		dirs, err := gitrun.Run(child, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")
		ls := strings.Split(strings.TrimSpace(dirs), "\n")
		// a submodule's .git is a file too, but it is not a linked worktree (its git dir is its common dir)
		if err != nil || len(ls) < 2 || realPath(ls[0]) == realPath(ls[1]) || realPath(ls[1]) == realPath(repoCommon) {
			continue
		}
		main, err := mainCheckout(child)
		if err != nil {
			return nil, err
		}
		all, err := listEntries(main)
		if err != nil {
			return nil, err
		}
		e, _, ok := findEntry(all, child)
		if !ok {
			continue
		}
		out = append(out, nested{main: main, entry: e})
	}
	return out, nil
}

// refuseNested is why the nested worktrees cannot go: one has uncommitted work, or commits no remote has.
func refuseNested(path string, ns []nested, keepBranch, force bool) error {
	for _, n := range ns {
		name := filepath.Base(n.entry.Path)
		if n.entry.Branch != "" && !keepBranch && isBase(n.main, n.entry.Branch) {
			return nexterr.New("dyna worktree remove "+path+" --keep-branch", "嵌入的仓库 %s 在基准分支 %s 上，不跟着删；只删 worktree 就加 --keep-branch", name, n.entry.Branch)
		}
		if force {
			continue
		}
		status, err := gitrun.Run(n.entry.Path, "status", "--porcelain")
		if err != nil {
			return err
		}
		if s := strings.TrimSpace(status); s != "" {
			return nexterr.New("先提交或丢掉这些改动再重跑；确定不要了就 dyna worktree remove "+path+" --force",
				"嵌入的仓库 %s（%s）里有没提交的改动，没有删任何东西：\n%s", name, n.entry.Path, indent(s))
		}
		ahead, err := gitrun.Run(n.entry.Path, "log", "--oneline", "HEAD", "--not", "--remotes")
		if err != nil {
			return err
		}
		if s := strings.TrimSpace(ahead); s != "" {
			return nexterr.New("在 "+n.entry.Path+" 里 dyna git push 推上去再重跑；确定不要了就 dyna worktree remove "+path+" --force",
				"嵌入的仓库 %s（%s）有没推上去的提交，没有删任何东西：\n%s", name, n.entry.Path, indent(s))
		}
	}
	return nil
}

// removeNested removes each nested worktree and, unless keepBranch, its branch in its own repository.
func removeNested(out io.Writer, ns []nested, keepBranch, force bool) error {
	for _, n := range ns {
		e := n.entry
		if e.Locked {
			if _, err := gitrun.Run(n.main, "worktree", "unlock", e.Path); err != nil {
				return err
			}
		}
		rargs := []string{"worktree", "remove"}
		if force {
			rargs = append(rargs, "--force")
		}
		if _, err := gitrun.Run(n.main, append(rargs, e.Path)...); err != nil {
			return nexterr.Plain("嵌入的仓库 worktree %s 没删掉，外面的工作区也没动：%v", e.Path, err)
		}
		fmt.Fprintf(out, "已删除嵌入的 worktree %s\n", e.Path)
		if e.Branch == "" || keepBranch {
			continue
		}
		if _, err := gitrun.Run(n.main, "branch", "-q", "-D", e.Branch); err != nil {
			return nexterr.Plain("嵌入的 worktree %s 已经删了，%s 里的分支 %s 没删掉：%v", e.Path, n.main, e.Branch, err)
		}
		fmt.Fprintf(out, "已删除 %s 的分支 %s\n", filepath.Base(e.Path), e.Branch)
	}
	return nil
}
