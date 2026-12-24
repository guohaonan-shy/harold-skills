package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/console"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// WaitForKinds are the allowed values for --wait-for on block and blocked commands.
var WaitForKinds = []string{"release", "external", "other"}

// BlockedEntry is one blocked workspace record stored in ~/.idea-loop/blocked.json.
type BlockedEntry struct {
	Workspace  string `json:"workspace"`
	SessionID  string `json:"sessionId"`
	Issue      string `json:"issue"`
	FromGroup  string `json:"fromGroup"`
	WaitFor    string `json:"waitFor"`
	WaitRepo   string `json:"waitRepo,omitempty"`
	Reason     string `json:"reason"`
	HostAction string `json:"hostAction,omitempty"`
	OnResume   string `json:"onResume"`
	BlockedAt  string `json:"blockedAt"`
}

type blockedFile struct {
	Entries []BlockedEntry `json:"entries"`
}

var (
	titleGitHubIssueRe = regexp.MustCompile(`#(\d+)\b`)
	titleLinearIssueRe = regexp.MustCompile(`\b([A-Za-z][A-Za-z0-9]*-\d+)\b`)
)

func isWaitFor(v string) bool {
	for _, k := range WaitForKinds {
		if k == v {
			return true
		}
	}
	return false
}

func normalizeWaitRepo(raw string) string {
	s := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(raw), "/"), ".git")
	if i := strings.LastIndexAny(s, "/:"); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimSpace(s)
}

func formatWaitTag(waitFor, waitRepo string) string {
	if r := strings.TrimSpace(waitRepo); r != "" {
		return waitFor + ":" + r
	}
	return waitFor
}

func blockedFilePath(e home.Env) string {
	if p := strings.TrimSpace(e("IDEA_LOOP_BLOCKED_FILE")); p != "" {
		return p
	}
	return filepath.Join(home.UserHome(e), ".idea-loop", "blocked.json")
}

func normalizeWorkspace(ws, cwd string) string {
	s := strings.TrimSpace(ws)
	if s == "" {
		s = cwd
	}
	if !filepath.IsAbs(s) && cwd != "" {
		s = filepath.Join(cwd, s)
	}
	if abs, err := filepath.Abs(s); err == nil {
		s = abs
	}
	s = filepath.Clean(s)
	if resolved, err := filepath.EvalSymlinks(s); err == nil {
		return filepath.Clean(resolved)
	}
	return s
}

func parseIssueFromTitle(title string) string {
	if m := titleGitHubIssueRe.FindStringSubmatch(title); m != nil {
		return m[1]
	}
	if m := titleLinearIssueRe.FindStringSubmatch(title); m != nil {
		return m[1]
	}
	return ""
}

func readBlockedFile(path string) ([]BlockedEntry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []BlockedEntry{}, nil
		}
		return nil, nexterr.Plain("读不了 %s：%v", path, err)
	}
	var f blockedFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, nexterr.Plain("%s 格式不对，没动它：%v", path, err)
	}
	if f.Entries == nil {
		return []BlockedEntry{}, nil
	}
	return f.Entries, nil
}

func sortBlockedEntries(entries []BlockedEntry) {
	sort.SliceStable(entries, func(i, j int) bool {
		ti, errI := time.Parse(time.RFC3339, entries[i].BlockedAt)
		tj, errJ := time.Parse(time.RFC3339, entries[j].BlockedAt)
		if errI == nil && errJ == nil && !ti.Equal(tj) {
			return ti.Before(tj)
		}
		if entries[i].BlockedAt != entries[j].BlockedAt {
			return entries[i].BlockedAt < entries[j].BlockedAt
		}
		return entries[i].Workspace < entries[j].Workspace
	})
}

