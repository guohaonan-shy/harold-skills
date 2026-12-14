package dreaming_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/dreaming"
)

// The seam is the command line:
// feed `dreaming table submit` a proposal table, read back the exit code and what it prints.
// All objects below are invented (a fictional "checkout" product).

type outcome struct {
	stdout, stderr string
	code           int
}

func (o outcome) out() string { return o.stdout + o.stderr }

func dyna(args ...string) outcome {
	var out, errb bytes.Buffer
	code := app.Run(args, app.IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb, Env: func(string) string { return "" }})
	return outcome{out.String(), errb.String(), code}
}

func write(t *testing.T, md string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "proposal.md")
	if err := os.WriteFile(file, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// run checks md as `table submit` does.
func run(t *testing.T, md string, flags ...string) outcome {
	t.Helper()
	return dyna(append([]string{"dreaming", "table", "submit", write(t, md)}, flags...)...)
}

const (
	head = "| 对象 | 发现 | 证据 | 建议处置 | 选项 |\n|---|---|---|---|---|"
	opts = "批 / 不批 / 改成…"
)

type rowT []string

// section is `## <row type>` then the shared header and the given rows (each of 5 cells).
func section(typ string, rows ...rowT) string {
	var lines []string
	for _, r := range rows {
		lines = append(lines, "| "+strings.Join(r, " | ")+" |")
	}
	return fmt.Sprintf("## %s\n\n%s\n%s\n", typ, head, strings.Join(lines, "\n"))
}

// rows holds one valid row per row type; tests bend a single cell of a single section.
var rows = map[string]rowT{
	"文档":       {"docs/spec/cart-promo/cart-promo.md", "自称 在飞；代码物已在树上", "src/cart/promo.ts", "写 ADR 删 spec", opts},
	"retro 候选": {"候选：下单前先核对自动填好的字段（落点 `idea-loop:seo-outreach`）", "出现 3 次（harold-skills#108、#112、#115）；无已推翻；无反例", "#108：「留在候选吧。」；决定记录：[[108]]", "开 issue：改 skill", opts},
	"记忆":       {"memory/acme-shop-launch-batch.md", "只讲 acme-shop 的上线批次，别的项目用不到", "正文第一句「On acme-shop」；frontmatter originSessionId 的工作目录是 acme-shop", "挪进项目", opts},
}

var types = []string{"文档", "retro 候选", "记忆"}

// sample is a table with every row type; over replaces the rows of a type (an empty slice drops them).
func sample(over map[string][]rowT) string {
	var secs []string
	for _, typ := range types {
		r, ok := over[typ]
		if !ok {
			r = []rowT{rows[typ]}
		}
		secs = append(secs, section(typ, r...))
	}
	return "# 提议表 2026-10-19\n\n" + strings.Join(secs, "\n")
}

func with(typ string, i int, cell string) []rowT {
	r := append(rowT(nil), rows[typ]...)
	r[i] = cell
	return []rowT{r}
}

func withDisposition(typ, d string) []rowT { return with(typ, 3, d) }
func withEvidence(typ, e string) []rowT    { return with(typ, 2, e) }

func over(typ string, r []rowT) map[string][]rowT { return map[string][]rowT{typ: r} }

func mustMatch(t *testing.T, re, s string) {
	t.Helper()
	if !regexp.MustCompile(re).MatchString(s) {
		t.Fatalf("%q does not match %q", s, re)
	}
}

func mustNotMatch(t *testing.T, re, s string) {
	t.Helper()
	if regexp.MustCompile(re).MatchString(s) {
		t.Fatalf("%q matches %q", s, re)
	}
}

func code(t *testing.T, want int, o outcome) {
	t.Helper()
	if o.code != want {
		t.Fatalf("exit %d, want %d:\n%s", o.code, want, o.out())
	}
}

func TestAWellFormedProposalTableEveryRowTypePresentExitsZero(t *testing.T) {
	code(t, 0, run(t, sample(nil)))
}

func TestADesignSectionIsOutsideTheClosedSet(t *testing.T) {
	for _, typ := range []string{"档案对象", "档案状态", "初扫页面", "候选", "DESIGN.md 条目", "漏归档", "暂缓设计", "缺陷"} {
		r := run(t, sample(nil)+"\n"+section(typ, rowT{"x", "y", "z", "开 issue", opts}))
		code(t, 2, r)
		mustMatch(t, `「`+regexp.QuoteMeta(typ)+`」不在闭集里`, r.out())
	}
}

func TestASectionThatIsNotAKnownRowTypeFailsAndIsNamed(t *testing.T) {
	r := run(t, sample(nil)+"\n"+section("随便写点什么", rowT{"x", "y", "z", "驳回", opts}))
	code(t, 2, r)
	mustMatch(t, `随便写点什么`, r.out())
	mustMatch(t, `行类型`, r.out())
}

func TestADispositionOutsideTheRowTypesClosedSetFailsAndNamesTheSectionTheCellAndTheLegalSet(t *testing.T) {
	r := run(t, sample(over("文档", withDisposition("文档", "顺手重构一下"))))
	code(t, 2, r)
	mustMatch(t, `文档`, r.out())
	mustMatch(t, `顺手重构一下`, r.out())
	mustMatch(t, `写 ADR 删 spec`, r.out()) // the legal set is listed, so the human can fix the cell
}

func TestADispositionThatIsLegalForAnotherRowTypeIsStillWrongHere(t *testing.T) {
	// 「毕业」 is a legal memory disposition, not a legal document one.
	code(t, 2, run(t, sample(over("文档", withDisposition("文档", "毕业")))))
}

func TestANoteInParenthesesAfterALegalDispositionIsAllowed(t *testing.T) {
	code(t, 0, run(t, sample(over("文档", withDisposition("文档", "订正（路径改名）")))))
}

func referenceFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join("..", "..", "..", "idea-loop", "skills", "productivity", "dreaming", "references", "proposal-table.md")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Skip("the reference is not there: " + err.Error())
	}
	return string(b)
}

