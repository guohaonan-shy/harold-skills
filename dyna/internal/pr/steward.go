package pr

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

const (
	defaultStewardMaxRounds = 2
	stewardStatusWatching   = "watching"
)

var stewardStopReasons = []string{"merged", "closed", "expired", "escalated", "stopped"}

// StewardRound records one automatic fix round attempted during pre-merge stewarding.
type StewardRound struct {
	Round   int    `json:"round"`
	Event   string `json:"event"`
	Summary string `json:"summary"`
	At      string `json:"at"`
}

// StewardState is the persisted pre-merge stewarding ledger for a single PR.
type StewardState struct {
	Repo         string         `json:"repo"`
	PR           int            `json:"pr"`
	SessionID    string         `json:"sessionId"`
	Workspace    string         `json:"workspace"`
	RoundsUsed   int            `json:"roundsUsed"`
	MaxRounds    int            `json:"maxRounds"`
	AutomationID string         `json:"automationId"`
	Status       string         `json:"status"`
	Rounds       []StewardRound `json:"rounds,omitempty"`
	UpdatedAt    string         `json:"updatedAt"`
}

func (s StewardState) effectiveMaxRounds() int {
	if s.MaxRounds > defaultStewardMaxRounds {
		return defaultStewardMaxRounds
	}
	return s.MaxRounds
}

func (s StewardState) canAutoFix() bool {
	return s.Status == stewardStatusWatching && s.RoundsUsed < s.effectiveMaxRounds()
}

type stewardOutput struct {
	StewardState
	CanAutoFix bool `json:"canAutoFix"`
}

type stewardStopOutput struct {
	StewardState
	CanAutoFix           bool   `json:"canAutoFix"`
	PreviousAutomationID string `json:"previousAutomationId"`
}

func parsePRNumber(raw string) (int, bool) {
	if !numRe.MatchString(raw) {
		return 0, false
	}
	n, err := strconv.Atoi(raw)
	return n, err == nil && n > 0
}

func (d Deps) stewardFile(pr string) (string, error) {
	top, err := d.git("rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return filepath.Join(strings.TrimSpace(top), ".tmp", "pr-review", pr, "steward.json"), nil
}

func (d Deps) stewardNow() string {
	return d.now().UTC().Format(time.RFC3339)
}

func missingStewardState(pr string) error {
	return &nexterr.Exit{Code: 2, Msg: fmt.Sprintf("PR #%s 没有看护状态记录", pr)}
}

func readStewardState(file, pr string) (StewardState, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		if os.IsNotExist(err) {
			return StewardState{}, missingStewardState(pr)
		}
		return StewardState{}, err
	}
	var s StewardState
	if err := json.Unmarshal(b, &s); err != nil {
		return StewardState{}, fmt.Errorf("PR #%s 的看护状态文件损坏：%v", pr, err)
	}
	return s, nil
}

