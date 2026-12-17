// Package part is `dyna design part`: starts a dedicated child chat session in the current workspace for polishing a
// single UI component or motion (writing brief.json), and finishes it by writing result.json and handing the result
// back to the parent session. When the active runtime has no session console, start degrades cleanly to inline mode.
package part

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/console"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/env"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/session"
)

// Brief is the handoff contract written by `part start` and read by the child session and `part finish`.
type Brief struct {
	Design        string `json:"design,omitempty"`
	Part          string `json:"part"`
	Slug          string `json:"slug"`
	Kind          string `json:"kind"`
	Project       string `json:"project"`
	Workspace     string `json:"workspace"`
	Canvas        string `json:"canvas,omitempty"`
	Block         string `json:"block,omitempty"`
	Intent        string `json:"intent,omitempty"`
	Taste         string `json:"taste,omitempty"`
	ParentSession string `json:"parentSession,omitempty"`
	Note          string `json:"note,omitempty"`
	BriefPath     string `json:"briefPath"`
	ResultPath    string `json:"resultPath"`
	CreatedAt     string `json:"createdAt"`
}

// StartResult is printed by `part start --json`.
type StartResult struct {
	Mode       string `json:"mode"` // "child-session" or "inline-fallback"
	SessionID  string `json:"sessionId,omitempty"`
	Reason     string `json:"reason,omitempty"`
	BriefPath  string `json:"briefPath"`
	ResultPath string `json:"resultPath"`
	Workspace  string `json:"workspace"`
}

// Result is the settled deliverable written by `part finish`.
type Result struct {
	Design      string `json:"design,omitempty"`
	Part        string `json:"part"`
	Slug        string `json:"slug"`
	Kind        string `json:"kind"`
	Block       string `json:"block,omitempty"`
	Quote       string `json:"quote"`
	Summary     string `json:"summary"`
	Snippet     string `json:"snippet,omitempty"`
	BriefPath   string `json:"briefPath"`
	ResultPath  string `json:"resultPath"`
	CompletedAt string `json:"completedAt"`
}

// FinishResult is printed by `part finish --json`.
type FinishResult struct {
	HandedOff     bool   `json:"handedOff"`
	ParentSession string `json:"parentSession,omitempty"`
	RequestID     string `json:"requestId,omitempty"`
	ResultPath    string `json:"resultPath"`
	Reason        string `json:"reason,omitempty"`
}

// Deps are the external dependencies for testing and runtime resolution.
type Deps struct {
	Env    home.Env
	Cwd    string
	Picker func(e home.Env, cwd string) (console.Console, string, error)
	Now    func() time.Time
}

func (d Deps) env() home.Env {
	if d.Env == nil {
		return home.OSEnv
	}
	return d.Env
}

func (d Deps) cwd() string {
	if d.Cwd != "" {
		return d.Cwd
	}
	wd, _ := os.Getwd()
	return wd
}

func (d Deps) pick() (console.Console, string, error) {
	if d.Picker != nil {
		return d.Picker(d.env(), d.cwd())
	}
	return session.Pick(d.env(), d.cwd())
}