func refSample(t *testing.T) string {
	m := regexp.MustCompile("(?s)```markdown\n(# 提议表.*?)\n```").FindStringSubmatch(referenceFile(t))
	if m == nil {
		t.Fatal("the reference carries no ```markdown sample table")
	}
	return m[1]
}

func TestTheSampleTablePrintedInTheDreamingReferenceIsItselfValid(t *testing.T) {
	code(t, 0, run(t, refSample(t)))
}

func TestEveryRowTypeAndDispositionTheReferenceListsIsOneTheCheckAcceptsAndNothingMore(t *testing.T) {
	ref := referenceFile(t)
	trail := regexp.MustCompile(`（.*$`)
	for _, typ := range dreaming.RowTypes {
		var line string
		for _, l := range strings.Split(ref, "\n") {
			if strings.HasPrefix(l, "| `"+typ.Name+"`") {
				line = l
				break
			}
		}
		if line == "" {
			t.Fatalf("the reference has no row for the %s row type", typ.Name)
		}
		var listed []string
		for _, d := range strings.Split(strings.Split(line, "|")[3], "·") {
			listed = append(listed, trail.ReplaceAllString(strings.TrimSpace(d), ""))
		}
		var want []string
		for _, d := range typ.Dispositions {
			want = append(want, trail.ReplaceAllString(d, ""))
		}
		if strings.Join(listed, "\x00") != strings.Join(want, "\x00") {
			t.Errorf("%s dispositions drifted: %v vs %v", typ.Name, listed, want)
		}
	}
}

func TestARetroCandidateRowWithALegalDispositionPassesAllFourOfThem(t *testing.T) {
	for _, d := range []string{"开 issue：机械检查", "开 issue：改 skill", "留在池里", "驳回", "驳回（理由已写在候选文件里）"} {
		code(t, 0, run(t, sample(over("retro 候选", withDisposition("retro 候选", d)))))
	}
}

func TestARetroCandidateRowProposingImproveSkillIsOutsideTheClosedSet(t *testing.T) {
	r := run(t, sample(over("retro 候选", withDisposition("retro 候选", "改进 skill"))))
	code(t, 2, r)
	mustMatch(t, `retro 候选`, r.out())
	mustMatch(t, `「改进 skill」`, r.out())
	mustMatch(t, `开 issue：机械检查 / 开 issue：改 skill / 留在池里 / 驳回`, r.out())
}

func TestARetroCandidateRowWithAnEmptyEvidenceCellFails(t *testing.T) {
	r := run(t, sample(over("retro 候选", withEvidence("retro 候选", ""))))
	code(t, 2, r)
	mustMatch(t, `retro 候选`, r.out())
	mustMatch(t, `证据`, r.out())
}

func emptySections(placeholder string) string {
	var secs []string
	for _, typ := range types {
		secs = append(secs, fmt.Sprintf("## %s\n\n%s\n", typ, placeholder))
	}
	return strings.Join(secs, "\n")
}