// writeStewardAtomic replaces path via a temp file in the same directory so interrupted writes never leave partial JSON.
func writeStewardAtomic(path string, s StewardState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := writeJSON(&buf, s); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".steward-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

func (d Deps) stewardCommand() *cobra.Command {
	steward := registry.Group("steward", "PR 合并前自动看护的状态账本（.tmp/pr-review/<PR 号>/steward.json）与轮次上限守门")

	initCmd := leaf("init <owner/repo> <pr>", "初始化或读取 PR 看护状态（重复初始化保留已有 roundsUsed、automationId 与 status）", "dyna pr steward status <pr>",
		func(cmd *cobra.Command, args []string) error {
			use := "steward init <owner/repo> <pr> --session <session-id> --workspace <path> [--max-rounds <n>]"
			if len(args) != 2 {
				return usage(use)
			}
			repo, pr, err := repoAndPR(use, args)
			if err != nil {
				return err
			}
			prNum, ok := parsePRNumber(pr)
			if !ok {
				return usage(use)
			}
			sessionID, _ := cmd.Flags().GetString("session")
			workspace, _ := cmd.Flags().GetString("workspace")
			maxRounds, _ := cmd.Flags().GetInt("max-rounds")
			sessionID = strings.TrimSpace(sessionID)
			workspace = strings.TrimSpace(workspace)
			if sessionID == "" || workspace == "" || maxRounds < 1 {
				return usage(use)
			}
			if maxRounds > defaultStewardMaxRounds {
				return fmt.Errorf("自动修复轮次上限（--max-rounds）不得超过 %d，收到 %d", defaultStewardMaxRounds, maxRounds)
			}
			return d.stewardInit(repo, pr, prNum, sessionID, workspace, maxRounds)
		})
	initCmd.Flags().String("session", "", "原 issue 会话 ID（必填）")
	initCmd.Flags().String("workspace", "", "原工作区路径（必填）")
	initCmd.Flags().Int("max-rounds", defaultStewardMaxRounds, fmt.Sprintf("最大自动修复轮次（1-%d）", defaultStewardMaxRounds))

	statusCmd := leaf("status <pr>", "打印 PR 看护状态 JSON（含 canAutoFix）；没有记录退出 2", "",
		func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usage("steward status <pr>")
			}
			if _, ok := parsePRNumber(args[0]); !ok {
				return usage("steward status <pr>")
			}
			return d.stewardStatus(args[0])
		})

	setWatchCmd := leaf("set-watch <pr> <automation-id>", "登记或替换当前活跃监听 automationId（覆盖旧 ID，不增加 roundsUsed）", "",
		func(cmd *cobra.Command, args []string) error {
			use := "steward set-watch <pr> <automation-id>"
			if len(args) != 2 {
				return usage(use)
			}
			if _, ok := parsePRNumber(args[0]); !ok {
				return usage(use)
			}
			automationID := strings.TrimSpace(args[1])
			if automationID == "" {
				return usage(use)
			}
			return d.stewardSetWatch(args[0], automationID)
		})

	recordCmd := leaf("record-round <pr>", "记录一轮自动修复（roundsUsed + 1）；已达 maxRounds 上限则拒绝并退出 2，不改账本", "",
		func(cmd *cobra.Command, args []string) error {
			use := "steward record-round <pr> --event <type> --summary <text>"
			if len(args) != 1 {
				return usage(use)
			}
			if _, ok := parsePRNumber(args[0]); !ok {
				return usage(use)
			}
			event, _ := cmd.Flags().GetString("event")
			summary, _ := cmd.Flags().GetString("summary")
			event = strings.TrimSpace(event)
			summary = strings.TrimSpace(summary)
			if event == "" || summary == "" {
				return usage(use)
			}
			return d.stewardRecordRound(args[0], event, summary)
		})
	recordCmd.Flags().String("event", "", "触发事件类型（必填）")
	recordCmd.Flags().String("summary", "", "本轮修复结果摘要（必填）")

	stopCmd := leaf("stop <pr>", "结束 PR 看护、清空活跃 automationId，并在 previousAutomationId 返回原 ID 供取消监听", "",
		func(cmd *cobra.Command, args []string) error {
			use := "steward stop <pr> --reason <" + strings.Join(stewardStopReasons, "|") + ">"
			if len(args) != 1 {
				return usage(use)
			}
			if _, ok := parsePRNumber(args[0]); !ok {
				return usage(use)
			}
			reason, _ := cmd.Flags().GetString("reason")
			if !oneOf(stewardStopReasons, reason) {
				return usage(use)
			}
			return d.stewardStop(args[0], reason)
		})
	stopCmd.Flags().String("reason", "", "结束原因："+strings.Join(stewardStopReasons, "、")+"（必填）")

	steward.AddCommand(initCmd, statusCmd, setWatchCmd, recordCmd, stopCmd)
	return steward
}

