package issues

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/repos"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// Deps is what the commands reach outside the process through, so tests can stand in for gh, git and the
// environment.
type Deps struct {
	Env    home.Env
	Stdin  io.Reader
	Stdout io.Writer
	// GH and Git make a runner that runs in dir; nil means the real gh / git.
	GH  func(dir string) GH
	Git func(dir string) GH
	// Keyring stores/reads secrets in the OS keychain; nil means OSKeyring.
	Keyring Keyring
	// LinearGraphQL runs Linear GraphQL requests; nil means the real Linear HTTP endpoint.
	LinearGraphQL LinearGraphQL
	// LinearFiles downloads Linear uploads; nil means HTTP with the resolved Linear key.
	LinearFiles LinearFiles
}

func (d Deps) keyring() Keyring {
	if d.Keyring != nil {
		return d.Keyring
	}
	return OSKeyring{}
}

func (d Deps) in() io.Reader {
	if d.Stdin != nil {
		return d.Stdin
	}
	return os.Stdin
}

func (d Deps) env() home.Env {
	if d.Env == nil {
		return home.OSEnv
	}
	return d.Env
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

func (d Deps) runGH(dir string) GH {
	if d.GH != nil {
		return d.GH(dir)
	}
	return ExecRunner("gh", dir)
}

func (d Deps) runGit(dir string) GH {
	if d.Git != nil {
		return d.Git(dir)
	}
	return ExecRunner("git", dir)
}

// session is what one command works with once its <docs> is known to be a project directory in home.
type session struct {
	docs      string
	project   home.Found
	linear    bool
	gh        GH
	git       GH
	out       io.Writer
	env       home.Env
	keyring   Keyring
	linearGQL LinearGraphQL
	linearFS  LinearFiles
}

func (s *session) linearClient() (*LinearClient, error) {
	if s.linearGQL != nil {
		return NewLinearClient(s.linearGQL), nil
	}
	key, err := ResolveLinearAPIKey(s.env, s.keyring)
	if err != nil {
		return nil, err
	}
	return NewLinearClient(NewLinearHTTPClient(key, "")), nil
}

// linearFiles is how `read` downloads Linear uploads: the injected one, or HTTP with the resolved key.
func (s *session) linearFiles() (LinearFiles, error) {
	if s.linearFS != nil {
		return s.linearFS, nil
	}
	key, err := ResolveLinearAPIKey(s.env, s.keyring)
	if err != nil {
		return nil, err
	}
	return NewLinearFilesHTTP(key, nil), nil
}

func (s *session) linearRows(v string, read func(*LinearClient, string, spec.IssueRef) ([]LinearIssueRow, error)) error {
	r, err := linearRef(v, "issue")
	if err != nil {
		return err
	}
	lc, err := s.linearClient()
	if err != nil {
		return err
	}
	rows, err := read(lc, s.docs, r)
	if err != nil {
		return err
	}
	s.json(rows)
	return nil
}

// tempDir is where downloaded files go: $TMPDIR (as the session's environment has it), else the system's.
func (s *session) tempDir() string {
	if t := s.env("TMPDIR"); t != "" {
		return t
	}
	return os.TempDir()
}

// closeHook is what runs after an issue of a multi-repository project (ISSUE_TRACKER.md has the 「仓库」 table)
// closes: home's issue branch of it is merged into home's main branch. nil for any other project.
func (s *session) closeHook() func(n int) ([]string, error) {
	if !repos.IsTable(ReadTracker(s.docs)) {
		return nil
	}
	return func(n int) ([]string, error) { return home.MergeIssueBranch(s.project.Project, n, s.env) }
}

func (s *session) println(lines ...string) {
	for _, l := range lines {
		fmt.Fprintln(s.out, l)
	}
}

func (s *session) json(v any) { s.println(Dump(v)) }

const commandList = "labels|type|show|check|set|new|body|priority|kind|list|backlog|note|clean|candidates|reconcile|queues|migrate|read|repro|block|sub|related|guard|branch-diff"

// open resolves <docs> the way every command does: it must exist and be a project directory of home; a project
// whose issues are on Linear refuses the commands that write GitHub. --github / --linear override the platform
// detected from ISSUE_TRACKER.md (passing both is refused).
func (d Deps) open(c *cobra.Command, cmd string, docs string, repoFlag string) (*session, error) {
	if c != nil {
		ghFlag, _ := c.Flags().GetBool("github")
		linFlag, _ := c.Flags().GetBool("linear")
		if ghFlag && linFlag {
			return nil, fmt.Errorf("不能同时指定 --github 和 --linear")
		}
	}
	if docs == "" {
		return nil, fmt.Errorf("usage: dyna issues <%s> <docs> …（没给 docs）", commandList)
	}
	if _, err := os.Stat(docs); err != nil {
		return nil, fmt.Errorf("usage: dyna issues <%s> <docs> …（%s 不存在）", commandList, docs)
	}
	project := home.LocateByDocs(docs, d.env())
	if !project.OK {
		return nil, project.Err()
	}
	linear := PlatformOf(ReadTracker(docs)) == "linear"
	if c != nil {
		if ghFlag, _ := c.Flags().GetBool("github"); ghFlag {
			linear = false
		} else if linFlag, _ := c.Flags().GetBool("linear"); linFlag {
			linear = true
		}
	}
	// `new --repo=…` names a GitHub repository itself (retro opens plugin issues that way), so a Linear project may use it
	if linear && GithubOnly[cmd] && !(cmd == "new" && repoFlag != "") {
		return nil, fmt.Errorf("%s", LinearRefusal(cmd))
	}
	return &session{
		docs:      docs,
		project:   project,
		linear:    linear,
		gh:        InRepo(d.runGH(docs), project.Repo),
		git:       d.runGit(project.CloneDir),
		out:       d.out(),
		env:       d.env(),
		keyring:   d.keyring(),
		linearGQL: d.LinearGraphQL,
		linearFS:  d.LinearFiles,
	}, nil
}

var digitsOnly = regexp.MustCompile(`^\d+$`)
var linearKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*-\d+$`)

func num(v, what string) (int, error) {
	if !digitsOnly.MatchString(v) {
		return 0, fmt.Errorf("%s「%s」不是数字", what, v)
	}
	n, _ := strconv.Atoi(v)
	return n, nil
}

// ref is an issue reference: a GitHub number, or a Linear key such as FA-577.
func ref(v, what string) (spec.IssueRef, error) {
	if digitsOnly.MatchString(v) {
		n, _ := strconv.Atoi(v)
		return spec.IssueRef{Num: n}, nil
	}
	if linearKey.MatchString(v) {
		return spec.IssueRef{Key: v}, nil
	}
	return spec.IssueRef{}, fmt.Errorf("%s「%s」不是 GitHub 的号（12）也不是 Linear 的号（FA-577）", what, v)
}

// linearRef is an issue reference on a Linear project: a key such as FA-577, refused before any request otherwise.
func linearRef(v, what string) (spec.IssueRef, error) {
	if !linearKey.MatchString(v) {
		return spec.IssueRef{}, fmt.Errorf("%s「%s」不是 Linear 的号（形如 FA-577）", what, v)
	}
	return spec.IssueRef{Key: v}, nil
}

const noteUsage = "usage: dyna issues note <docs> <issue 号> (<正文文件> | --comment=<文字>) [--supersede]"
const noteCommentNext = "dyna issues note <docs> <issue 号> --comment=<文字>"

func noteText(file string, hasFile bool, comment string, hasComment bool) (string, error) {
	switch {
	case hasFile && hasComment:
		return "", fmt.Errorf("<正文文件> 和 --comment 不能同时传，请二选一：%s", noteUsage)
	case hasComment:
		if strings.TrimSpace(comment) == "" {
			return "", fmt.Errorf("评论是空的（--comment 不能为空）：%s", noteUsage)
		}
		return comment, nil
	case !hasFile:
		return "", fmt.Errorf("%s", noteUsage)
	}
	if file == "" {
		return "", nexterr.New(noteCommentNext, "没有正文文件「」；直接传短评论请用 --comment（%s）", noteUsage)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", nexterr.New(noteCommentNext, "没有正文文件「%s」；直接传短评论请用 --comment（%s）", file, noteUsage)
	}
	return string(b), nil
}

func bodyFile(file string) (string, error) {
	if file == "" {
		return "", fmt.Errorf("没有正文文件「」")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("没有正文文件「%s」", file)
	}
	return string(b), nil
}

func arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// leaf makes a command of the module and marks who may call it.
func leaf(use, short, caller, next string, run func(cmd *cobra.Command, args []string) error) *cobra.Command {
	c := &cobra.Command{Use: use, Short: short, Args: cobra.ArbitraryArgs, SilenceUsage: true, SilenceErrors: true, RunE: run}
	registry.Mark(c, caller, next)
	return c
}

// Command is the `issues` module.
func Command(d Deps) *cobra.Command {
	root := registry.Group("issues", "issue 的状态、标签、挡路关系和读写（状态只从这里改）")
	root.PersistentFlags().Bool("github", false, "临时覆盖平台为 GitHub（忽略 ISSUE_TRACKER.md 标题）")
	root.PersistentFlags().Bool("linear", false, "临时覆盖平台为 Linear（忽略 ISSUE_TRACKER.md 标题）")
	const sess = registry.CallerSession

	labels := leaf("labels <docs>", "建出缺的 status / priority / kind（bug、feature、improvement、rollout）/ type label，列出多余的（--prune 删掉）；Linear 上只读不写，JSON：还不知道团队时列出 key 能看到的团队，知道团队（ISSUE_TRACKER.md 或 --team）时列出它的状态、label 组、triageEnabled、autoCloseParentIssues，和 ISSUE_TRACKER.md 写了、团队里没有的名字", sess,
		"dyna issues show <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "labels", arg(args, 0), "")
			if err != nil {
				return err
			}
			prune, _ := cmd.Flags().GetBool("prune")
			team, _ := cmd.Flags().GetString("team")
			if s.linear {
				if prune {
					return fmt.Errorf("Linear 上 labels 只读：label 由团队管，不建也不删（--prune 不收）")
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				v, err := LinearLabels(lc, s.docs, team)
				if err != nil {
					return err
				}
				s.json(v)
				return nil
			}
			if team != "" {
				return fmt.Errorf("--team 只在 Linear 上用（读那个团队的状态与 label）")
			}
			types, err := ReadTypes(s.docs)
			if err != nil {
				return err
			}
			res, err := EnsureLabels(s.gh, types, prune)
			if err != nil {
				return err
			}
			for _, l := range res.Made {
				s.println("created " + l)
			}
			if prune {
				for _, l := range res.Deleted {
					s.println("deleted " + l)
				}
				return nil
			}
			if len(res.Surplus) > 0 {
				s.println("不在状态、优先级、类型、分类和保留清单里的 label（--prune 删掉它们，issue 上的也一起去掉）：")
				for _, x := range res.Surplus {
					s.println(fmt.Sprintf("  %s（%d 个 open issue 在用）", x.Name, x.OpenIssues))
				}
			}
			return nil
		})
	labels.Flags().Bool("prune", false, "删掉状态、优先级、类型、分类和保留清单之外的 label")
	labels.Flags().String("team", "", "Linear：读这个团队（key，如 ENG）；ISSUE_TRACKER.md 还没写团队时用")

	typ := leaf("type <docs> <n> <parent[/child]>...", "把 #n 的 type:* label 设成项目分类里的给定值（Linear 上是「分类 label」写的模块 label，不碰阶段与类型 label）", sess,
		"dyna issues labels <docs>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "type", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 3 {
				return fmt.Errorf("usage: dyna issues type <docs> <issue 号> <父类[/子类]>...")
			}
			if s.linear {
				r, err := ref(args[1], "issue")
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				got, err := LinearType(lc, s.docs, r, args[2:])
				if err != nil {
					return err
				}
				s.println(fmt.Sprintf("%s: %s", r.Key, strings.Join(got, " ")))
				return nil
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			types, err := ReadTypes(s.docs)
			if err != nil {
				return err
			}
			got, err := SetTypes(s.gh, types, n, args[2:])
			if err != nil {
				return err
			}
			s.println(fmt.Sprintf("#%d: %s", n, strings.Join(got, " ")))
			return nil
		})

	show := leaf("show <docs> <n>", "JSON：#n 的状态、标题、分类、PR（仓库、draft / ready / merged）、覆盖它的 spec、分支、基准分支 baseBranch（单仓库项目：集成分支模式子 issue 为父集成分支，其余为主分支）", sess,
		"dyna issues check <docs> <状态> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "show", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return fmt.Errorf("usage: dyna issues show <docs> <issue 号>")
			}
			if s.linear {
				r, err := ref(args[1], "issue")
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				v, err := LinearShow(lc, s.gh, s.docs, r, s.git, s.project.Repo)
				if err != nil {
					return err
				}
				s.json(v)
				return nil
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			v, err := showWithPlatform(s.gh, s.docs, spec.IssueRef{Num: n}, s.git, s.project.Repo, false)
			if err != nil {
				return err
			}
			s.json(v)
			return nil
		})

	check := leaf("check <docs> <state> <n>", "只核对翻状态的前提，不写任何东西（Linear 上自动读平台当前阶段与父子关系；--from / --parent 过渡保留一个版本，以平台为准）", sess,
		"dyna issues show <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "check", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 3 {
				return fmt.Errorf("usage: dyna issues check <docs> <状态> <issue 号> [--from=<现在的状态>] [--parent] [--comment=<文字>] [--skip-design]")
			}
			opts, err := flipOpts(cmd, s)
			if err != nil {
				return err
			}
			if s.linear {
				r, err := ref(args[2], "issue")
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				lines, err := LinearCheck(lc, s.gh, s.docs, args[1], r, opts)
				s.println(lines...)
				return err
			}
			var r spec.IssueRef
			if opts.From == nil {
				n, err := num(args[2], "issue")
				if err != nil {
					return err
				}
				r = spec.IssueRef{Num: n}
			} else if r, err = ref(args[2], "issue"); err != nil {
				return err
			}
			line, err := CheckState(s.gh, s.docs, args[1], r, opts)
			if err != nil {
				return err
			}
			s.println(line)
			return nil
		})
	check.Flags().String("from", "", "issue 现在的状态（GitHub 上给了就不读 issue；Linear 上过渡保留，以平台读到的为准）")
	check.Flags().String("comment", "", "翻状态时的评论")
	check.Flags().Bool("skip-design", false, "没装 design 插件时跳过「设计已冻结」的核对")
	check.Flags().Bool("parent", false, "这个 issue 有子 issue，按父 issue 核（只走 triage → in-progress）；GitHub 上读 issue 时以 issue 为准；Linear 上过渡保留，以平台读到的为准")

	set := leaf("set <docs> <state> <n>...", "翻 issue 的状态：先逐个核对，再写；GitHub 上 done / canceled 先关 issue 再去 label，Linear 上一次 issueUpdate 写齐状态与 label；多仓库项目关闭后再合 home 的 issue 分支；--repair 不核 Next（须带 --comment）直接写成目标阶段，用于修复 mismatch 或偏离表外的 issue；碰 UI 的 spec 定稿后翻 in-design，设计冻结后翻 todo；父 issue（有子 issue）只走 triage → in-progress，子 issue 全关后由 reconcile 翻 done", sess,
		"dyna issues check <docs> <状态> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "set", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 3 {
				return fmt.Errorf("usage: dyna issues set <docs> <状态> <issue 号>... [--comment=<文字>] [--supersede] [--skip-design] [--repair] [--duplicate-of=<原号>]")
			}
			opts, err := flipOpts(cmd, s)
			if err != nil {
				return err
			}
			dupOf, _ := cmd.Flags().GetString("duplicate-of")
			if dupOf != "" && args[1] != "canceled" {
				return fmt.Errorf("--duplicate-of 只和 canceled 一起用（标成重复就是取消）")
			}
			if opts.Supersede && strings.TrimSpace(opts.Comment) == "" && dupOf == "" {
				return fmt.Errorf("--supersede 必须配合 --comment 使用（没有发新评论，不能替代旧评论；若只要清理旧评论请用 dyna issues clean）")
			}
			if s.linear {
				refs := make([]spec.IssueRef, 0, len(args)-2)
				for _, x := range args[2:] {
					r, err := ref(x, "issue")
					if err != nil {
						return err
					}
					refs = append(refs, r)
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				if dupOf != "" {
					orig, err := linearRef(dupOf, "--duplicate-of")
					if err != nil {
						return err
					}
					lines, err := LinearCancelDuplicate(lc, s.gh, s.docs, refs, orig, opts)
					s.println(lines...)
					return err
				}
				lines, err := LinearSet(lc, s.gh, s.docs, args[1], refs, opts)
				s.println(lines...)
				return err
			}
			var numbers []int
			for _, x := range args[2:] {
				n, err := num(x, "issue")
				if err != nil {
					return err
				}
				numbers = append(numbers, n)
			}
			if dupOf != "" {
				orig, err := num(dupOf, "--duplicate-of")
				if err != nil {
					return err
				}
				for _, n := range numbers {
					if n == orig {
						return fmt.Errorf("#%d 不能标成跟自己重复", n)
					}
				}
				opts.Comment = DuplicateComment(fmt.Sprintf("#%d", orig), opts.Comment)
			}
			opts.OnClose = s.closeHook()
			lines, err := SetState(s.gh, s.docs, args[1], numbers, opts)
			s.println(lines...)
			return err
		})
	set.Flags().String("comment", "", "翻状态时的评论（带 --repair 时必须写明修复原因）")
	set.Flags().Bool("supersede", false, "配合 --comment 使用：新评论发出成功后，自动删除该 issue 上此前由 idea-loop 发出的旧评论（绝不删除人手写评论）")
	set.Flags().Bool("skip-design", false, "没装 design 插件时跳过「设计已冻结」的核对")
	set.Flags().String("duplicate-of", "", "只和 canceled 一起用：标成跟这个 issue 重复，评论自动带「跟 <原号> 重复」；Linear 上另挂 duplicate 关系（关系没挂上时重跑同一条命令，已是 canceled 的只补关系）")
	set.Flags().Bool("repair", false, "修复 mismatch 或偏离阶段表的 issue：不核 Next，必须带 --comment 写明原因，直接按对照表写成目标阶段")

	newCmd := leaf("new <docs> <title> <body-file>", "开 issue：先核正文的五节和同标题的 open issue；打印新号。带 --sub 开父 issue：正文核父 issue 的四节，挂上这些子 issue，优先级取它们里最高的。带 --kind=rollout --project=<号>… 开放量父 issue（要带 --sub：它是一个父 issue，正文也核四节，先建好各步再开）：放进这些 GitHub Project（它们属于仓库的所有者），并把这些 Project 里开着的同仓库 issue（它自己和它的子 issue 除外）标成被它挡着，在做的（in-progress / in-review）单列出来；之后 reconcile 每轮补标新进 Project 的，它关了就不再挡", sess,
		"dyna issues body <docs> <body-file>", func(cmd *cobra.Command, args []string) error {
			repo, _ := cmd.Flags().GetString("repo")
			s, err := d.open(cmd, "new", arg(args, 0), repo)
			if err != nil {
				return err
			}
			if len(args) < 3 {
				return fmt.Errorf("usage: dyna issues new <docs> <标题> <正文文件> [--state=backlog|todo] [--priority=P0|P1|P2|P3] [--kind=bug|feature|improvement] [--type=<分类>]... [--repo=<owner/repo>]  |  --kind=rollout --project=<号>... --sub=<号>... [--state=backlog|triage]")
			}
			body, err := bodyFile(args[2])
			if err != nil {
				return err
			}
			types, err := ReadTypes(s.docs)
			if err != nil {
				return err
			}
			flags := cmd.Flags()
			state, _ := flags.GetString("state")
			priority, _ := flags.GetString("priority")
			kind, _ := flags.GetString("kind")
			typeValues, _ := flags.GetStringArray("type")
			subArgs, _ := flags.GetStringSlice("sub")
			projects, _ := flags.GetIntSlice("project")
			if s.linear && repo == "" {
				if kind == RolloutKind || len(projects) > 0 {
					return fmt.Errorf("--kind=%s / --project 在 Linear 项目上不用：放量父 issue 只在 GitHub 项目上用，Linear 上要挡用 dyna issues block", RolloutKind)
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				if len(subArgs) > 0 {
					if priority != "" || kind != "" || len(typeValues) > 0 {
						return fmt.Errorf("父 issue 不带 --repo / --priority / --kind / --type：优先级取子 issue 里最高的，分类和类型留在子 issue 上")
					}
					var subs []spec.IssueRef
					for _, a := range subArgs {
						r, err := linearRef(a, "子 issue")
						if err != nil {
							return err
						}
						subs = append(subs, r)
					}
					key, err := LinearNewParent(lc, s.docs, args[1], body, state, subs)
					if key != "" {
						s.println(key)
					}
					return err
				}
				key, err := LinearNewIssue(lc, s.docs, NewIssueOpts{Title: args[1], Body: body, State: state, Priority: priority, Kind: kind, Types: typeValues})
				if err != nil {
					return err
				}
				s.println(key)
				return nil
			}
			var subs []int
			for _, a := range subArgs {
				n, err := num(a, "子 issue")
				if err != nil {
					return err
				}
				subs = append(subs, n)
			}
			if kind == RolloutKind || len(projects) > 0 {
				if kind != RolloutKind {
					return fmt.Errorf("--project 只和 --kind=%s 一起用（放量父 issue 放进哪几个 GitHub Project）", RolloutKind)
				}
				if len(projects) == 0 {
					return fmt.Errorf("放量父 issue 要带 --project=<号>…（它影响哪几个 GitHub Project），没开")
				}
				if repo != "" || priority != "" || len(typeValues) > 0 {
					return fmt.Errorf("放量父 issue 不带 --repo / --priority / --type：它开在本仓库，优先级取子 issue 里最高的")
				}
				owner, _, err := splitRepo(s.project.Repo)
				if err != nil {
					return err
				}
				n, lines, err := NewRollout(s.gh, owner, args[1], body, state, subs, projects)
				if n != 0 {
					s.println(strconv.Itoa(n))
					s.println(lines...)
				}
				return err
			}
			if len(subs) > 0 {
				if repo != "" || priority != "" || kind != "" || len(typeValues) > 0 {
					return fmt.Errorf("父 issue 不带 --repo / --priority / --kind / --type：优先级取子 issue 里最高的，分类和类型留在子 issue 上")
				}
				n, err := NewParent(s.gh, args[1], body, state, subs)
				if err != nil {
					return err
				}
				s.println(strconv.Itoa(n))
				return nil
			}
			n, err := NewIssue(s.gh, types, NewIssueOpts{Title: args[1], Body: body, State: state, Priority: priority, Kind: kind, Types: typeValues, Repo: repo})
			if err != nil {
				return err
			}
			s.println(strconv.Itoa(n))
			return nil
		})
	newCmd.Flags().String("state", "", "普通 issue：backlog（默认）或 todo；父 issue 和放量父 issue：triage（默认）或 backlog")
	newCmd.Flags().String("priority", "", "P0 / P1 / P2 / P3（开成 todo 必须带）")
	newCmd.Flags().String("kind", "", "bug / feature / improvement / rollout（放量父 issue，必须带 --project 和 --sub）")
	newCmd.Flags().IntSlice("project", nil, "放量父 issue 放进、并据此标挡的 GitHub Project 的号（属于仓库的所有者），可重复或逗号分隔；只和 --kind=rollout 一起用")
	newCmd.Flags().StringArray("type", nil, "分类，如 seo/blog，可重复")
	newCmd.Flags().String("repo", "", "开在别的仓库：owner/repo")
	newCmd.Flags().StringSlice("sub", nil, "开父 issue：挂在它下面的 issue 号（GitHub 的 12、Linear 的 FA-577），可重复或逗号分隔（父 issue 的 --state 是 backlog 或 triage，默认 triage）")

	body := leaf("body <docs> <body-file> [--parent]", "只核对正文的五节（--parent：父 issue 的四节）", sess,
		"dyna issues new <docs> <title> <body-file>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "body", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return fmt.Errorf("usage: dyna issues body <docs> <body-file>")
			}
			text, err := bodyFile(args[1])
			if err != nil {
				return err
			}
			check := BodyErrors
			if p, _ := cmd.Flags().GetBool("parent"); p {
				check = ParentBodyErrors
			}
			if errs := check(text); len(errs) > 0 {
				return fmt.Errorf("正文不合格：%s", strings.Join(errs, "；"))
			}
			s.println("正文齐了")
			return nil
		})

	body.Flags().Bool("parent", false, "按父 issue 的四节核")

	priority := leaf("priority <docs> <P0|P1|P2|P3|none> <n>...", "换 issue 的 priority:* label（none：只去掉）；Linear 上写 issue 的优先级（P0–P3 → 1–4，none → 0）", sess,
		"dyna issues show <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "priority", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 3 {
				return fmt.Errorf("usage: dyna issues priority <docs> <P0|P1|P2|P3|none> <issue 号>...")
			}
			if s.linear {
				var refs []spec.IssueRef
				for _, x := range args[2:] {
					r, err := ref(x, "issue")
					if err != nil {
						return err
					}
					refs = append(refs, r)
				}
				if _, err := LinearPriorityValue(args[1]); err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				lines, err := LinearPriority(lc, args[1], refs)
				s.println(lines...)
				return err
			}
			var lines []string
			for _, x := range args[2:] {
				n, err := num(x, "issue")
				if err != nil {
					return err
				}
				got, err := SetPriority(s.gh, n, args[1])
				if err != nil {
					return err
				}
				l := "没有优先级"
				if len(got) > 0 {
					l = strings.Join(got, " ")
				}
				lines = append(lines, fmt.Sprintf("#%d: %s", n, l))
			}
			s.println(lines...)
			return nil
		})

	kind := leaf("kind <docs> <n> <"+strings.Join(Kinds, "|")+">", "换 issue 的 kind:* label（先加新的、再去掉别的 kind:*；已经是这个就不动）；rollout 只给已经有子 issue 的放量父 issue；Linear 上换「分类 label」写的类型 label 组里的 Bug / Feature / Improvement，rollout 拒", sess,
		"dyna issues labels <docs>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "kind", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) != 3 {
				return fmt.Errorf("usage: dyna issues kind <docs> <issue 号> <%s>", strings.Join(Kinds, "|"))
			}
			if s.linear {
				r, err := ref(args[1], "issue")
				if err != nil {
					return err
				}
				if args[2] == RolloutKind {
					return fmt.Errorf("%s 在 Linear 项目上不用：放量父 issue 只在 GitHub 项目上用，Linear 上要挡用 blocked by", KindPrefix+RolloutKind)
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				got, err := LinearKind(lc, s.docs, r, args[2])
				if err != nil {
					return err
				}
				s.println(fmt.Sprintf("%s: %s", r.Key, got))
				return nil
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			got, err := SetKind(s.gh, n, args[2])
			if err != nil {
				var ge *GHError
				if errors.As(err, &ge) && strings.Contains(ge.Stderr, "not found") {
					return nexterr.New("dyna issues labels "+s.docs, "这个项目还没有 %s 这个 label，#%d 没有改：%v", KindPrefix+args[2], n, err)
				}
				return err
			}
			s.println(fmt.Sprintf("#%d: %s", n, strings.Join(got, " ")))
			return nil
		})

	list := leaf("list <docs> --state <triage|in-design|todo|in-progress|in-review> [--unblocked] [--top-level] [--parent <n>]", "JSON：这个状态下开着的 issue（号、标题、指派人、父 issue、挡着它的、开着的子 issue），号从小到大；可只留没被挡的、不是子 issue 的、某个 issue 的子 issue；不按指派人过滤（派活用 candidates）", sess,
		"dyna issues show <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "list", arg(args, 0), "")
			if err != nil {
				return err
			}
			state, _ := cmd.Flags().GetString("state")
			if state == "" {
				return fmt.Errorf("usage: dyna issues list <docs> --state <%s>", strings.Join(ListStates, "|"))
			}
			unblocked, _ := cmd.Flags().GetBool("unblocked")
			top, _ := cmd.Flags().GetBool("top-level")
			parentRaw, _ := cmd.Flags().GetString("parent")
			if s.linear {
				parentKey := ""
				if parentRaw != "" {
					pr, err := ref(parentRaw, "父 issue")
					if err != nil {
						return err
					}
					if !pr.IsKey() {
						return fmt.Errorf("Linear 父 issue 号应为 KEY-123 形式（给的是「%s」）", parentRaw)
					}
					parentKey = pr.Key
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				rows, err := LinearList(lc, s.docs, state, LinearListFilter{Unblocked: unblocked, TopLevel: top, ParentKey: parentKey})
				if err != nil {
					return err
				}
				s.json(rows)
				return nil
			}
			parent := 0
			if parentRaw != "" {
				parent, err = num(parentRaw, "父 issue")
				if err != nil {
					return err
				}
			}
			rows, err := ListState(s.gh, state, ListFilter{Unblocked: unblocked, TopLevel: top, Parent: parent})
			if err != nil {
				return err
			}
			s.json(rows)
			return nil
		})
	list.Flags().String("state", "", strings.Join(ListStates, " / "))
	list.Flags().Bool("unblocked", false, "只留没被开着的 issue 挡着的")
	list.Flags().Bool("top-level", false, "只留不是子 issue 的")
	list.Flags().String("parent", "", "只留这个 issue 的子 issue（GitHub 号或 Linear key）")

	backlog := leaf("backlog <docs> [limit]", "JSON：没有 status:* 的 open issue（Linear 上：阶段是 backlog 的开着的 issue），最老的在前；等人补而没人答的不列", sess,
		"dyna issues show <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "backlog", arg(args, 0), "")
			if err != nil {
				return err
			}
			limit := 100
			if a := arg(args, 1); a != "" {
				if limit, err = num(a, "limit"); err != nil {
					return err
				}
			}
			if s.linear {
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				rows, err := LinearBacklog(lc, s.docs, limit)
				if err != nil {
					return err
				}
				s.json(rows)
				return nil
			}
			rows, err := Backlog(s.gh, s.docs, limit)
			if err != nil {
				return err
			}
			s.json(rows)
			return nil
		})

	note := leaf("note <docs> <n> [body-file]", "在 #n 上发干净评论（正文零标记，comment ID 记进 <docs>/raw/issues/<号>.json）：长评论传 <正文文件>，短评论传 --comment=<文字>（二选一）；带 --supersede 时发出成功后自动删除此前由 idea-loop 发出的旧评论", sess,
		"dyna issues show <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "note", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return fmt.Errorf("%s", noteUsage)
			}
			comment, _ := cmd.Flags().GetString("comment")
			text, err := noteText(arg(args, 2), len(args) >= 3, comment, cmd.Flags().Changed("comment"))
			if err != nil {
				return err
			}
			supersede, _ := cmd.Flags().GetBool("supersede")
			if s.linear {
				r, err := ref(args[1], "issue")
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				newID, rawURL, err := LinearNoteWithID(lc, r, text)
				if err != nil {
					return err
				}
				if err := RecordComment(s.docs, r.Key, newID, ""); err != nil {
					return fmt.Errorf("%s 评论已发出，但写入评论索引失败：%w", r.Key, err)
				}
				url := rawURL
				if url != "" {
					url = " " + url
				}
				s.println(fmt.Sprintf("%s: 已评论%s", r.Key, url))
				if supersede {
					deleted, err := SupersedeLinearComments(lc, s.docs, r.Key, newID)
					if err != nil {
						return err
					}
					if deleted > 0 {
						s.println(fmt.Sprintf("%s: 已删除 %d 条旧 idea-loop 评论", r.Key, deleted))
					}
				}
				return nil
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			rawURL, err := NoteIssue(s.gh, n, text)
			if err != nil {
				return err
			}
			newID := githubCommentRESTID(rawURL)
			if err := RecordComment(s.docs, strconv.Itoa(n), newID, ""); err != nil {
				return fmt.Errorf("#%d 评论已发出，但写入评论索引失败：%w", n, err)
			}
			url := rawURL
			if url != "" {
				url = " " + url
			}
			s.println(fmt.Sprintf("#%d: 已评论%s", n, url))
			if supersede {
				deleted, err := SupersedeGitHubComments(s.gh, s.docs, n, newID)
				if err != nil {
					return err
				}
				if deleted > 0 {
					s.println(fmt.Sprintf("#%d: 已删除 %d 条旧 idea-loop 评论", n, deleted))
				}
			}
			return nil
		})
	note.Flags().String("comment", "", "短评论文字（与 <正文文件> 二选一）")
	note.Flags().Bool("supersede", false, "新评论发出成功后，自动删除该 issue 上此前由 idea-loop 发出的旧评论（绝不删除人手写评论）")

	candidates := leaf("candidates <docs> [limit]", "JSON：没被挡路的 todo（或 triage、in-design）issue，按「我的优先、再按优先级（P0→P1→P2→P3→无）、再按等得久」排好；三态都返回本人名下在前、未指派紧随其后，assignee 逐条为 me 或 null；triage 未指派保留 P0 / P1 / P2，仅 P2 中 kind:bug 优先，P3 与无优先级不派；todo 与 in-design 不过滤；有类型时带小写 kind；父 issue（有子 issue）只在它 triage 时当 triage 候选取、别的状态不取，子 issue 只在父 issue 是 in-progress 时取；单仓库项目带基准分支 baseBranch（集成分支模式子 issue 为父集成分支，其余为主分支）", sess,
		"dyna issues show <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "candidates", arg(args, 0), "")
			if err != nil {
				return err
			}
			limit := 100
			if a := arg(args, 1); a != "" {
				if limit, err = num(a, "limit"); err != nil {
					return err
				}
			}
			state, _ := cmd.Flags().GetString("state")
			if s.linear {
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				rows, err := LinearCandidates(lc, s.gh, s.docs, s.project.Repo, limit, state)
				if err != nil {
					return err
				}
				s.json(rows)
				return nil
			}
			rows, err := Candidates(s.gh, s.docs, s.project.Repo, limit, state)
			if err != nil {
				return err
			}
			s.json(rows)
			return nil
		})
	candidates.Flags().String("state", "todo", "todo、triage 或 in-design")

	reconcile := leaf("reconcile <docs>", "PR 全合并 → done（多仓库项目跟 set 一样合 home 的 issue 分支）；PR 全 ready → in-review；in-progress 的父 issue 子 issue 全关且无未合入主分支的集成分支 → done（有未合入集成分支则报问题）；每个开着的、有子 issue 的放量父 issue（kind:rollout）把它所在 Project 里新进的、还没被它挡的开着的同仓库 issue 补标成被它挡着，写出补了哪些（在做的单列）；旧 label、两个 status label、在 in-design / todo / in-review 的父 issue、非同组开着 issue 被集成分支子 issue 阻塞均报问题", sess,
		"dyna issues show <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "reconcile", arg(args, 0), "")
			if err != nil {
				return err
			}
			if s.linear {
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				done, problems, err := LinearReconcile(lc, s.docs, s.gh, s.project.Repo)
				s.println(done...)
				if err != nil {
					return err
				}
				for _, p := range problems {
					s.println("问题：" + p)
				}
				return nil
			}
			done, problems, err := Reconcile(s.gh, s.docs, s.closeHook())
			s.println(done...)
			if err != nil {
				return err
			}
			for _, p := range problems {
				s.println("问题：" + p)
			}
			return nil
		})

	queues := leaf("queues <docs>", "JSON：调度按状态数会话的四个状态（时段、每轮新开数、各状态的上限归 `dyna home dispatch`）", sess, "",
		func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "queues", arg(args, 0), "")
			if err != nil {
				return err
			}
			s.json(struct {
				States []string `json:"states"`
			}{append([]string{}, Working...)})
			return nil
		})

	migrate := leaf("migrate <docs>", "列出旧的中文状态 label 怎么换（--apply 才写）", sess,
		"dyna issues labels <docs>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "migrate", arg(args, 0), "")
			if err != nil {
				return err
			}
			apply, _ := cmd.Flags().GetBool("apply")
			lines, err := Migrate(s.gh, s.docs, apply)
			s.println(lines...)
			return err
		})
	migrate.Flags().Bool("apply", false, "真的改")

	login := leaf("login --linear [api-key]", "把 Linear personal API key 存进系统钥匙串（不传参数时从标准输入读取，不回显、不落盘进仓库）", sess, "",
		func(cmd *cobra.Command, args []string) error {
			ghFlag, _ := cmd.Flags().GetBool("github")
			linFlag, _ := cmd.Flags().GetBool("linear")
			if ghFlag && linFlag {
				return fmt.Errorf("不能同时指定 --github 和 --linear")
			}
			if !linFlag {
				return fmt.Errorf("请指定 --linear（dyna issues login --linear；GitHub 登录请用 gh auth login）")
			}
			var key string
			if len(args) > 0 {
				key = strings.TrimSpace(args[0])
			} else {
				var err error
				key, err = readSecretFromStdin(d.in(), cmd.ErrOrStderr())
				if err != nil {
					return fmt.Errorf("读取 Linear API key 失败：%v", err)
				}
			}
			if key == "" {
				return fmt.Errorf("Linear API key 不能为空：请到 Linear 的 Settings › Security & access › Personal API keys 创建后重试")
			}
			if err := d.keyring().Set(LinearKeychainService, LinearKeychainAccount, key); err != nil {
				return err
			}
			fmt.Fprintln(d.out(), "已将 Linear API key 存入系统钥匙串")
			return nil
		})

	root.AddCommand(labels, typ, show, check, set, newCmd, body, priority, kind, list, backlog, note, candidates, reconcile, queues, migrate, login)
	root.AddCommand(readCommand(d), reproCommand(d), cleanCommand(d), blockCommand(d), subCommand(d), relatedCommand(d), guardCommand(d), branchDiffCommand(d))
	return root
}

func flipOpts(cmd *cobra.Command, s *session) (FlipOpts, error) {
	o := FlipOpts{Repo: s.project.Repo}
	o.Comment, _ = cmd.Flags().GetString("comment")
	o.Supersede, _ = cmd.Flags().GetBool("supersede")
	o.SkipDesign, _ = cmd.Flags().GetBool("skip-design")
	o.Parent, _ = cmd.Flags().GetBool("parent")
	o.ParentSet = cmd.Flags().Changed("parent")
	o.Repair, _ = cmd.Flags().GetBool("repair")
	if cmd.Flags().Changed("from") {
		from, _ := cmd.Flags().GetString("from")
		o.From = &from
	}
	return o, nil
}