func parsed(t *testing.T, o outcome) (res struct {
	Valid  bool
	Empty  bool
	Errors []string
	Counts map[string]int
}) {
	t.Helper()
	if err := json.Unmarshal([]byte(o.stdout), &res); err != nil {
		t.Fatalf("%v: %s", err, o.out())
	}
	return res
}

func TestATableWithNoRowsAnywhereIsEmptyValidAndReportedAsEmpty(t *testing.T) {
	for _, body := range []string{head, "无"} {
		r := run(t, "# 提议表 2026-10-19\n\n"+emptySections(body), "--json")
		code(t, 0, r)
		if !parsed(t, r).Empty {
			t.Fatal(r.out())
		}
	}
	text := run(t, "# 提议表 2026-10-19\n\n"+emptySections("无"))
	mustMatch(t, `空表`, text.out())
}

func TestATableWithEvenOneRowIsNotEmpty(t *testing.T) {
	r := run(t, sample(map[string][]rowT{"retro 候选": nil, "记忆": nil}), "--json")
	code(t, 0, r)
	p := parsed(t, r)
	if p.Empty || p.Counts["文档"] != 1 {
		t.Fatal(r.out())
	}
}

func TestANoteInsideASectionDoesNotMakeAnEmptyTableNonEmpty(t *testing.T) {
	inside := "# 提议表\n\n" + strings.Replace(emptySections("无"), "## 文档\n\n无", "## 文档\n\n无\n还有两份没看完", 1)
	r := run(t, inside, "--json")
	code(t, 0, r)
	if !parsed(t, r).Empty {
		t.Fatal(r.out())
	}
}

func TestAFileWithNoSectionsAtAllIsNotAnEmptyTable(t *testing.T) {
	r := run(t, "# 提议表 2026-10-19\n\n本周没什么事。\n")
	code(t, 2, r)
	mustMatch(t, `一节都没有|没有任何`, r.out())
}

func TestTheSameSectionTwiceIsAnErrorNotASecondChance(t *testing.T) {
	r := run(t, sample(nil)+"\n"+section("文档", rows["文档"]))
	code(t, 2, r)
	mustMatch(t, `重复`, r.out())
}

func TestARowWithAnEmptyCellOrTheWrongNumberOfCellsFails(t *testing.T) {
	blank := with("文档", 2, "")
	code(t, 2, run(t, sample(over("文档", blank))))
	code(t, 2, run(t, sample(over("文档", []rowT{rows["文档"][:4]}))))
}

// ---------- 开头的说明行：上一张还没处理 ----------

const previousLine = "上一次（2026-10-12）的提议表还没处理"

func withOpening(md string, lines ...string) string {
	i := strings.Index(md, "\n")
	return md[:i+1] + "\n" + strings.Join(lines, "\n\n") + "\n" + md[i+1:]
}

func TestOpeningLinesUnderTheTitleDoNotMakeTheTableInvalid(t *testing.T) {
	r := run(t, withOpening(sample(nil), previousLine), "--json")
	code(t, 0, r)
	base := parsed(t, run(t, sample(nil), "--json"))
	got := parsed(t, r)
	if fmt.Sprint(got.Counts) != fmt.Sprint(base.Counts) {
		t.Fatal(got.Counts, base.Counts)
	}
}

func TestOpeningLinesAreNotRowsAnOtherwiseEmptyTableStaysEmpty(t *testing.T) {
	r := run(t, withOpening("# 提议表 2026-10-19\n\n"+emptySections("无"), previousLine), "--json")
	code(t, 0, r)
	if !parsed(t, r).Empty {
		t.Fatal(r.out())
	}
}

// ---------- 记忆：设备上那一份记忆的整理行 ----------

var memoryDispositions = []string{"挪进项目", "合并", "订正", "毕业", "删除", "缩短索引行", "机械化", "待起名"}

func memoryRow(object, disposition string) rowT {
	return rowT{object, "两条规矩对同一情形给出相反的做法", "feedback-a.md 第 3 行；feedback-b.md 第 5 行", disposition, opts}
}

func memoryTable(rs ...rowT) string { return "# 提议表 2026-10-19\n\n" + section("记忆", rs...) }

