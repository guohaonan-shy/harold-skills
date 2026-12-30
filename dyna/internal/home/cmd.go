package home

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/hookio"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/pluginroot"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// EnvPluginRoot is the plugin's directory, set by the plugin's launcher; `config` reads the plugin's own name and
// marketplace from it.
const EnvPluginRoot = "IDEA_LOOP_PLUGIN_ROOT"

// Deps is what the commands reach outside the process through, so tests can stand in for it.
type Deps struct {
	Env       Env
	LookupEnv LookupEnvFunc
	Stdin     io.Reader
	Stdout    io.Writer
	// Cwd is the directory the session runs in; empty means the process's.
	Cwd string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

func (d Deps) env() Env {
	if d.Env == nil {
		return OSEnv
	}
	return d.Env
}

func (d Deps) lookupEnv() LookupEnvFunc {
	return ResolveLookupEnv(d.LookupEnv, d.Env)
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

func (d Deps) cwd() string {
	if d.Cwd != "" {
		return d.Cwd
	}
	wd, _ := os.Getwd()
	return wd
}

func (d Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d Deps) println(lines ...string) {
	for _, l := range lines {
		fmt.Fprintln(d.out(), l)
	}
}

func leaf(use, short, caller, next string, run func(cmd *cobra.Command, args []string) error) *cobra.Command {
	c := &cobra.Command{Use: use, Short: short, Args: cobra.ArbitraryArgs, SilenceUsage: true, SilenceErrors: true, RunE: run}
	registry.Mark(c, caller, next)
	return c
}

func arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func dump(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return buf.String()
}

// project is the project the command works on: the one named by --project, or the one of the session's directory.
func (d Deps) project(cmd *cobra.Command) (Found, error) {
	name, _ := cmd.Flags().GetString("project")
	found := Locate(d.cwd(), d.env(), name)
	if !found.OK {
		return found, found.Err()
	}
	return found, nil
}

// Command is the `home` module.
func Command(d Deps) *cobra.Command {
	root := registry.Group("home", "home（你的知识库与项目目录）：项目在哪、设备上登记了哪些项目、调度表、知识库怎么提交、各层索引、ADR 编号、setup 的四处用户级配置、记忆与术语表检查")
	const sess = registry.CallerSession

	where := leaf("where", "打印当前项目在 home 里的目录（JSON）；在 home 本身里要带 --project；在 home 的 worktree（多仓库项目的 issue 工作区）里，目录是那个 worktree 里的一份", sess,
		"", func(cmd *cobra.Command, args []string) error {
			found, err := d.project(cmd)
			if err != nil {
				return err
			}
			d.println(strings.TrimRight(dump(struct {
				Project    string `json:"project"`
				ProjectDir string `json:"projectDir"`
				Docs       string `json:"docs"`
				Repo       string `json:"repo"`
				Clone      string `json:"clone"`
				CloneDir   string `json:"cloneDir"`
				InHome     bool   `json:"inHome"`
			}{found.Project, found.ProjectDir, found.Docs, found.Repo, found.Clone, found.CloneDir, true}), "\n"))
			return nil
		})
	where.Flags().String("project", "", "项目名（在 home 目录里，或不在项目的仓库里时要带）")

	projects := leaf("projects", "打印这台设备登记的全部项目（JSON 数组，顺序同项目清单）：名字、项目目录、知识库目录、owner/repo、本地 clone、搬进 home 没有（没搬进的带原因码和原因）", sess,
		"", func(cmd *cobra.Command, args []string) error {
			d.println(strings.TrimRight(dump(Projects(d.env())), "\n"))
			return nil
		})

	dispatch := leaf("dispatch", "打印这台设备的调度表（JSON）：此刻所在时段、该派什么（一个或几个状态）、每轮最多新开几个、各状态同时开着最多几个、不调度的项目、整张时段表和调度按状态数会话的四个状态；从 dyna env 读调度设置（dispatch.periods、dispatch.cap.*、dispatch.skip），没有设就用默认", sess,
		"", func(cmd *cobra.Command, args []string) error {
			var at *string
			if cmd.Flags().Changed("at") {
				v, _ := cmd.Flags().GetString("at")
				at = &v
			}
			res, err := ReadDispatchFromEnvLookup(d.env(), d.lookupEnv(), at, d.now())
			if err != nil {
				return err
			}
			d.println(strings.TrimRight(dump(res), "\n"))
			return nil
		})
	dispatch.Flags().String("at", "", "按这一刻（HH:MM）算，不给就用本机的钟")

	commit := leaf("commit <message> <file>...", "只提交列出的文件到它们所在的 home checkout 的当前分支再推送（home 本身是主分支，home 的 worktree 是它的 issue 分支）；docs 里有重名 slug 或死链、或待提交文件有未解决的冲突标记就拒绝", sess,
		"", func(cmd *cobra.Command, args []string) error {
			res, err := Commit(arg(args, 0), nonEmpty(args, 1), d.cwd(), d.env())
			if err != nil {
				return err
			}
			d.println(strings.Join(res.Lines, "\n"))
			return nil
		})

	mergeIssue := leaf("merge-issue <号>", "多仓库项目的 issue 关闭后，把 home 上它的 issue 分支合进 home 主分支并推送（不经 dyna issues set / reconcile 关闭的，如 Linear 集成、MCP 关的，用它）：能快进就快进，否则合并提交；spec、adr、raw、domain、reference、records 六层自动生成的 index.md 冲突就重新生成，别的冲突停下、主分支不动、报出文件；合并前与续合前检查未解决的冲突标记，有就拒绝；人在 home 里 git merge 那条分支、解完冲突 git add 后重跑它，它提交并推送；已合过、没有分支、单仓库项目什么都不做。<号> 是 GitHub 的号或 Linear 的号（ENG-123）", sess,
		"", func(cmd *cobra.Command, args []string) error {
			key := strings.TrimPrefix(arg(args, 0), "#")
			if !issueKeyRe.MatchString(key) {
				return nexterr.Plain("要给 issue 的号：GitHub 的数字或 Linear 的号（ENG-123），得到 %q", arg(args, 0))
			}
			found, err := d.project(cmd)
			if err != nil {
				return err
			}
			if !IsMultiRepo(found.ProjectDir) {
				d.println(fmt.Sprintf("%s 是单仓库项目（ISSUE_TRACKER.md 没有「仓库」表）：知识直接提交在 home 主分支上，没有 issue 分支要合", found.Project))
				return nil
			}
			lines, err := MergeIssue(found.Project, key, d.env())
			if err == nil && len(lines) == 0 {
				lines = []string{fmt.Sprintf("home 上没有项目 %s 的 #%s 的 issue 分支要合（没开过，或已合进主分支后删了）", found.Project, key)}
			}
			d.println(lines...)
			return err
		})
	mergeIssue.Flags().String("project", "", "项目名（在 home 目录里，或不在项目的仓库里时要带）")

	mapCmd := leaf("map", "开场注入当前项目的项目目录和项目地图（出任何岔子都什么也不打印）", registry.CallerHook, "", func(cmd *cobra.Command, args []string) error {
		defer func() { _ = recover() }()
		hook, _ := cmd.Flags().GetBool("hook")
		var ev hookio.Event
		cwd := d.cwd()
		if hook {
			in := d.Stdin
			if in == nil {
				in = cmd.InOrStdin()
			}
			ev = hookio.Read(in)
			if d.Cwd == "" && ev.Cwd != "" {
				cwd = ev.Cwd
			}
		}
		text := ProjectMap(cwd, d.env()) + RulesLagLine(d.env())
		if hook {
			_ = ev.WriteSessionStart(d.out(), text)
			return nil
		}
		fmt.Fprint(d.out(), text)
		return nil
	})
	mapCmd.Flags().Bool("hook", false, "由 SessionStart hook 调：命令行版本不对或没装时只在 stderr 留一行、退出 0，不拦会话")

	index := leaf("index", "按各份 frontmatter 重新生成 spec、adr、raw、domain、reference、records 六层的 index.md；一份文档也没有、也还没有 index.md 的层跳过；已有 index.md 有未解决的冲突标记就拒绝", sess, "", func(cmd *cobra.Command, args []string) error {
		found, err := d.project(cmd)
		if err != nil {
			return err
		}
		layer, _ := cmd.Flags().GetString("layer")
		var layers []string
		if layer != "" {
			layers = []string{layer}
		}
		lines, err := WriteIndexes(found.Docs, layers)
		d.println(lines...)
		return err
	})
	index.Flags().String("project", "", "项目名（不带就取当前目录所在的项目）")
	index.Flags().String("layer", "", "只生成一层：spec | adr | raw | domain | reference | records")

	adr := registry.Group("adr", "ADR 文件名")
	adrNew := leaf("new <name>", "打印下一份 ADR 的文件名：比现有最大编号大 1 的四位编号加名字，编号不复用", sess,
		"", func(cmd *cobra.Command, args []string) error {
			found, err := d.project(cmd)
			if err != nil {
				return err
			}
			name, err := NextADRName(found.Docs, arg(args, 0))
			if err != nil {
				return err
			}
			d.println(name)
			return nil
		})
	adrNew.Flags().String("project", "", "项目名（不带就取当前目录所在的项目）")
	adr.AddCommand(adrNew)

	config := registry.Group("config", "setup 的四处用户级配置：启用插件、记忆目录、CLAUDE.md 软链到 home 的 AGENTS.md、home 的 AGENTS.md 里的固定文案三节；另有第五项 knowledge、skills、memories（只在 --only 点名时做）：knowledge 把一个项目的引导文件和 docs/ 搬进 home；skills 把 ~/.claude/skills/ 逐个定去留、留的搬进 home 的 skills/ 并换成软链；memories 把各项目的记忆合并进 home 的 memory/")
	pluginRoot := func() (string, error) {
		root := pluginroot.Resolve(d.env())
		if root == "" {
			return "", nexterr.Plain("不知道插件装在哪：%s 没设（经插件的 bin/dyna 调用会自己设）", EnvPluginRoot)
		}
		return root, nil
	}
	only := func(cmd *cobra.Command) ([]string, error) {
		v, _ := cmd.Flags().GetString("only")
		return ParseOnly(v, cmd.Flags().Changed("only"))
	}
	// the knowledge item works on one project and is only done when named; the four others are the machine's
	split := func(ids []string) (base []string, knowledge bool) {
		for _, id := range ids {
			if id == KnowledgeItem {
				knowledge = true
			} else if id != MemoriesItem {
				base = append(base, id)
			}
		}
		return
	}
	// the memories item works on the machine's memory directories and is likewise only done when named
	wantsMemories := func(ids []string) bool {
		for _, id := range ids {
			if id == MemoriesItem {
				return true
			}
		}
		return false
	}
	project := func(cmd *cobra.Command) string {
		v, _ := cmd.Flags().GetString("project")
		return v
	}
	plan := leaf("plan", "列出用户级改动各自的改前、改后、是否已做；--only knowledge 再出这个项目的盘点表、写死 docs/ 的文件、开着且改了 docs/ 的 PR；--only skills 出 ~/.claude/skills/ 每个 skill 的表（软链指向、近 30 天调用次数、去留留空）；什么都不写", sess, "", func(cmd *cobra.Command, args []string) error {
		ids, err := only(cmd)
		if err != nil {
			return err
		}
		ids, withSkills := splitSkills(ids)
		base, knowledge := split(ids)
		memories := wantsMemories(ids)
		if memories && (withSkills || knowledge) {
			return errMemoriesAlone
		}
		var items []ConfigItem
		if len(base) > 0 {
			root, err := pluginRoot()
			if err != nil {
				return err
			}
			if items, err = PlanConfig(d.env(), root, base); err != nil {
				return err
			}
		}
		if withSkills {
			return d.planSkills(cmd, items, knowledge)
		}
		asJSON, _ := cmd.Flags().GetBool("json")
		var m MemoriesPlan
		if memories {
			var err error
			if m, err = PlanMemories(d.env()); err != nil {
				return err
			}
		}
		if !knowledge {
			if memories {
				if asJSON {
					fmt.Fprint(d.out(), MemoriesPlanJSON(items, m))
					return nil
				}
				fmt.Fprint(d.out(), ConfigTable(append(items, m.Item)))
				fmt.Fprint(d.out(), MemoriesTable(m))
				return nil
			}
			if asJSON {
				fmt.Fprint(d.out(), ConfigJSON(items))
				return nil
			}
			fmt.Fprint(d.out(), ConfigTable(items))
			return nil
		}
		k, err := PlanKnowledge(d.env(), d.cwd(), project(cmd))
		if err != nil {
			return err
		}
		if asJSON {
			fmt.Fprint(d.out(), KnowledgePlanJSON(items, k))
			return nil
		}
		fmt.Fprint(d.out(), ConfigTable(append(items, k.Item)))
		fmt.Fprint(d.out(), KnowledgeTables(k))
		return nil
	})
	plan.Flags().String("only", "", "只看这几项：1,2,3,4 或 plugin,memory,claude-md,rules；另有按名字点的 gemini-md、codex-md、knowledge（带 --project）、skills、memories（默认不含；knowledge/skills/memories 三者不能同时点）")
	plan.Flags().String("project", "", "knowledge 项用：项目名（不带就取当前目录所在的项目）")
	plan.Flags().Bool("json", false, "输出 JSON；带 knowledge 时是 {items, project, inventory, hardcoded, prs}，存成文件填完「去哪」就是 apply --plan 要的")
	apply := leaf("apply", "先备份，再做还没做的改动；都已做就什么都不写；--only knowledge --plan <文件> 把这个项目的引导文件和 docs/ 复制进 home 并提交；--only skills --plan <文件> 备份后按每行去留搬或删，全定了就换成软链并提交", sess, "", func(cmd *cobra.Command, args []string) error {
		ids, err := only(cmd)
		if err != nil {
			return err
		}
		ids, withSkills := splitSkills(ids)
		base, knowledge := split(ids)
		if withSkills && knowledge {
			return errSkillsAlone
		}
		if wantsMemories(ids) && (withSkills || knowledge) {
			return errMemoriesAlone
		}
		if len(base) > 0 {
			root, err := pluginRoot()
			if err != nil {
				return err
			}
			done, err := ApplyConfig(d.env(), root, base, d.now())
			if err != nil {
				return err
			}
			if len(done.Changed) > 0 {
				d.println(fmt.Sprintf("已改：%s；备份在 %s", strings.Join(done.Changed, "、"), done.Backup))
			} else {
				d.println("没有要改的项，什么都没写")
			}
			if len(done.Manual) > 0 {
				d.println(fmt.Sprintf("没动：%s（别处的软链，要人处理）", strings.Join(done.Manual, "、")))
			}
		}
		if withSkills {
			planFile, _ := cmd.Flags().GetString("plan")
			done, err := ApplySkills(d.env(), d.cwd(), planFile, d.now())
			d.println(done.Lines...)
			return err
		}
		if knowledge {
			planFile, _ := cmd.Flags().GetString("plan")
			done, err := ApplyKnowledge(d.env(), d.cwd(), project(cmd), planFile, pluginroot.Resolve(d.env()), d.now())
			d.println(done.Lines...)
			if err != nil {
				return err
			}
		}
		if wantsMemories(ids) {
			done, err := ApplyMemories(d.env(), d.cwd(), d.now())
			d.println(done.Lines...)
			return err
		}
		return nil
	})
	apply.Flags().String("only", "", "只做这几项：1,2,3,4 或 plugin,memory,claude-md,rules；另有按名字点的 gemini-md、codex-md、knowledge（带 --project 和 --plan）、skills（带 --plan）、memories（不要 plan 文件）（默认不含；knowledge/skills/memories 三者不能同时点）")
	apply.Flags().String("project", "", "knowledge 项用：项目名（不带就取当前目录所在的项目）")
	apply.Flags().String("plan", "", "knowledge 项用 plan --only knowledge --json 的输出，「去哪」填完；skills 项用 plan --only skills --json 的输出，每行 decision 填「留」或「删」")
	config.AddCommand(plan, apply)

	memory := registry.Group("memory", "设备记忆的检查")
	memCheck := leaf("check [dir]", "量记忆根索引与项目记忆索引：根索引不超 140 行和 25,000 字节，根与各项目索引链接都在、条目都进了索引（有问题退出 2）；项目索引超 80 行或 12 KB（或未在根索引登记）输出告警；传 --proposal 开启防静默遗忘门禁", sess,
		"", func(cmd *cobra.Command, args []string) error {
			dir := filepath.Join(Dir(d.env()), "memory")
			if a := arg(args, 0); a != "" {
				dir, _ = filepath.Abs(a)
			}
			if !isDir(dir) {
				return nexterr.Plain("memory-check: %s 不是一个目录", dir)
			}
			rep, err := CheckMemory(dir)
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("proposal") {
				proposal, _ := cmd.Flags().GetString("proposal")
				guardProblems, err := CheckMemoryProposal(dir, proposal)
				if err != nil {
					return err
				}
				rep.Problems = append(rep.Problems, guardProblems...)
			}
			if rep.OK() {
				if len(rep.Warnings) == 0 {
					d.println(fmt.Sprintf("memory-check: green ✓ (%s) —— 根索引 %d 行 / %d 字节，在 %d 行、25,000 字节以内", dir, rep.Lines, rep.Bytes, MemoryMaxLines))
					return nil
				}
				out := []string{fmt.Sprintf("memory-check: green ✓ (%s) —— 根索引 %d 行 / %d 字节，在 %d 行、25,000 字节以内（%d 条告警）", dir, rep.Lines, rep.Bytes, MemoryMaxLines, len(rep.Warnings))}
				for _, w := range rep.Warnings {
					out = append(out, "  - "+w)
				}
				d.println(strings.Join(out, "\n"))
				return nil
			}
			out := []string{fmt.Sprintf("memory-check: 有问题 (%s) ——", dir)}
			for _, p := range rep.Problems {
				out = append(out, "  - "+p)
			}
			for _, w := range rep.Warnings {
				out = append(out, "  - "+w)
			}
			d.println(strings.Join(out, "\n"))
			return &nexterr.Exit{Code: 2}
		})
	memCheck.Flags().String("proposal", "", "提议表路径（proposal.md）：对照所在 home 仓库 HEAD 检查未声明的记忆文件删除/移走与索引条目移除")
	memFeedback := leaf("feedback [home]", "递归列出未处置的 feedback 记忆（兼容顶层与 metadata.type: feedback，跳过 graduated/、MEMORY.md 及已标「机械化：」/「不可机械化：」的条目）", sess,
		"", func(cmd *cobra.Command, args []string) error {
			homeDir := Dir(d.env())
			if a := arg(args, 0); a != "" {
				homeDir, _ = filepath.Abs(a)
			}
			if !isDir(homeDir) {
				return nexterr.Plain("memory-feedback: %s 不是一个目录", homeDir)
			}
			rep, err := ListFeedbackMemories(homeDir)
			if err != nil {
				return err
			}
			if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
				fmt.Fprint(d.out(), dump(rep))
				return nil
			}
			if rep.Count == 0 {
				d.println("未处置的 feedback 记忆：0 条")
				return nil
			}
			out := []string{fmt.Sprintf("未处置的 feedback 记忆：%d 条", rep.Count)}
			for _, it := range rep.Items {
				out = append(out, fmt.Sprintf("  - [%s] %s — %s", it.Project, it.RelPath, it.Summary))
			}
			d.println(strings.Join(out, "\n"))
			return nil
		})
	memFeedback.Flags().Bool("json", false, "输出 JSON")
	memory.AddCommand(memCheck, memFeedback)

	glossary := registry.Group("glossary", "GLOSSARY.md 的格式检查")
	glossaryCheck := leaf("check [file]", "查 GLOSSARY.md 的格式；有问题退出 2。--hook：读 PostToolUse 事件，写到 GLOSSARY.md 才查，有问题退出 2 并在 stderr 回话", registry.CallerHook,
		"", func(cmd *cobra.Command, args []string) error {
			if hook, _ := cmd.Flags().GetBool("hook"); hook {
				return d.glossaryHook()
			}
			file := arg(args, 0)
			if file == "" {
				return nexterr.Plain("usage: dyna home glossary check <GLOSSARY.md> [--json]")
			}
			b, err := os.ReadFile(file)
			if err != nil {
				return nexterr.Plain("glossary-check: cannot read %s: %s", file, strings.TrimPrefix(err.Error(), "open "+file+": "))
			}
			res := CheckGlossary(string(b))
			if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
				fmt.Fprint(d.out(), dump(res))
			} else {
				d.println(RenderGlossaryReport(res, file))
			}
			if !res.Valid {
				return &nexterr.Exit{Code: 2}
			}
			return nil
		})
	glossaryCheck.Flags().Bool("json", false, "输出 JSON")
	glossaryCheck.Flags().Bool("hook", false, "从 stdin 读 PostToolUse 事件；有问题退出码 2、理由写到 stderr")
	glossary.AddCommand(glossaryCheck)

	rulesMap := registry.Group("rules-map", "项目规则与强制手段对照表（RULES_MAP.md）的防漂移校验")
	rulesMapCheck := leaf("check", "校验项目目录 RULES_MAP.md 的死引用与 guard_globs 漏登；未建 RULES_MAP.md 的项目退出 0 并提示未启用；有死引用或漏登退出 2", sess,
		"", func(cmd *cobra.Command, args []string) error {
			projectDir, _ := cmd.Flags().GetString("project-dir")
			repoDir, _ := cmd.Flags().GetString("repo")
			projectName, _ := cmd.Flags().GetString("project")
			asJSON, _ := cmd.Flags().GetBool("json")

			if projectDir == "" || repoDir == "" {
				found, err := d.project(cmd)
				if err != nil {
					return err
				}
				if projectDir == "" {
					projectDir = found.ProjectDir
				}
				if repoDir == "" {
					if projectName == "" {
						if top, ok := gitOut(d.cwd(), "rev-parse", "--show-toplevel"); ok && top != "" && realish(top) != realish(Dir(d.env())) {
							repoDir = top
						}
					}
					if repoDir == "" {
						repoDir = found.CloneDir
					}
				}
			}
			if projectDir != "" {
				projectDir, _ = filepath.Abs(projectDir)
			}
			if repoDir != "" {
				repoDir, _ = filepath.Abs(repoDir)
			}

			rep, err := CheckRulesMap(RulesMapOptions{
				ProjectDir: projectDir,
				RepoDir:    repoDir,
				HasCommand: func(words []string) bool { return hasCobraCommand(cmd.Root(), words) },
			})
			if err != nil {
				return err
			}
			if asJSON {
				fmt.Fprint(d.out(), dump(rep))
			} else if !rep.Enabled {
				d.println(fmt.Sprintf("rules-map-check: 未启用（%s 不存在）", rep.RulesMap))
			} else if rep.OK {
				d.println(fmt.Sprintf("rules-map-check: green ✓ (%s) —— 共核验 %d 条规则", rep.RulesMap, rep.Rows))
			} else {
				out := []string{fmt.Sprintf("rules-map-check: 有问题 (%s) ——", rep.RulesMap)}
				for _, p := range rep.Problems {
					out = append(out, "  - "+p)
				}
				d.println(strings.Join(out, "\n"))
			}
			if !rep.OK {
				return &nexterr.Exit{Code: 2}
			}
			return nil
		})
	rulesMapCheck.Flags().String("project", "", "项目名（不带就取当前工作区所在的项目）")
	rulesMapCheck.Flags().String("project-dir", "", "显式指定项目目录路径（含 RULES_MAP.md 的目录）")
	rulesMapCheck.Flags().String("repo", "", "显式指定代码仓库路径")
	rulesMapCheck.Flags().Bool("json", false, "输出 JSON")
	rulesMap.AddCommand(rulesMapCheck)

	root.AddCommand(where, projects, dispatch, commit, mergeIssue, mapCmd, index, adr, config, memory, glossary, rulesMap)
	return root
}

func nonEmpty(args []string, from int) []string {
	if from >= len(args) {
		return nil
	}
	return args[from:]
}

// glossaryHook is the PostToolUse hook: every Write or Edit that lands on a file named GLOSSARY.md is linted, and
// violations are fed back to the model so it fixes them in the same turn. Silent for every other
// file: this must never slow down normal work.
func (d Deps) glossaryHook() error {
	ev, ok := hookio.Parse(d.Stdin)
	if !ok {
		return nil
	}
	path := ev.FilePath
	if filepath.Base(path) != "GLOSSARY.md" {
		return ev.PostToolAllow(d.out())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ev.PostToolAllow(d.out())
	}
	res := CheckGlossary(string(b))
	if res.Valid {
		return ev.PostToolAllow(d.out())
	}
	return ev.PostToolFeedback(d.out(), GlossaryHookReply(res, path))
}