func writeBlockedFile(path string, entries []BlockedEntry) error {
	if entries == nil {
		entries = []BlockedEntry{}
	}
	sortBlockedEntries(entries)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nexterr.Plain("建不了目录 %s：%v", dir, err)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(blockedFile{Entries: entries}); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "blocked-*.tmp")
	if err != nil {
		return nexterr.Plain("写临时文件失败：%v", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return nexterr.Plain("写临时文件失败：%v", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return nexterr.Plain("关闭临时文件失败：%v", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return nexterr.Plain("更新 %s 失败：%v", path, err)
	}
	return nil
}

func updateBlockedFile(path string, mutate func([]BlockedEntry) ([]BlockedEntry, bool, error)) error {
	return withBlockedFileLock(path, func() error {
		entries, err := readBlockedFile(path)
		if err != nil {
			return err
		}
		next, changed, err := mutate(entries)
		if err != nil {
			return err
		}
		if !changed {
			return nil
		}
		return writeBlockedFile(path, next)
	})
}

func findBlockedIndex(entries []BlockedEntry, workspace string) int {
	for i, e := range entries {
		if normalizeWorkspace(e.Workspace, "") == workspace {
			return i
		}
	}
	return -1
}

func findWorkspace(list []console.Workspace, workspace string) (console.Workspace, bool) {
	for _, w := range list {
		if normalizeWorkspace(w.Path, "") == workspace {
			return w, true
		}
	}
	return console.Workspace{}, false
}

func blockCommand(d Deps) *cobra.Command {
	cmd := leaf("block", "把工作区移入 blocked 分组并在 ~/.idea-loop/blocked.json 登记原列与等待信息",
		func(c console.Console, cmd *cobra.Command, args []string) error {
			waitFor := strings.TrimSpace(str(cmd, "wait-for"))
			if !isWaitFor(waitFor) {
				return nexterr.Plain("--wait-for 要是 %s", strings.Join(WaitForKinds, " / "))
			}
			rawWaitRepo := str(cmd, "wait-repo")
			waitRepo := normalizeWaitRepo(rawWaitRepo)
			if waitFor == "release" && waitRepo == "" {
				if cmd.Flags().Changed("wait-repo") && strings.TrimSpace(rawWaitRepo) != "" {
					return nexterr.Plain("--wait-repo 无效（规范化后为空），请传仓库短名、owner/repo 或 git URL")
				}
				return nexterr.Plain("--wait-for release 要 --wait-repo 指定等待发版的仓库（如 harold-skills）")
			}
			if cmd.Flags().Changed("wait-repo") && waitRepo == "" {
				return nexterr.Plain("--wait-repo 无效（规范化后为空），请传仓库短名、owner/repo 或 git URL")
			}
			reason := strings.TrimSpace(str(cmd, "reason"))
			if reason == "" {
				return nexterr.Plain("要 --reason 说明在等什么")
			}
			onResume := strings.TrimSpace(str(cmd, "on-resume"))
			if onResume == "" {
				return nexterr.Plain("要 --on-resume 说明唤醒后本会话要做什么")
			}
			fromFlag := strings.TrimSpace(str(cmd, "from"))
			if fromFlag != "" {
				if !console.IsGroup(fromFlag) {
					return nexterr.Plain("没有「%s」这个分组；分组：%s", fromFlag, strings.Join(console.Groups, " / "))
				}
				if fromFlag == "blocked" {
					return nexterr.Plain("--from 不能是 blocked")
				}
			}

			ws := normalizeWorkspace(str(cmd, "workspace"), d.cwd())
			if ws == "" {
				return nexterr.Plain("找不到工作区路径：传 --workspace")
			}

			regPath := blockedFilePath(d.env())
			entries, err := readBlockedFile(regPath)
			if err != nil {
				return err
			}
			existingIdx := findBlockedIndex(entries, ws)
			var existing *BlockedEntry
			if existingIdx >= 0 {
				e := entries[existingIdx]
				existing = &e
			}

			issue := strings.TrimSpace(str(cmd, "issue"))
			fromGroup := fromFlag

			if fromGroup == "" || issue == "" {
				list, err := c.List("", 0)
				if err != nil {
					if fromGroup == "" {
						return err
					}
				} else if w, ok := findWorkspace(list, ws); ok {
					if issue == "" {
						if w.Issue != "" {
							issue = w.Issue
						} else {
							issue = parseIssueFromTitle(w.Title)
						}
					}
					if fromGroup == "" {
						switch w.Group {
						case "blocked":
							if existing != nil && existing.FromGroup != "" && existing.FromGroup != "blocked" {
								fromGroup = existing.FromGroup
							} else {
								return nexterr.Plain("工作区 %s 已在 blocked 列且没有登记记录，请用 --from <原列> 指定原分组", ws)
							}
						case "":
							return nexterr.Plain("工作区 %s 不在已知分组里，请用 --from <原列> 指定原分组", ws)
						default:
							fromGroup = w.Group
						}
					}
				} else if fromGroup == "" {
					if existing != nil && existing.FromGroup != "" && existing.FromGroup != "blocked" {
						fromGroup = existing.FromGroup
					} else {
						return nexterr.Plain("看板里找不到工作区 %s，请用 --from <原列> 指定原分组", ws)
					}
				}
			}

			if issue == "" && existing != nil {
				issue = existing.Issue
			}

			sessionID := strings.TrimSpace(str(cmd, "session"))
			if sessionID == "" {
				sessionID = strings.TrimSpace(d.env()("ORCA_AGENT_SESSION_ID"))
			}
			if sessionID == "" && existing != nil {
				sessionID = existing.SessionID
			}

			if _, err := c.Set(ws, "blocked", ""); err != nil {
				return err
			}

			entry := BlockedEntry{
				Workspace:  ws,
				SessionID:  sessionID,
				Issue:      issue,
				FromGroup:  fromGroup,
				WaitFor:    waitFor,
				WaitRepo:   waitRepo,
				Reason:     reason,
				HostAction: strings.TrimSpace(str(cmd, "host-action")),
				OnResume:   onResume,
				BlockedAt:  time.Now().UTC().Format(time.RFC3339),
			}
			if err := updateBlockedFile(regPath, func(cur []BlockedEntry) ([]BlockedEntry, bool, error) {
				if idx := findBlockedIndex(cur, ws); idx >= 0 {
					cur[idx] = entry
				} else {
					cur = append(cur, entry)
				}
				return cur, true, nil
			}); err != nil {
				return err
			}

			text := fmt.Sprintf("已移入 blocked（原列 %s）：%s [%s] %s", entry.FromGroup, entry.Workspace, formatWaitTag(entry.WaitFor, entry.WaitRepo), entry.Reason)
			return emit(d, cmd, entry, text)
		}, d)
	cmd.Args = cobra.NoArgs
	cmd.Flags().String("workspace", "", "工作区路径（默认当前目录）")
	cmd.Flags().String("session", "", "会话 id（默认读 ORCA_AGENT_SESSION_ID，可空）")
	cmd.Flags().String("issue", "", "关联的 issue 号（可选，缺省尝试从工作区元数据或标题解析）")
	cmd.Flags().String("from", "", "覆盖原列（缺省从看板读取当前分组，不能是 blocked）")
	cmd.Flags().String("wait-for", "", "等待类型（必填）：release / external / other")
	cmd.Flags().String("wait-repo", "", "等待发版的仓库短名、owner/repo 或 git URL（--wait-for release 时必填）")
	cmd.Flags().String("reason", "", "等待原因（必填）")
	cmd.Flags().String("host-action", "", "发版后由 automation 代跑的机器级动作（可选）")
	cmd.Flags().String("on-resume", "", "唤醒后本会话要执行的动作（必填）")
	return cmd
}

func unblockCommand(d Deps) *cobra.Command {
	cmd := leaf("unblock", "把工作区从 blocked 移回原列（或 --to 指定分组）并从 ~/.idea-loop/blocked.json 移除登记",
		func(c console.Console, cmd *cobra.Command, args []string) error {
			toFlag := strings.TrimSpace(str(cmd, "to"))
			if toFlag != "" {
				if !console.IsGroup(toFlag) {
					return nexterr.Plain("没有「%s」这个分组；分组：%s", toFlag, strings.Join(console.Groups, " / "))
				}
				if toFlag == "blocked" {
					return nexterr.Plain("--to 不能是 blocked")
				}
			}

			ws := normalizeWorkspace(str(cmd, "workspace"), d.cwd())
			if ws == "" {
				return nexterr.Plain("找不到工作区路径：传 --workspace")
			}

			regPath := blockedFilePath(d.env())
			entries, err := readBlockedFile(regPath)
			if err != nil {
				return err
			}
			idx := findBlockedIndex(entries, ws)
			var removedEntry *BlockedEntry
			if idx >= 0 {
				e := entries[idx]
				removedEntry = &e
			}

			targetGroup := toFlag
			if targetGroup == "" {
				if removedEntry != nil && removedEntry.FromGroup != "" && removedEntry.FromGroup != "blocked" {
					targetGroup = removedEntry.FromGroup
				} else {
					return nexterr.Plain("未找到工作区 %s 的 blocked 登记记录，请用 --to <分组> 指定目标分组", ws)
				}
			}

			if _, err := c.Set(ws, targetGroup, ""); err != nil {
				return err
			}

			removed := false
			if err := updateBlockedFile(regPath, func(cur []BlockedEntry) ([]BlockedEntry, bool, error) {
				idx := findBlockedIndex(cur, ws)
				if idx < 0 {
					return cur, false, nil
				}
				e := cur[idx]
				removedEntry = &e
				removed = true
				return append(cur[:idx], cur[idx+1:]...), true, nil
			}); err != nil {
				return err
			}

			res := struct {
				Workspace string        `json:"workspace"`
				ToGroup   string        `json:"toGroup"`
				Removed   bool          `json:"removed"`
				Entry     *BlockedEntry `json:"entry,omitempty"`
			}{
				Workspace: ws,
				ToGroup:   targetGroup,
				Removed:   removed,
				Entry:     removedEntry,
			}
			return emit(d, cmd, res, fmt.Sprintf("已移回 %s：%s", targetGroup, ws))
		}, d)
	cmd.Args = cobra.NoArgs
	cmd.Flags().String("workspace", "", "工作区路径（默认当前目录）")
	cmd.Flags().String("to", "", "覆盖目标分组（缺省使用登记的原列，不能是 blocked）")
	return cmd
}

func blockedCommand(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:           "blocked",
		Short:         "列出 ~/.idea-loop/blocked.json 中被挡的工作区（按登记时间升序，可按 --wait-for / --wait-repo 过滤）",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			waitFor := strings.TrimSpace(str(cmd, "wait-for"))
			if waitFor != "" && !isWaitFor(waitFor) {
				return nexterr.Plain("--wait-for 要是 %s", strings.Join(WaitForKinds, " / "))
			}
			waitRepo := ""
			if cmd.Flags().Changed("wait-repo") {
				waitRepo = normalizeWaitRepo(str(cmd, "wait-repo"))
				if waitRepo == "" {
					return nexterr.Plain("--wait-repo 无效（规范化后为空），请传仓库短名、owner/repo 或 git URL")
				}
			}

			entries, err := readBlockedFile(blockedFilePath(d.env()))
			if err != nil {
				return err
			}
			sortBlockedEntries(entries)

			filtered := make([]BlockedEntry, 0, len(entries))
			for _, e := range entries {
				if waitFor != "" && e.WaitFor != waitFor {
					continue
				}
				if waitRepo != "" && normalizeWaitRepo(e.WaitRepo) != waitRepo {
					continue
				}
				filtered = append(filtered, e)
			}

			lines := make([]string, len(filtered))
			for i, e := range filtered {
				lines[i] = fmt.Sprintf("%s  %s  [%s]  from=%s  %s", e.BlockedAt, e.Workspace, formatWaitTag(e.WaitFor, e.WaitRepo), e.FromGroup, e.Reason)
			}
			return emit(d, cmd, blockedFile{Entries: filtered}, strings.Join(lines, "\n"))
		},
	}
	cmd.Flags().String("wait-for", "", "按等待类型过滤：release / external / other")
	cmd.Flags().String("wait-repo", "", "按等待发版的仓库过滤（短名、owner/repo 或 git URL；严格排除无 waitRepo 的记录）")
	cmd.Flags().Bool("json", false, "打印 JSON")
	registry.Mark(cmd, registry.CallerSession, "")
	return cmd
}