func TestEveryLegalMemoryDispositionPassesANoteAfterItIsFine(t *testing.T) {
	for _, d := range append(append([]string{}, memoryDispositions...), "挪进项目（acme-shop）", "机械化（acme-shop）", "待起名（acme-shop）") {
		code(t, 0, run(t, memoryTable(memoryRow("memory/a.md", d))))
	}
}

func TestAMemoryRowProposingArchiveIsOutsideTheClosedSet(t *testing.T) {
	r := run(t, memoryTable(memoryRow("memory/a.md", "归档")))
	code(t, 2, r)
	mustMatch(t, `记忆`, r.out())
	mustMatch(t, `「归档」`, r.out())
	mustMatch(t, `挪进项目 / 合并 / 订正 / 毕业 / 删除 / 缩短索引行 / 机械化 / 待起名`, r.out())
}

func TestADispositionOfAnotherRowTypeDoesNotCarryOverToMemory(t *testing.T) {
	for _, d := range []string{"转设计法候选", "驳回", "写 ADR 删 spec"} {
		code(t, 2, run(t, memoryTable(memoryRow("memory/a.md", d))))
	}
}

// ---------- the command's own seams ----------

func TestSubmitWithNoFileOrAFileThatIsNotThereIsAUsageError(t *testing.T) {
	code(t, 1, dyna("dreaming", "table", "submit"))
	code(t, 1, dyna("dreaming", "table", "submit", filepath.Join(t.TempDir(), "nope.md")))
}

// ---------- no row is put to a human: the closed set has no ask disposition and there is no split ----------

func TestTheAskDispositionsAreOutsideTheClosedSetAndTheRowIsNamed(t *testing.T) {
	for _, c := range []struct {
		typ, disposition, legal string
		table                   func(d string) string
	}{
		{"文档", "问人", "写 ADR 未采纳删 spec", func(d string) string {
			return "# 提议表 2026-10-19\n\n" + section("文档", rowT{"docs/guide/checkout.md", "两份文档说法相反", "x", d, opts})
		}},
		{"记忆", "问人", "合并", func(d string) string {
			return memoryTable(memoryRow("memory/feedback-a.md", d))
		}},
	} {
		r := run(t, c.table(c.disposition))
		code(t, 2, r)
		mustMatch(t, c.typ, r.out())
		mustMatch(t, `第 \d+ 行`, r.out()) // the row is named by its line
		mustMatch(t, "「"+c.disposition+"」", r.out())
		code(t, 0, run(t, c.table(c.legal)))
	}
}

func TestSplitIsNotInTheCommandTree(t *testing.T) {
	file := write(t, sample(nil))
	r := dyna("dreaming", "table", "split", file)
	if r.code == 0 {
		t.Fatal("split still runs:\n" + r.out())
	}
	mustNotMatch(t, `(?m)^# 提议表`, r.out())
	mustNotMatch(t, `无问人的行|行问人`, r.out())
}

func TestADocRowAcceptsAblationNominationAndSkillLintAlarm(t *testing.T) {
	tbl := "# 提议表 2026-12-08\n\n" + section("文档",
		rowT{"AGENTS.md", "skill-lint 报超 8 KB 上限", "dyna spec skill-lint 输出：AGENTS.md 体积 9420 字节（9.2 KB），上限 8192 字节（8 KB）", "报警（开 backlog issue）", "维持现状"},
		rowT{"skills/design/uiux-design/references/design/", "参考目录总体积 102 KB（超 50 KB 静态阈值）", "目录共 6 份文件合计 104,500 字节；建议按需手跑 dyna eval ablate", "提名消融", "留在原地"},
	)
	code(t, 0, run(t, tbl))
}

func TestAHealthSectionTakesItsFourDispositionsAndNamesAnyOther(t *testing.T) {
	for _, d := range []string{"开 issue：健康度", "提名消融", "提醒换代", "仅记录"} {
		tbl := sample(nil) + "\n" + section("健康度", rowT{"dyna 子命令 issues set", "7 天报错率 27%", "调用 15 次，报错 4 次", d, "仅记录"})
		code(t, 0, run(t, tbl))
	}
	r := run(t, sample(nil)+"\n"+section("健康度", rowT{"30 天零读取的 reference（1 份）", "一次没读过", "skills/x/references/b.md", "自动删文件", "提名消融"}))
	code(t, 2, r)
	mustMatch(t, `「健康度」第 \d+ 行的建议处置「自动删文件」不在这一类的闭集里`, r.out())
	mustMatch(t, `开 issue：健康度 / 提名消融 / 提醒换代 / 仅记录`, r.out())
}
