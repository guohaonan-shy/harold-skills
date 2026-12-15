package issues

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// ---------- repro: does the evidence comment show a command that was run, with its output ----------

// reproMissing is what a failed check says, and the next step. Whether the command really reproduces the bug
// (not an injected fault, not a read of the code) is left to the session, judged by the verify skill.
const reproMissing = "没有跑过的命令和输出（一个代码块，至少两行：命令加原样输出）；「读代码核对」「未做」不算复现。" +
	"下一步：照 idea-loop:verify 自己复现，把跑的命令和输出贴进评论"

// HasRunOutput says whether text holds a fenced code block (``` or ~~~) with at least two non-empty lines: a
// command and what it printed. Inline code does not count.
func HasRunOutput(text string) bool {
	fence, lines := "", 0
	for _, raw := range strings.Split(text, "\n") {
		l := strings.TrimSpace(raw)
		if fence == "" {
			if strings.HasPrefix(l, "```") || strings.HasPrefix(l, "~~~") {
				fence, lines = l[:3], 0
			}
			continue
		}
		if strings.HasPrefix(l, fence) && strings.Trim(l, fence[:1]) == "" {
			if lines >= 2 {
				return true
			}
			fence = ""
			continue
		}
		if l != "" {
			lines++
		}
	}
	return fence != "" && lines >= 2
}

func reproCommand(d Deps) *cobra.Command {
	c := leaf("repro <docs> <n> | --file <评论文件>", "核 #n 上 idea-loop 写的评论（或一份还没贴的评论文件）里有没有跑过的命令和原样输出；没有就退出 1", registry.CallerSession,
		"dyna issues read <docs> <n>", func(cmd *cobra.Command, args []string) error {
			if file, _ := cmd.Flags().GetString("file"); file != "" {
				b, err := os.ReadFile(file)
				if err != nil {
					return fmt.Errorf("读不到评论文件「%s」", file)
				}
				if !HasRunOutput(string(b)) {
					return nexterr.Plain("%s：%s", file, reproMissing)
				}
				fmt.Fprintf(d.out(), "%s：有跑过的命令和输出\n", file)
				return nil
			}
			s, err := d.open(cmd, "repro", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return fmt.Errorf("usage: dyna issues repro <docs> <issue 号> | --file <评论文件>")
			}
			if s.linear {
				r, err := linearRef(args[1], "issue")
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				comments, err := lc.Comments(r.Key)
				if err != nil {
					return err
				}
				for _, c := range comments {
					if IsIdeaLoopComment(c.Body) && HasRunOutput(c.Body) {
						s.println(fmt.Sprintf("%s：%s 的评论里有跑过的命令和输出", r.Key, c.CreatedAt))
						return nil
					}
				}
				return nexterr.Plain("%s：idea-loop 写的评论里%s", r.Key, reproMissing)
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			r, err := ReadView(s.gh, n)
			if err != nil {
				return err
			}
			for _, c := range r.Comments {
				if IsIdeaLoopComment(c.Body) && HasRunOutput(c.Body) {
					s.println(fmt.Sprintf("#%d：%s 的评论里有跑过的命令和输出", n, c.CreatedAt))
					return nil
				}
			}
			return nexterr.Plain("#%d：idea-loop 写的评论里%s", n, reproMissing)
		})
	c.Flags().String("file", "", "查一份还没贴出去的评论文件，不读 issue")
	return c
}
