package console

// The Orca implementation: only Orca's public command line with --json (`orca worktree …`, `orca agent …`), never
// its daemon's own protocol. Removal is dyna's (`dyna worktree remove`): Orca drops a workspace whose worktree is
// gone by itself, and its archive would leave the branch and the processes behind.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/gitrun"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/worktree"
)

// OrcaWaitMax is the longest single `orca agent wait` Orca accepts, in seconds.
const OrcaWaitMax = 600

// orcaDefaultStatus are Orca's board columns, including the default ids for the custom in-design and blocked columns
// (overridable via dyna env keys orca.status.in-design and orca.status.blocked).
var orcaDefaultStatus = map[string]string{
	"triage":      "todo",
	"in-design":   "status-7",
	"in-progress": "in-progress",
	"in-review":   "in-review",
	"blocked":     "status-6",
	"done":        "completed",
}

// Orca drives Orca through its command line.
type Orca struct {
	// Status maps a group to Orca's board-column id; groups it lacks fall back to Orca's default columns.
	Status map[string]string
	// Env reads the session's environment (the session id, the session's own process).
	Env func(string) string
	// Run runs `orca <args>` and gives back its stdout and exit code; nil is the real one on PATH.
	Run func(args []string) (stdout []byte, code int, err error)
	// Detach starts a command that outlives dyna; nil is the real one.
	Detach func(name string, args ...string) error
}

func runOrca(args []string) ([]byte, int, error) {
	cmd := exec.Command("orca", args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if out.Len() == 0 {
			return nil, ee.ExitCode(), nexterr.Plain("orca %s 退出 %d：%s", strings.Join(args, " "), ee.ExitCode(), strings.TrimSpace(errb.String()))
		}
		return out.Bytes(), ee.ExitCode(), nil
	}
	if err != nil {
		return nil, -1, nexterr.Plain("跑不了 orca（Orca 的命令行不在 PATH 上？）：%v", err)
	}
	return out.Bytes(), 0, nil
}