func (d Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now().UTC()
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slug turns a component or motion label into a filesystem-safe slug.
func Slug(name string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if s != "" {
		return s
	}
	sum := sha1.Sum([]byte(strings.TrimSpace(name)))
	return "p-" + hex.EncodeToString(sum[:4])
}

func resolvePartDir(project, design, canvasPath, slug string) string {
	if canvasPath != "" {
		return filepath.Join(filepath.Dir(canvasPath), "work", "part-"+slug)
	}
	if design != "" {
		return filepath.Join(project, "docs", "design", "tmp", design, "canvas", "work", "part-"+slug)
	}
	return filepath.Join(project, ".tmp", "design-part", "part-"+slug)
}

func kickoffPrompt(b Brief) string {
	var lines []string
	lines = append(lines, fmt.Sprintf("请执行 `/design-studio:polish-details`（子会话模式），专门打磨「%s」（类型：%s）。", b.Part, b.Kind))
	lines = append(lines, "上下文交接文件：`"+b.BriefPath+"`（先读它取项目目录、画布、块 id、意图文件与品味路径）。")
	lines = append(lines, "规则：只用对话内嵌可交互 Prototype 陪人反复打磨，必须遵守项目 `DESIGN.md` 与已有组件，不在浏览器另开标签页。人拍板后跑 `dyna design part finish --brief \""+b.BriefPath+"\" --quote \"<人的原话>\" --summary \"<改动摘要>\" [--snippet \"<片段路径>\"] --json` 回传主会话。")
	return strings.Join(lines, "\n")
}

func handoffPrompt(b Brief, r Result) string {
	var lines []string
	lines = append(lines, fmt.Sprintf("局部打磨「%s」（%s）已在子会话拍板完成。", r.Part, r.Kind))
	lines = append(lines, "结果文件：`"+r.ResultPath+"`")
	if r.Block != "" {
		lines = append(lines, "目标块：`"+r.Block+"`")
	}
	if r.Snippet != "" {
		lines = append(lines, "定稿片段：`"+r.Snippet+"`")
	}
	lines = append(lines, "摘要："+r.Summary)
	lines = append(lines, "人的原话："+r.Quote)
	lines = append(lines, "请将该拍板结果合入正式画布下一版 `v<N+1>.html`（动效同步合入 `motion-v<N>.html`），更新 `intent.md` 的「人的决定」，并刷新右侧唯一正式画布标签页给人看全局与 1:1 实效。")
	return strings.Join(lines, "\n")
}

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func emit(cmd *cobra.Command, v any, text string) error {
	if j, _ := cmd.Flags().GetBool("json"); j {
		enc := json.NewEncoder(cmd.OutOrStdout())
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	_, err := fmt.Fprintln(cmd.OutOrStdout(), text)
	return err
}

func str(cmd *cobra.Command, name string) string {
	v, _ := cmd.Flags().GetString(name)
	return strings.TrimSpace(v)
}

// Command is the `design part` command group.
func Command(d Deps) *cobra.Command {
	g := registry.Group("part", "局部组件与动效打磨的子会话封装：start 打包上下文并在同工作区开子会话（无控制台则退回当前会话），finish 落盘 result.json 并回传主会话")
	g.AddCommand(startCommand(d), finishCommand(d))
	return g
}

func startCommand(d Deps) *cobra.Command {
	c := &cobra.Command{
		Use:           "start",
		Short:         "打包局部打磨上下文写进 brief.json，并在当前工作区开一个聚焦的子会话专门打磨；当前运行环境不支持开子会话时退回当前会话（mode=inline-fallback）",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.Flags().String("part", "", "要打磨的组件或动效名（必填）")
	c.Flags().String("kind", "component", "打磨类型：component 或 motion")
	c.Flags().String("design", "", "所属设计名（docs/design/tmp/<设计名>/）")
	c.Flags().String("project", "", "项目目录绝对路径（默认当前目录）")
	c.Flags().String("workspace", "", "工作区路径（默认当前目录）")
	c.Flags().String("canvas", "", "当前正式画布 v<N>.html 绝对路径")
	c.Flags().String("block", "", "目标 Frame 的块 id")
	c.Flags().String("intent", "", "intent.md 绝对路径")
	c.Flags().String("taste", "", "个人 TASTE.md 绝对路径")
	c.Flags().String("parent", "", "主会话 id（默认读 ORCA_AGENT_SESSION_ID）")
	c.Flags().String("agent", "", "子会话用的 agent（不给读 dyna env 的 design.agent，仍空用控制台默认）")
	c.Flags().String("model", "", "子会话用的模型 id（不给读 dyna env 的 design.model）")
	c.Flags().String("effort", "", "子会话的思考强度（不给读 dyna env 的 design.part.effort，回退 design.effort；需配模型）")
	c.Flags().String("note", "", "人的原话或补充要求")
	c.Flags().Bool("json", false, "打印 JSON")
	registry.Mark(c, registry.CallerSession, "dyna design part start --part <名>")

	c.RunE = func(cmd *cobra.Command, _ []string) error {
		partName := str(cmd, "part")
		if partName == "" {
			return nexterr.Plain("dyna design part start 需要 --part <组件或动效名>")
		}
		kind := str(cmd, "kind")
		if kind != "component" && kind != "motion" {
			return nexterr.Plain("--kind 只接受 component 或 motion，收到 %q", kind)
		}
		cwd := d.cwd()
		project := str(cmd, "project")
		if project == "" {
			project = cwd
		}
		workspace := str(cmd, "workspace")
		if workspace == "" {
			workspace = cwd
		}
		parent := str(cmd, "parent")
		if parent == "" {
			parent = strings.TrimSpace(d.env()("ORCA_AGENT_SESSION_ID"))
		}
		slug := Slug(partName)
		partDir := resolvePartDir(project, str(cmd, "design"), str(cmd, "canvas"), slug)
		briefPath := filepath.Join(partDir, "brief.json")
		resultPath := filepath.Join(partDir, "result.json")

		brief := Brief{
			Design:        str(cmd, "design"),
			Part:          partName,
			Slug:          slug,
			Kind:          kind,
			Project:       project,
			Workspace:     workspace,
			Canvas:        str(cmd, "canvas"),
			Block:         str(cmd, "block"),
			Intent:        str(cmd, "intent"),
			Taste:         str(cmd, "taste"),
			ParentSession: parent,
			Note:          str(cmd, "note"),
			BriefPath:     briefPath,
			ResultPath:    resultPath,
			CreatedAt:     d.now().Format(time.RFC3339),
		}
		if err := writeJSON(briefPath, brief); err != nil {
			return nexterr.Plain("写入 %s 失败：%v", briefPath, err)
		}

		res := StartResult{
			Mode:       "inline-fallback",
			BriefPath:  briefPath,
			ResultPath: resultPath,
			Workspace:  workspace,
		}
		con, _, err := d.pick()
		if err != nil {
			res.Reason = err.Error()
			return emit(cmd, res, fmt.Sprintf("已在当前会话降级准备打磨「%s」（%s），交接文件：%s", partName, res.Reason, briefPath))
		}
		agent := str(cmd, "agent")
		model := str(cmd, "model")
		effort := str(cmd, "effort")
		if pref, prefErr := env.ResolveDesignLaunch(env.ResolveOptions{
			HomeDir:   home.Dir(d.env()),
			LookupEnv: env.LookupEnvFunc(home.ResolveLookupEnv(nil, d.env())),
		}, true); prefErr == nil {
			if agent == "" {
				agent = pref.Agent
			}
			if model == "" {
				model = pref.Model
			}
			if effort == "" && model != "" {
				effort = pref.Effort
			}
		} else {
			return prefErr
		}
		sess, err := con.Chat(console.ChatOptions{
			Workspace: workspace,
			Agent:     agent,
			Model:     model,
			Effort:    effort,
			Prompt:    kickoffPrompt(brief),
			Focus:     true,
		})
		if err != nil {
			res.Reason = err.Error()
			return emit(cmd, res, fmt.Sprintf("开子会话未成，降级在当前会话打磨「%s」（%s），交接文件：%s", partName, res.Reason, briefPath))
		}
		res.Mode = "child-session"
		res.SessionID = sess.ID
		return emit(cmd, res, fmt.Sprintf("已在同工作区开出局部打磨子会话 %s（%s），交接文件：%s", sess.ID, partName, briefPath))
	}
	return c
}

func finishCommand(d Deps) *cobra.Command {
	c := &cobra.Command{
		Use:           "finish",
		Short:         "落盘局部打磨的 result.json；若 brief.json 记有主会话 id 且当前环境支持会话发消息，自动发回主会话唤醒合入正式画布",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.Flags().String("brief", "", "part start 写出的 brief.json 路径（必填）")
	c.Flags().String("quote", "", "人拍板时的原话（必填）")
	c.Flags().String("summary", "", "拍板改动摘要（必填）")
	c.Flags().String("snippet", "", "定稿 HTML/CSS/JS 片段路径")
	c.Flags().String("kind", "", "覆盖打磨类型（默认沿用 brief.json）")
	c.Flags().Bool("json", false, "打印 JSON")
	registry.Mark(c, registry.CallerSession, "dyna design part finish --brief <brief.json> --quote <原话> --summary <摘要>")

	c.RunE = func(cmd *cobra.Command, _ []string) error {
		briefPath := str(cmd, "brief")
		quote := str(cmd, "quote")
		summary := str(cmd, "summary")
		if briefPath == "" || quote == "" || summary == "" {
			return nexterr.Plain("dyna design part finish 需要 --brief、--quote 和 --summary")
		}
		raw, err := os.ReadFile(briefPath)
		if err != nil {
			return nexterr.Plain("读不到 %s：%v", briefPath, err)
		}
		var brief Brief
		if err := json.Unmarshal(raw, &brief); err != nil {
			return nexterr.Plain("解析 %s 失败：%v", briefPath, err)
		}
		kind := str(cmd, "kind")
		if kind == "" {
			kind = brief.Kind
		}
		if kind == "" {
			kind = "component"
		}
		resultPath := brief.ResultPath
		if resultPath == "" {
			resultPath = filepath.Join(filepath.Dir(briefPath), "result.json")
		}
		resDoc := Result{
			Design:      brief.Design,
			Part:        brief.Part,
			Slug:        brief.Slug,
			Kind:        kind,
			Block:       brief.Block,
			Quote:       quote,
			Summary:     summary,
			Snippet:     str(cmd, "snippet"),
			BriefPath:   briefPath,
			ResultPath:  resultPath,
			CompletedAt: d.now().Format(time.RFC3339),
		}
		if err := writeJSON(resultPath, resDoc); err != nil {
			return nexterr.Plain("写入 %s 失败：%v", resultPath, err)
		}

		out := FinishResult{
			ParentSession: brief.ParentSession,
			ResultPath:    resultPath,
		}
		if brief.ParentSession == "" {
			out.Reason = "无主会话 id，未发送 handoff 消息"
			return emit(cmd, out, fmt.Sprintf("已落盘 %s（无主会话 id，直接交回结果）。", resultPath))
		}
		con, _, err := d.pick()
		if err != nil {
			out.Reason = err.Error()
			return emit(cmd, out, fmt.Sprintf("已落盘 %s，但当前环境不支持自动回传主会话（%s）。", resultPath, out.Reason))
		}
		sent, err := con.Send(brief.ParentSession, handoffPrompt(brief, resDoc))
		if err != nil {
			out.Reason = err.Error()
			return emit(cmd, out, fmt.Sprintf("已落盘 %s，回传主会话 %s 失败（%s）。", resultPath, brief.ParentSession, out.Reason))
		}
		out.HandedOff = true
		out.RequestID = sent.Request
		return emit(cmd, out, fmt.Sprintf("已落盘 %s 并回传主会话 %s（request %s）。", resultPath, brief.ParentSession, sent.Request))
	}
	return c
}