func (d Deps) stewardInit(repo, pr string, prNum int, sessionID, workspace string, maxRounds int) error {
	file, err := d.stewardFile(pr)
	if err != nil {
		return err
	}
	var out stewardOutput
	err = withStewardFileLock(file, func() error {
		b, err := os.ReadFile(file)
		if err == nil {
			var existing StewardState
			if err := json.Unmarshal(b, &existing); err != nil {
				return fmt.Errorf("PR #%s 的看护状态文件损坏：%v", pr, err)
			}
			if existing.Repo != repo {
				return fmt.Errorf("PR #%s 已有其他仓库（%s）的看护状态记录，与 %s 不一致", pr, existing.Repo, repo)
			}
			if existing.SessionID != sessionID || existing.Workspace != workspace {
				existing.SessionID = sessionID
				existing.Workspace = workspace
				existing.UpdatedAt = d.stewardNow()
				if err := writeStewardAtomic(file, existing); err != nil {
					return err
				}
			}
			out = stewardOutput{StewardState: existing, CanAutoFix: existing.canAutoFix()}
			return nil
		}
		if !os.IsNotExist(err) {
			return err
		}
		state := StewardState{
			Repo:       repo,
			PR:         prNum,
			SessionID:  sessionID,
			Workspace:  workspace,
			RoundsUsed: 0,
			MaxRounds:  maxRounds,
			Status:     stewardStatusWatching,
			UpdatedAt:  d.stewardNow(),
		}
		if err := writeStewardAtomic(file, state); err != nil {
			return err
		}
		out = stewardOutput{StewardState: state, CanAutoFix: state.canAutoFix()}
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(d.out(), out)
}

func (d Deps) stewardStatus(pr string) error {
	file, err := d.stewardFile(pr)
	if err != nil {
		return err
	}
	state, err := readStewardState(file, pr)
	if err != nil {
		return err
	}
	return writeJSON(d.out(), stewardOutput{StewardState: state, CanAutoFix: state.canAutoFix()})
}

func (d Deps) stewardSetWatch(pr, automationID string) error {
	file, err := d.stewardFile(pr)
	if err != nil {
		return err
	}
	if _, err := os.Stat(file); os.IsNotExist(err) {
		return missingStewardState(pr)
	}
	var out stewardOutput
	err = withStewardFileLock(file, func() error {
		state, err := readStewardState(file, pr)
		if err != nil {
			return err
		}
		if state.Status != stewardStatusWatching {
			return &nexterr.Exit{Code: 2, Msg: fmt.Sprintf("PR #%s 看护已结束（%s），不能登记新监听", pr, state.Status)}
		}
		state.AutomationID = automationID
		state.UpdatedAt = d.stewardNow()
		if err := writeStewardAtomic(file, state); err != nil {
			return err
		}
		out = stewardOutput{StewardState: state, CanAutoFix: state.canAutoFix()}
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(d.out(), out)
}

func (d Deps) stewardRecordRound(pr, event, summary string) error {
	file, err := d.stewardFile(pr)
	if err != nil {
		return err
	}
	if _, err := os.Stat(file); os.IsNotExist(err) {
		return missingStewardState(pr)
	}
	var out stewardOutput
	err = withStewardFileLock(file, func() error {
		state, err := readStewardState(file, pr)
		if err != nil {
			return err
		}
		if state.Status != stewardStatusWatching {
			return &nexterr.Exit{Code: 2, Msg: fmt.Sprintf("PR #%s 看护已结束（%s），不能记录修复轮次", pr, state.Status)}
		}
		effectiveMax := state.effectiveMaxRounds()
		if state.RoundsUsed >= effectiveMax {
			return &nexterr.Exit{Code: 2, Msg: fmt.Sprintf("PR #%s 已达自动修复轮次上限（%d/%d），拒绝继续自动修复", pr, state.RoundsUsed, effectiveMax)}
		}
		now := d.stewardNow()
		state.RoundsUsed++
		state.Rounds = append(state.Rounds, StewardRound{
			Round:   state.RoundsUsed,
			Event:   event,
			Summary: summary,
			At:      now,
		})
		state.UpdatedAt = now
		if err := writeStewardAtomic(file, state); err != nil {
			return err
		}
		out = stewardOutput{StewardState: state, CanAutoFix: state.canAutoFix()}
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(d.out(), out)
}

func (d Deps) stewardStop(pr, reason string) error {
	file, err := d.stewardFile(pr)
	if err != nil {
		return err
	}
	if _, err := os.Stat(file); os.IsNotExist(err) {
		return missingStewardState(pr)
	}
	var out stewardStopOutput
	err = withStewardFileLock(file, func() error {
		state, err := readStewardState(file, pr)
		if err != nil {
			return err
		}
		prev := state.AutomationID
		state.Status = reason
		state.AutomationID = ""
		state.UpdatedAt = d.stewardNow()
		if err := writeStewardAtomic(file, state); err != nil {
			return err
		}
		out = stewardStopOutput{
			StewardState:         state,
			CanAutoFix:           state.canAutoFix(),
			PreviousAutomationID: prev,
		}
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(d.out(), out)
}