type orcaEnvelope struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// call runs one orca command with --json and decodes its result into v; code is orca's exit code. A reply that is
// not ok is an error carrying Orca's code and message.
func (o Orca) call(v any, args ...string) (code int, err error) {
	run := o.Run
	if run == nil {
		run = runOrca
	}
	args = append(args, "--json")
	out, code, err := run(args)
	if err != nil {
		return code, err
	}
	var env orcaEnvelope
	if err := json.Unmarshal(out, &env); err != nil {
		return code, nexterr.Plain("orca %s 的输出不是 JSON：%s", strings.Join(args, " "), firstLine(string(out)))
	}
	if !env.OK {
		msg := "没有说原因"
		if env.Error != nil {
			msg = env.Error.Code + "：" + env.Error.Message
		}
		return code, nexterr.Plain("orca %s 没成：%s", strings.Join(args, " "), msg)
	}
	if v != nil && len(env.Result) > 0 {
		if err := json.Unmarshal(env.Result, v); err != nil {
			return code, nexterr.Plain("读不懂 orca %s 的结果：%v", strings.Join(args, " "), err)
		}
	}
	return code, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func (o Orca) status(group string) (string, error) {
	if !IsGroup(group) {
		return "", nexterr.Plain("没有「%s」这个分组；分组：%s", group, strings.Join(Groups, " / "))
	}
	if id := o.Status[group]; id != "" {
		return id, nil
	}
	if group == "todo" {
		return "", nil
	}
	if id := orcaDefaultStatus[group]; id != "" {
		return id, nil
	}
	return "", nexterr.Plain("没有 %s 对应的看板状态 id：用 `dyna env set` 配置", group)
}

func (o Orca) groupOf(status string) string {
	for _, g := range Groups {
		if id, err := o.status(g); err == nil && id != "" && id == status {
			return g
		}
	}
	return ""
}

type orcaWorktree struct {
	ID              string `json:"id"`
	Path            string `json:"path"`
	Branch          string `json:"branch"`
	DisplayName     string `json:"displayName"`
	WorkspaceStatus string `json:"workspaceStatus"`
	IsArchived      bool   `json:"isArchived"`
	// LinkedIssue is the GitHub issue number, LinkedLinearIssue the Linear key (FA-123).
	LinkedIssue       json.Number `json:"linkedIssue"`
	LinkedLinearIssue string      `json:"linkedLinearIssue"`
}

// linearKey is a Linear issue: its key (FA-123) or its URL; a GitHub issue is a bare number.
var linearKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*-[0-9]+$|^https://linear\.app/`)

// issueFlag is the `worktree create` flag that links issue: Orca's --issue takes only a GitHub number.
func issueFlag(issue string) string {
	if linearKey.MatchString(issue) {
		return "--linear-issue"
	}
	return "--issue"
}

func (o Orca) workspace(w orcaWorktree) Workspace {
	return Workspace{
		Path:   w.Path,
		Branch: strings.TrimPrefix(w.Branch, "refs/heads/"),
		Title:  w.DisplayName,
		Group:  o.groupOf(w.WorkspaceStatus),
		Status: w.WorkspaceStatus,
		Issue:  firstNonEmpty(w.LinkedLinearIssue, w.LinkedIssue.String()),
	}
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

type orcaOutcome struct {
	Kind      string `json:"kind"`
	SessionID string `json:"sessionId"`
}

func (o Orca) defaultAgent() (string, error) {
	var r struct {
		Agents []struct {
			ID      string `json:"id"`
			Default bool   `json:"default"`
		} `json:"agents"`
	}
	if _, err := o.call(&r, "agent", "installed"); err != nil {
		return "", err
	}
	for _, a := range r.Agents {
		if a.Default {
			return a.ID, nil
		}
	}
	return "", nexterr.Plain("Orca 没有默认 agent（orca agent installed 里没有 default 的一项）：给 --agent")
}

// localBranch makes the branch local when only origin has it: Orca picks up a local branch as it is and starts a
// missing one from the base, which would drop the remote's commits.
func localBranch(repo, branch string) error {
	if _, err := gitrun.Run(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		return nil
	}
	if _, err := gitrun.Run(repo, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch); err != nil {
		return nil
	}
	_, err := gitrun.Run(repo, "branch", branch, "origin/"+branch)
	return err
}

// Open is `orca worktree create` (with the chat when there is a prompt), then `orca worktree set` for the title and
// group. The workspace is independent (--no-parent): as a child of the caller's it would sit under that one and
// not in its own column.
func (o Orca) Open(op OpenOptions) (Opened, error) {
	if op.Repo == "" || op.Name == "" {
		return Opened{}, nexterr.Plain("开工作区要 --repo 和 --name")
	}
	if op.Group != "" {
		if _, err := o.status(op.Group); err != nil {
			return Opened{}, err
		}
	}
	if op.Branch != "" {
		if err := localBranch(op.Repo, op.Branch); err != nil {
			return Opened{}, err
		}
	}
	args := []string{"worktree", "create", "--repo", "path:" + op.Repo, "--name", op.Name}
	if op.Branch != "" {
		args = append(args, "--branch", op.Branch)
	}
	if op.Base != "" {
		args = append(args, "--base-branch", op.Base)
	}
	args = append(args, "--no-parent")
	if op.Issue != "" {
		args = append(args, issueFlag(op.Issue), op.Issue)
	}
	if op.Prompt != "" {
		if op.Effort != "" && op.Model == "" {
			return Opened{}, nexterr.Plain("--effort 需要同时指定 --model")
		}
		agent := op.Agent
		if agent == "" {
			var err error
			if agent, err = o.defaultAgent(); err != nil {
				return Opened{}, err
			}
		}
		args = append(args, "--agent", agent, "--surface", "chat")
		if op.Model != "" {
			args = append(args, "--model", op.Model)
			if op.Effort != "" {
				args = append(args, "--effort", op.Effort)
			}
		}
		args = append(args, "--prompt", op.Prompt)
	}
	var r struct {
		Worktree orcaWorktree `json:"worktree"`
		Launch   *struct {
			Outcome orcaOutcome `json:"outcome"`
		} `json:"launch"`
	}
	if _, err := o.call(&r, args...); err != nil {
		return Opened{}, err
	}
	res := Opened{Workspace: o.workspace(r.Worktree)}
	if op.Prompt != "" {
		if r.Launch == nil || r.Launch.Outcome.SessionID == "" {
			return res, nexterr.Plain("工作区 %s 开了，chat 没开出来（orca 没给会话 id）", res.Workspace.Path)
		}
		res.Session = &Session{ID: r.Launch.Outcome.SessionID, Kind: r.Launch.Outcome.Kind}
	}
	if op.Title != "" || op.Group != "" {
		w, err := o.Set(res.Workspace.Path, op.Group, op.Title)
		if err != nil {
			sid := ""
			if res.Session != nil {
				sid = "，会话 " + res.Session.ID
			}
			return res, nexterr.Plain("工作区 %s 开了%s，归位没成：%v", res.Workspace.Path, sid, err)
		}
		res.Workspace = w
	}
	return res, nil
}

// Chat is `orca agent launch` as a chat in the workspace.
func (o Orca) Chat(op ChatOptions) (Session, error) {
	if op.Workspace == "" || op.Prompt == "" {
		return Session{}, nexterr.Plain("开 chat 要 --workspace 和 --prompt")
	}
	if op.Effort != "" && op.Model == "" {
		return Session{}, nexterr.Plain("--effort 需要同时指定 --model")
	}
	agent := op.Agent
	if agent == "" {
		var err error
		if agent, err = o.defaultAgent(); err != nil {
			return Session{}, err
		}
	}
	var r struct {
		Outcome orcaOutcome `json:"outcome"`
	}
	args := []string{"agent", "launch", "--agent", agent, "--worktree", "path:" + op.Workspace, "--surface", "chat"}
	if op.Model != "" {
		args = append(args, "--model", op.Model)
		if op.Effort != "" {
			args = append(args, "--effort", op.Effort)
		}
	}
	args = append(args, "--prompt", op.Prompt)
	if op.Focus {
		args = append(args, "--focus")
	}
	if _, err := o.call(&r, args...); err != nil {
		return Session{}, err
	}
	out := r.Outcome
	if out.SessionID == "" {
		return Session{}, nexterr.Plain("%s 里的 chat 没开出来（orca 没给会话 id）", op.Workspace)
	}
	return Session{ID: out.SessionID, Kind: out.Kind, Agent: agent}, nil
}

func (o Orca) self(session string) (string, error) {
	if session != "self" {
		return session, nil
	}
	if o.Env != nil {
		if id := o.Env("ORCA_AGENT_SESSION_ID"); id != "" {
			return id, nil
		}
	}
	return "", nexterr.Plain("认不出本会话：ORCA_AGENT_SESSION_ID 没有值（不在 Orca 的 chat 里）")
}

// Send is `orca agent send`.
func (o Orca) Send(session, text string) (Sent, error) {
	session, err := o.self(session)
	if err != nil {
		return Sent{}, err
	}
	var r struct {
		Receipt struct {
			RequestID string `json:"requestId"`
		} `json:"receipt"`
		Mutation struct {
			RequestID string `json:"requestId"`
		} `json:"mutation"`
	}
	if _, err := o.call(&r, "agent", "send", session, text); err != nil {
		return Sent{}, err
	}
	id := r.Receipt.RequestID
	if id == "" {
		id = r.Mutation.RequestID
	}
	if id == "" {
		return Sent{}, nexterr.Plain("消息发出了，orca 没给 request id，等不了这一轮")
	}
	return Sent{Session: session, Request: id}, nil
}

// Wait calls `orca agent wait` again and again, each at most OrcaWaitMax seconds, until the turn is done or limit
// is spent. A single wait that times out has waited all it was asked, so that is what is taken off the limit.
func (o Orca) Wait(request string, limit time.Duration) (Waited, error) {
	if limit <= 0 {
		limit = OrcaWaitMax * time.Second
	}
	left := int(math.Ceil(limit.Seconds()))
	res := Waited{Request: request}
	start := time.Now()
	for {
		t := left
		if t > OrcaWaitMax {
			t = OrcaWaitMax
		}
		var r struct {
			Status  string `json:"status"`
			Outcome string `json:"outcome"`
		}
		_, err := o.call(&r, "agent", "wait", request, "--timeout", fmt.Sprint(t))
		res.Rounds++
		res.Waited = int(time.Since(start).Round(time.Second).Seconds())
		if err != nil {
			return res, err
		}
		res.Status, res.Outcome = r.Status, r.Outcome
		if r.Status != "timed_out" {
			return res, nil
		}
		left -= t
		if left <= 0 {
			return res, nil
		}
	}
}

// Read is `orca agent read`.
func (o Orca) Read(session string, limit int) (Transcript, error) {
	session, err := o.self(session)
	if err != nil {
		return Transcript{}, err
	}
	args := []string{"agent", "read", session}
	if limit > 0 {
		args = append(args, "--limit", fmt.Sprint(limit))
	}
	var r struct {
		State   string  `json:"state"`
		Entries []Entry `json:"entries"`
	}
	if _, err := o.call(&r, args...); err != nil {
		return Transcript{}, err
	}
	if r.Entries == nil {
		r.Entries = []Entry{}
	}
	return Transcript{Session: session, State: r.State, Entries: r.Entries}, nil
}

// List is `orca worktree list` joined with `orca agent list` on the workspace id.
func (o Orca) List(group string, limit int) ([]Workspace, error) {
	if group != "" && !IsGroup(group) {
		return nil, nexterr.Plain("没有「%s」这个分组；分组：%s", group, strings.Join(Groups, " / "))
	}
	if group == "todo" && o.Status[group] == "" {
		return []Workspace{}, nil
	}
	var wl struct {
		Worktrees []orcaWorktree `json:"worktrees"`
	}
	if _, err := o.call(&wl, "worktree", "list"); err != nil {
		return nil, err
	}
	var al struct {
		Agents []struct {
			OrcaSessionID string `json:"orcaSessionId"`
			Kind          string `json:"kind"`
			Agent         string `json:"agent"`
			State         string `json:"state"`
			WorktreeID    string `json:"worktreeId"`
			Title         string `json:"title"`
		} `json:"agents"`
	}
	if _, err := o.call(&al, "agent", "list"); err != nil {
		return nil, err
	}
	sessions := map[string][]Session{}
	for _, a := range al.Agents {
		sessions[a.WorktreeID] = append(sessions[a.WorktreeID], Session{ID: a.OrcaSessionID, Kind: a.Kind, Agent: a.Agent, State: a.State, Title: a.Title})
	}
	out := []Workspace{}
	for _, w := range wl.Worktrees {
		if w.IsArchived || w.Path == "" {
			continue
		}
		ws := o.workspace(w)
		if group != "" && ws.Group != group {
			continue
		}
		ws.Sessions = sessions[w.ID]
		out = append(out, ws)
		if limit > 0 && len(out) == limit {
			break
		}
	}
	return out, nil
}

// Set is `orca worktree set` with the display name and the board column.
func (o Orca) Set(workspace, group, title string) (Workspace, error) {
	if workspace == "" {
		return Workspace{}, nexterr.Plain("要 --workspace")
	}
	var unchanged Workspace
	if group == "todo" && o.Status[group] == "" {
		rows, err := o.List("", 0)
		if err != nil {
			return Workspace{}, err
		}
		found := false
		for _, row := range rows {
			if row.Path == workspace {
				unchanged, found = row, true
				break
			}
		}
		if !found {
			return Workspace{}, nexterr.Plain("没有工作区 %s", workspace)
		}
		if title == "" {
			return unchanged, nil
		}
		group = ""
	}
	args := []string{"worktree", "set", "--worktree", "path:" + workspace}
	if title != "" {
		args = append(args, "--display-name", title)
	}
	var statusID string
	if group != "" {
		id, err := o.status(group)
		if err != nil {
			return Workspace{}, err
		}
		statusID = id
		args = append(args, "--workspace-status", id)
	}
	if len(args) == 4 {
		return Workspace{}, nexterr.Plain("要 --group 或 --title")
	}
	var r struct {
		Worktree orcaWorktree `json:"worktree"`
	}
	if _, err := o.call(&r, args...); err != nil {
		return Workspace{}, err
	}
	if r.Worktree.Path == "" {
		if unchanged.Path != "" {
			unchanged.Title = title
			return unchanged, nil
		}
		return Workspace{Path: workspace, Title: title, Group: group, Status: statusID}, nil
	}
	return o.workspace(r.Worktree), nil
}

var pidOnly = regexp.MustCompile(`^[0-9]+$`)

// Close is `dyna worktree remove`; Orca takes the workspace off its board a few seconds after the worktree is gone.
// Orca keeps a chat whose workspace is gone, its process still running, so ending oneself is a kill of the session's
// own process (CLAUDE_PID) three seconds later, after dyna has printed and exited. A session without one (another
// agent) is ended by Orca.
func (o Orca) Close(out io.Writer, workspace, repo string, force, endSelf bool) error {
	if err := worktree.Remove(out, repo, workspace, false, force); err != nil {
		return err
	}
	if !endSelf || o.Env == nil {
		return nil
	}
	pid := o.Env("CLAUDE_PID")
	if !pidOnly.MatchString(pid) {
		return nil
	}
	detach := o.Detach
	if detach == nil {
		detach = detached
	}
	if err := detach("sh", "-c", "sleep 3; kill "+pid); err != nil {
		return nexterr.Plain("工作区已收掉，结束本会话没成：%v", err)
	}
	fmt.Fprintf(out, "3 秒后结束本会话（进程 %s）\n", pid)
	return nil
}

func detached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
