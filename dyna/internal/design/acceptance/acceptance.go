// Package acceptance is `dyna design acceptance`: the UI acceptance before a merge. The reviewer writes its
// result.json (what it found, the advice, what it could not walk); `result` is never the reviewer's to fill: this
// package checks the file's shape and computes `result` from it, so only the three kinds of finding block a merge;
// it also fills `sweep` from the project's sweep record, so the staleness of the design library is counted, not guessed.
package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/sweep"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// The three kinds of finding: each one blocks the merge until the human rules on it.
const (
	KindBroken   = "走不通"
	KindOffTrack = "违背硬红线或明显偏离拍板方向"
	KindArchive  = "归档没过"
)

// Kinds is the closed set of a finding's kind.
var Kinds = []string{KindBroken, KindOffTrack, KindArchive}

// Modes is the closed set of an acceptance's mode.
var Modes = []string{"每轮走查", "归档"}

// order is the key order the file is written back in; every allowed top-level key is here.
var order = []string{"mode", "result", "reason", "reviewed", "findings", "advice", "sweep", "coverage", "draft", "files"}

var coverageKeys = []string{"walked", "unreachable", "human", "notRun"}

// Compute checks v's shape and returns the result it comes to. hasDesign is whether the design has any artifact.
// skipped: no design artifact; fail: a finding; incomplete: no finding but something unreachable or not run;
// pass: none of these. advice, sweep and coverage.human never count. errs lists every wrong thing; with errs the
// result is "".
func Compute(v map[string]any, hasDesign bool) (string, []string) {
	errs := Validate(v)
	if len(errs) > 0 {
		return "", errs
	}
	cov := v["coverage"].(map[string]any)
	switch {
	case !hasDesign:
		return "skipped", nil
	case len(v["findings"].([]any)) > 0:
		return "fail", nil
	case len(cov["unreachable"].([]any)) > 0 || len(cov["notRun"].([]any)) > 0:
		return "incomplete", nil
	default:
		return "pass", nil
	}
}

// Validate lists everything wrong with the shape of an acceptance result (empty when well-formed).
func Validate(v map[string]any) []string {
	var errs []string
	add := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }

	allowed := map[string]bool{}
	for _, k := range order {
		allowed[k] = true
	}
	for _, k := range sortedKeys(v) {
		if !allowed[k] {
			add("%s：不认识的字段（只有 %s）", k, strings.Join(order, "、"))
		}
	}

	if m, ok := v["mode"].(string); !ok || !contains(Modes, m) {
		add("mode：要是 %s 之一", strings.Join(Modes, "、"))
	}
	for _, k := range []string{"reason", "reviewed"} {
		if _, ok := v[k].(string); !ok {
			add("%s：要是字符串", k)
		}
	}
	if d, ok := v["draft"]; ok && d != nil {
		if _, ok := d.(string); !ok {
			add("draft：要是字符串或 null")
		}
	}
	if f, ok := v["files"]; ok {
		if !stringList(f) {
			add("files：要是字符串数组")
		}
	}

	findings, ok := v["findings"].([]any)
	if !ok {
		add("findings：要是数组（只放拦合并的发现；没有写 []）")
	}
	for i, f := range findings {
		o, ok := f.(map[string]any)
		if !ok {
			add("findings[%d]：要是对象", i)
			continue
		}
		if k, _ := o["kind"].(string); !contains(Kinds, k) {
			add("findings[%d].kind：%q 不是 %s 之一（审美意见放 advice）", i, o["kind"], strings.Join(Kinds, "、"))
		}
		if t, _ := o["title"].(string); strings.TrimSpace(t) == "" {
			add("findings[%d].title：要写用户能感到的后果", i)
		}
	}

	advice, ok := v["advice"].([]any)
	if !ok {
		add("advice：要是数组（没有写 []）")
	}
	for i, a := range advice {
		o, ok := a.(map[string]any)
		if !ok {
			add("advice[%d]：要是对象", i)
			continue
		}
		if d, _ := o["detail"].(string); strings.TrimSpace(d) == "" {
			add("advice[%d].detail：要写看到了什么", i)
		}
		for _, k := range []string{"state", "where", "why", "figure"} {
			if x, ok := o[k]; ok {
				if _, ok := x.(string); !ok {
					add("advice[%d].%s：要是字符串", i, k)
				}
			}
		}
	}

	cov, ok := v["coverage"].(map[string]any)
	if !ok {
		add("coverage：要是对象，含 %s", strings.Join(coverageKeys, "、"))
		return errs
	}
	for _, k := range coverageKeys {
		if !stringOrObjectList(cov[k]) {
			add("coverage.%s：要是数组（没有写 []）", k)
		}
	}
	for _, k := range sortedKeys(cov) {
		if !contains(coverageKeys, k) {
			add("coverage.%s：不认识的字段（只有 %s）", k, strings.Join(coverageKeys, "、"))
		}
	}
	return errs
}

// HasDesign is whether <project>/docs/design/tmp/<name>/ holds a design artifact: anything but `research/`
// (reference pages, not a design) and hidden files.
func HasDesign(project, name string) (bool, error) {
	entries, err := os.ReadDir(filepath.Join(project, "docs", "design", "tmp", name))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if e.Name() == "research" || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		return true, nil
	}
	return false, nil
}

