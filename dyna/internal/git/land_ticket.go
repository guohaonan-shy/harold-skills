package git

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/gitrun"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/ledger"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

func landTicketCommand(d Deps) *cobra.Command {
	c := leaf(
		"land-ticket",
		"把当前工单分支压成父提交等于指定基线的单一提交，自动写入并校验 Ticket trailer；遇合并冲突保留现场并提示重跑",
		"dyna git land-ticket --base <基线提交> --ticket <NN-slug> -m <说明>",
		func(cmd *cobra.Command, _ []string) error {
			repo, _ := cmd.Flags().GetString("repo")
			base, _ := cmd.Flags().GetString("base")
			ticket, _ := cmd.Flags().GetString("ticket")
			msgs, _ := cmd.Flags().GetStringArray("message")
			return landTicket(d, repo, base, ticket, msgs)
		},
	)
	c.Args = cobra.NoArgs
	c.Flags().String("repo", "", repoUsage)
	c.Flags().String("base", "", "目标基线提交（钉住的集成分支提交 T 的 SHA 或引用）")
	c.Flags().String("ticket", "", "工单标识（<NN>-<slug>，一字不差等于工单文件名去掉 .md）")
	c.Flags().StringArrayP("message", "m", nil, "提交说明；可重复，每个 -m 一段（自动补齐末尾 Ticket: <NN>-<slug> 行）")
	return c
}

func validTicketID(ticket string) bool {
	if ticket == "" || strings.ContainsAny(ticket, "\r\n \t") {
		return false
	}
	got, ok := ledger.TicketOf("Ticket: " + ticket)
	return ok && got == ticket
}

func landTicketRerunCmd(repo, base, ticket string) string {
	return fmt.Sprintf("dyna git land-ticket%s --base %s --ticket %s -m <说明>", repoArg(repo), base, ticket)
}

func landTicket(d Deps, repo, base, ticket string, msgs []string) error {
	base = strings.TrimSpace(base)
	ticket = strings.TrimSpace(ticket)
	if base == "" {
		return nexterr.New("dyna git land-ticket"+repoArg(repo)+" --base <基线提交> --ticket <NN-slug> -m <说明>",
			"缺少 --base：必须指定目标基线提交")
	}
	if !validTicketID(ticket) {
		return nexterr.New("dyna git land-ticket"+repoArg(repo)+" --base "+base+" --ticket <NN-slug> -m <说明>",
			"工单标识 %q 不合法：必须为 <NN>-<slug> 格式（如 03-demo-ticket）", ticket)
	}
	if !hasMessage(msgs) {
		return nexterr.New(landTicketRerunCmd(repo, base, ticket),
			"没有提交说明：-m 要给，而且不能是空的")
	}

	// If caller already included a Ticket: line in -m, make sure it does not conflict with --ticket.
	joinedMsg := strings.Join(msgs, "\n\n")
	if existing, ok := ledger.TicketOf(joinedMsg); ok && existing != ticket {
		return nexterr.New(landTicketRerunCmd(repo, base, ticket),
			"提交说明里的 Ticket: %s 与 --ticket %s 不一致", existing, ticket)
	}

	rawBase, err := gitrun.Run(repo, "rev-parse", "--verify", base+"^{commit}")
	if err != nil {
		return nexterr.New(landTicketRerunCmd(repo, "<有效基线提交>", ticket),
			"基线提交 %q 无效或不存在：%v", base, err)
	}
	baseSHA := strings.TrimSpace(rawBase)

	rerun := landTicketRerunCmd(repo, base, ticket)

	if merging(repo) {
		left := unmerged(repo)
		if len(left) > 0 {
			if marked := withConflictMarkers(repo, left); len(marked) > 0 {
				return nexterr.New(rerun+"（先解决冲突标记后再重跑）",
					"合并基线 %s 仍有未解决的冲突标记，已保留冲突现场，文件：%s", base, strings.Join(marked, "、"))
			}
			// Conflict markers removed by user; stage resolved files to finish the merge.
			if _, err := gitrun.Run(repo, "add", "-A"); err != nil {
				return err
			}
			if still := unmerged(repo); len(still) > 0 {
				return nexterr.New(rerun+"（先解决这些文件里的冲突后再重跑）",
					"合并基线 %s 仍有未解决的冲突，已保留冲突现场，文件：%s", base, strings.Join(still, "、"))
			}
		}
		if _, err := gitrun.Run(repo, "commit", "--no-edit", "-q"); err != nil {
			return err
		}
	} else {
		// Commit any dirty working-tree changes first so merge will not fail on local edits.
		status, err := gitrun.Run(repo, "status", "--porcelain")
		if err != nil {
			return err
		}
		if strings.TrimSpace(status) != "" {
			if _, err := gitrun.Run(repo, "add", "-A"); err != nil {
				return err
			}
			if _, err := gitrun.Run(repo, "commit", "-q", "-m", "wip: save working tree before landing "+ticket); err != nil {
				return err
			}
		}
	}

	// Merge baseSHA if it is not yet an ancestor of HEAD.
	if _, err := gitrun.Run(repo, "merge-base", "--is-ancestor", baseSHA, "HEAD"); err != nil {
		if _, merr := gitrun.Run(repo, "merge", "--no-edit", "-q", baseSHA); merr != nil {
			if left := unmerged(repo); len(left) > 0 {
				return nexterr.New(rerun+"（解决冲突后重跑本命令）",
					"合并基线 %s 有冲突，已保留冲突现场，未做自动解冲突或硬重置，冲突文件：%s", base, strings.Join(left, "、"))
			}
			return merr
		}
	}

	// Soft-reset to baseSHA so all ticket changes become a single staged diff on top of baseSHA.
	if _, err := gitrun.Run(repo, "reset", "--soft", baseSHA); err != nil {
		return err
	}

	staged, err := gitrun.Run(repo, "diff", "--cached", "--name-only")
	if err != nil {
		return err
	}
	if strings.TrimSpace(staged) == "" {
		return nexterr.New(rerun, "相对基线 %s 没有任何改动可提交，没有产生提交", base)
	}

	// Build final commit with Ticket: <NN>-<slug> trailer.
	cargs := []string{"commit", "-q"}
	for _, m := range msgs {
		cargs = append(cargs, "-m", m)
	}
	if _, ok := ledger.TicketOf(joinedMsg); !ok {
		cargs = append(cargs, "-m", "Ticket: "+ticket)
	}
	if _, err := gitrun.Run(repo, cargs...); err != nil {
		return err
	}

	// Verify parent equals baseSHA and ticket-of HEAD matches --ticket.
	parents, err := gitrun.Run(repo, "show", "--no-patch", "--format=%P", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(parents) != baseSHA {
		return fmt.Errorf("校验失败：HEAD 的父提交是 %q，不是基线 %s", strings.TrimSpace(parents), baseSHA)
	}
	fullMsg, err := gitrun.Run(repo, "log", "-1", "--format=%B", "HEAD")
	if err != nil {
		return err
	}
	gotTicket, ok := ledger.TicketOf(fullMsg)
	if !ok || gotTicket != ticket {
		return fmt.Errorf("校验失败：HEAD 的 Ticket 标识是 %q（ok=%v），期望 %s", gotTicket, ok, ticket)
	}

	return printHead(d, repo)
}
