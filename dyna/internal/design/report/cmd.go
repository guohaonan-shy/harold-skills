package report

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/intent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/jsx"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

const usage = "usage: dyna design report --intent <intent.md> --canvas <canvas-dir> [--scores <scores.json>] [--viewport <name>=<W>x<H>]... [--title <text>] (--questions <questions.json> | --judge <critic.json> [--thoughts <thoughts.md>] [--diff <canvas-diff.json>] [--dissatisfied <marks.json>] [--self-check <self-check.json>]) --out <dir>"

const prefix = "design-review-page: "

// Command is `design report`: the design session builds the one page the human sees with it, as a directory that is
// published as it is. Exit 0 = the directory is written and the short text for the conversation is printed; 2 = an
// input cannot make a sound page (every problem is named); 1 = called wrong, or an input file cannot be read.
func Command() *cobra.Command {
	c := &cobra.Command{
		Use:           "report --intent <intent.md> --canvas <canvas-dir> (--questions <questions.json> | --judge <critic.json>) --out <dir>",
		Short:         "把设计会话的一轮拼成人看的那一页（最新一版画布、本轮要人定的、当前意图），连同最新一版及其素材写进一个可直接发布成 Artifact 多文件的目录；--questions 是阶段一（问题与候选参考），--judge 是阶段二（评委意见、思路评估、块级变化）；打印给对话用的摘要。输入不对退出 2 并逐条说哪一份、哪一项",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	f := c.Flags()
	f.String("intent", "", "意图文件 intent.md（dyna design intent check 校验过的）；其中的相对图片路径按它所在的目录解析")
	f.String("canvas", "", "画布目录：全部 v<N>.html 和最新一版用到的素材")
	f.String("scores", "", "此前各版的分数 {\"v1\": 6.5, \"v2\": 7}；本轮的分数取评委的，记在最新一版上")
	f.StringArray("viewport", nil, "验收矩阵的一个视口，<名字>=<宽>x<高>，可重复；每个视口一个画框；不给就一个占满宽度的画框")
	f.String("title", "", "页面标题（一般是 spec 的名字）")
	f.String("questions", "", "阶段一：{ questions: [文字], candidates: [{ source, what, image?, block? }] }；image 相对这个文件所在的目录")
	f.String("judge", "", "阶段二：评委的 JSON（dyna design critic round 校验过的）")
	f.String("thoughts", "", "阶段二：这一轮的 thoughts.md：一条一行，<编号> | <人的原话>；评委评估过的思路都要在这里有原话")
	f.String("diff", "", "阶段二：dyna ui measure 在 canvas-diff 模式跑出的 --json 输出（人上次看的那版对最新一版）；不给，页面写没有可比的上一版")
	f.String("dissatisfied", "", "阶段二：人的不满标记 [{ opinion, quote }]，只对 direction 意见")
	f.String("self-check", "", "阶段二：designer 的自检说明 [{ state, anchor, what, why }]；不传，页面不提理由")
	f.String("out", "", "页面目录写到这里：不存在就建；已有的页面目录整个换掉；有别的东西的目录不动，退出 1")
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &nexterr.Exit{Code: 1, Msg: usage} })
	c.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return &nexterr.Exit{Code: 1, Msg: usage}
		}
		return nil
	}
	registry.Mark(c, registry.CallerSession, "dyna design report --intent <intent.md> --canvas <canvas-dir> --judge <critic.json> --out <dir>")
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		flag := func(name string) string { v, _ := cmd.Flags().GetString(name); return v }
		var need []string
		for _, k := range []string{"intent", "canvas", "out"} {
			if flag(k) == "" {
				need = append(need, "--"+k)
			}
		}
		switch {
		case flag("judge") == "" && flag("questions") == "":
			need = append(need, "--judge（阶段二）或 --questions（阶段一）")
		case flag("judge") != "" && flag("questions") != "":
			return &nexterr.Exit{Code: 1, Msg: usage + "\n  --judge 和 --questions 只能给一个：阶段二用前者，阶段一用后者"}
		}
		if len(need) > 0 {
			return &nexterr.Exit{Code: 1, Msg: usage + "\n  missing: " + strings.Join(need, " ")}
		}
		viewports, err := parseViewports(cmd)
		if err != nil {
			return err
		}

		intentFile, err := filepath.Abs(flag("intent"))
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: prefix + err.Error()}
		}
		text, err := os.ReadFile(intentFile)
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: prefix + "cannot read " + flag("intent") + ": " + reason(err)}
		}
		doc, problems := intent.Parse(string(text))
		if len(problems) > 0 {
			return &nexterr.Exit{Code: 2, Msg: prefix + "the intent file is not sound (dyna design intent check):\n  - " + strings.Join(problems, "\n  - ")}
		}
		in := Inputs{Title: flag("title"), Intent: doc, IntentDir: filepath.Dir(intentFile), CanvasDir: flag("canvas"), Viewports: viewports}

		if p := flag("scores"); p != "" {
			if in.Scores, err = readScores(p); err != nil {
				return err
			}
		}
		if p := flag("questions"); p != "" {
			if in.Questions, err = readQuestions(p); err != nil {
				return err
			}
		} else {
			round := &Round{Thoughts: []Thought{}}
			if round.Judge, err = readJSON(flag("judge")); err != nil {
				return err
			}
			if p := flag("diff"); p != "" {
				if round.Diff, err = readJSON(p); err != nil {
					return err
				}
				round.HasDiff = true
			}
			if p := flag("thoughts"); p != "" {
				raw, err := os.ReadFile(p)
				if err != nil {
					return &nexterr.Exit{Code: 1, Msg: prefix + "cannot read " + p + ": " + reason(err)}
				}
				if round.Thoughts, err = ParseThoughts(string(raw)); err != nil {
					return &nexterr.Exit{Code: 2, Msg: prefix + err.Error()}
				}
			}
			if p := flag("dissatisfied"); p != "" {
				if round.Dissatisfied, err = readJSON(p); err != nil {
					return err
				}
				if round.Dissatisfied == nil {
					round.Dissatisfied = "null" // a JSON null is not an array: refused like any other non-array
				}
			}
			if p := flag("self-check"); p != "" {
				if round.SelfCheck, err = readJSON(p); err != nil {
					return err
				}
				round.HasSelfCheck = true
			}
			in.Round = round
		}

		rep, err := Build(in)
		if err != nil {
			return &nexterr.Exit{Code: 2, Msg: prefix + err.Error()}
		}
		if err := Write(flag("out"), rep); err != nil {
			return &nexterr.Exit{Code: 1, Msg: prefix + err.Error()}
		}
		for _, c := range rep.UnmatchedSelfCheck {
			fmt.Fprintf(cmd.ErrOrStderr(), "%sself-check entry %s · %s matches no change on the page, so it is not on the page\n", prefix, c.State, c.Anchor)
		}
		fmt.Fprintln(cmd.OutOrStdout(), rep.Summary)
		fmt.Fprintf(cmd.OutOrStdout(), "页面目录：%s（%d 个文件，index.html 是页面）\n", flag("out"), len(rep.Files))
		return nil
	}
	return c
}