// now is the clock the sweep line is counted against; tests replace it.
var now = time.Now

// SweepLine is what goes in `sweep`: "设计库 N 天没清扫" when the project's sweep record says the last finished sweep
// is over two cycles old, nil when it is not or the project was never swept. A record that cannot be read is said,
// not hidden as never swept.
func SweepLine(project string, at time.Time) any {
	r, err := sweep.Load(project)
	if err != nil {
		return fmt.Sprintf("设计库清扫记录读不了（%v）", err)
	}
	if s := r.Stale(at); s != "" {
		return s
	}
	return nil
}

const usage = "用法：dyna design acceptance result <result.json> --project <项目目录> --design <设计名>"

// Command is the `acceptance` group.
func Command() *cobra.Command {
	g := registry.Group("acceptance", "上线前的界面验收：result 校验验收结果文件、算出 result 写回")
	g.AddCommand(resultCommand())
	return g
}

// resultCommand is `design acceptance result <result.json> --project <dir> --design <name>`. Exit 0 = the file is
// well-formed and its `result` is written back (and printed); 2 = the file is not JSON or its shape is wrong
// (every wrong thing is listed, the file is left as it was); 1 = missing arguments or a file that cannot be read.
func resultCommand() *cobra.Command {
	c := &cobra.Command{
		Use:           "result <result.json> --project <项目目录> --design <设计名>",
		Short:         "验收结果：校验 result.json 的形状（findings 每条的 kind 只能是走不通、违背硬红线或明显偏离拍板方向、归档没过；advice、coverage），算出 result 写回：没有设计产物 skipped，findings 不空 fail，coverage 的 unreachable 或 notRun 不空 incomplete，都空 pass；advice、sweep、coverage.human 不参与。sweep 也由它写回：读清扫记录 docs/design/sweep.json，上次跑完距今超过两个周期写「设计库 N 天没清扫」，否则或从没清扫过写 null。形状不对退出 2，逐条说哪里不对，文件不动",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.Flags().String("project", "", "项目目录（设计产物在 docs/design/tmp/<设计名>/）")
	c.Flags().String("design", "", "设计名")
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &nexterr.Exit{Code: 1, Msg: usage} })
	registry.Mark(c, registry.CallerSession, "dyna design acceptance result <result.json> --project <项目目录> --design <设计名>")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		project, _ := cmd.Flags().GetString("project")
		design, _ := cmd.Flags().GetString("design")
		if len(args) != 1 || args[0] == "" || project == "" || design == "" {
			return &nexterr.Exit{Code: 1, Msg: usage}
		}
		file := args[0]
		raw, err := os.ReadFile(file)
		if err != nil {
			reason := err.Error()
			if pe, ok := err.(*os.PathError); ok {
				reason = pe.Err.Error()
			}
			return &nexterr.Exit{Code: 1, Msg: fmt.Sprintf("design acceptance result: cannot read %s: %s", file, reason)}
		}
		out := cmd.OutOrStdout()
		var v map[string]any
		if err := json.Unmarshal(raw, &v); err != nil || v == nil {
			fmt.Fprintf(out, "%s 不是一个 JSON 对象，重写它再跑\n", file)
			return &nexterr.Exit{Code: 2}
		}
		has, err := HasDesign(project, design)
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: fmt.Sprintf("design acceptance result: cannot read the design: %v", err)}
		}
		result, errs := Compute(v, has)
		if len(errs) > 0 {
			fmt.Fprintf(out, "%s 的形状不对，改好再跑（result 不用填，由这条命令算）：\n", file)
			for _, e := range errs {
				fmt.Fprintf(out, "- %s\n", e)
			}
			return &nexterr.Exit{Code: 2}
		}
		v["result"] = result
		v["sweep"] = SweepLine(project, now())
		if err := writeBack(file, v); err != nil {
			return &nexterr.Exit{Code: 1, Msg: fmt.Sprintf("design acceptance result: cannot write %s: %v", file, err)}
		}
		fmt.Fprintf(out, "result: %s（已写回 %s）\n", result, file)
		return nil
	}
	return c
}

// writeBack writes v in the documented key order, through a temporary file renamed into place, so a caller
// waiting on the file never reads half of it.
func writeBack(path string, v map[string]any) error {
	var b bytes.Buffer
	b.WriteString("{\n")
	first := true
	for _, k := range order {
		x, ok := v[k]
		if !ok {
			continue
		}
		val, err := marshal(x)
		if err != nil {
			return err
		}
		key, _ := marshal(k)
		if !first {
			b.WriteString(",\n")
		}
		first = false
		b.WriteString("  " + key + ": " + strings.ReplaceAll(val, "\n", "\n  "))
	}
	b.WriteString("\n}\n")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func marshal(x any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(x); err != nil {
		return "", err
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if x == y {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func stringList(x any) bool {
	xs, ok := x.([]any)
	if !ok {
		return false
	}
	for _, e := range xs {
		if _, ok := e.(string); !ok {
			return false
		}
	}
	return true
}

// stringOrObjectList: coverage entries are state names, or objects for an unreachable state with what was tried.
func stringOrObjectList(x any) bool {
	xs, ok := x.([]any)
	if !ok {
		return false
	}
	for _, e := range xs {
		switch e.(type) {
		case string, map[string]any:
		default:
			return false
		}
	}
	return true
}