var viewportRe = regexp.MustCompile(`^(.+)=(\d+)x(\d+)$`)

func parseViewports(cmd *cobra.Command) ([]Viewport, error) {
	raw, _ := cmd.Flags().GetStringArray("viewport")
	var out []Viewport
	seen := map[string]bool{}
	for _, s := range raw {
		m := viewportRe.FindStringSubmatch(s)
		if m == nil {
			return nil, &nexterr.Exit{Code: 1, Msg: usage + "\n  --viewport " + s + " 不对：写成 <名字>=<宽>x<高>，例如 手机=390x844"}
		}
		w, _ := strconv.Atoi(m[2])
		h, _ := strconv.Atoi(m[3])
		if w < 1 || h < 1 || seen[m[1]] {
			return nil, &nexterr.Exit{Code: 1, Msg: usage + "\n  --viewport " + s + " 不对：宽高要大于 0，名字不能重复"}
		}
		seen[m[1]] = true
		out = append(out, Viewport{Name: m[1], Width: w, Height: h})
	}
	return out, nil
}

func reason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

func readJSON(path string) (any, error) {
	raw, err := os.ReadFile(path)
	var v any
	if err == nil {
		v, err = jsx.ParseJSON(raw)
	}
	if err != nil {
		return nil, &nexterr.Exit{Code: 1, Msg: prefix + "cannot read " + path + ": " + reason(err)}
	}
	return v, nil
}

func readScores(path string) (map[string]float64, error) {
	v, err := readJSON(path)
	if err != nil {
		return nil, err
	}
	m, ok := asMap(v)
	if !ok {
		return nil, &nexterr.Exit{Code: 2, Msg: prefix + path + " must be an object of version → score, like {\"v1\": 6.5}"}
	}
	out := map[string]float64{}
	for _, k := range m.Keys() {
		f, ok := m.Get(k).(float64)
		if !ok {
			return nil, &nexterr.Exit{Code: 2, Msg: prefix + path + ": the score of " + k + " must be a number"}
		}
		out[k] = f
	}
	return out, nil
}

func readQuestions(path string) (*Questions, error) {
	v, err := readJSON(path)
	if err != nil {
		return nil, err
	}
	bad := func(format string, a ...any) error {
		return &nexterr.Exit{Code: 2, Msg: prefix + path + ": " + fmt.Sprintf(format, a...)}
	}
	if _, ok := asMap(v); !ok {
		return nil, bad("must be an object { questions, candidates }")
	}
	q := &Questions{}
	list, ok := asList(get(v, "questions"))
	if !ok {
		return nil, bad("questions must be an array of text")
	}
	for i, x := range list {
		s, ok := x.(string)
		if !ok {
			return nil, bad("questions[%d] must be text", i)
		}
		q.Questions = append(q.Questions, s)
	}
	cands, ok := asList(get(v, "candidates"))
	if !ok && get(v, "candidates") != nil {
		return nil, bad("candidates must be an array")
	}
	dir := filepath.Dir(path)
	for i, x := range cands {
		m, ok := asMap(x)
		if !ok {
			return nil, bad("candidates[%d] must be an object { source, what, image?, block? }", i)
		}
		text := func(k string) string { s, _ := m.Get(k).(string); return s }
		c := Candidate{Source: text("source"), What: text("what"), Image: text("image"), Block: text("block")}
		if c.Image != "" && !filepath.IsAbs(c.Image) {
			c.Image = filepath.Join(dir, c.Image)
		}
		q.Candidates = append(q.Candidates, c)
	}
	return q, nil
}
