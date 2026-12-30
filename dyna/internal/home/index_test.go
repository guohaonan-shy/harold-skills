package home_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `home index` (new: spec layer follows spec.mjs's `index`, raw and adr follow dreaming's hand-written format
// in skills/productivity/wiki-conventions/SKILL.md, 「项目目录」) and `home adr new` (new).

func docsOf(w world) string { return filepath.Join(w.home, docsRel) }

func TestIndexOfTheSpecLayerIsATableOfSlugAndSummaryKeepingTheTextAround(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/spec/b-spec/b-spec.md", "---\ntype: spec\nsummary: 第二份\nissues: [2]\n---\n# b\n")
	write(t, w.home, docsRel+"/spec/a-spec/a-spec.md", "---\ntype: spec\nsummary: 第一份 | 带竖线\nissues: [1]\n---\n# a\n")
	write(t, w.home, docsRel+"/spec/a-spec/tickets/01-x.md", "# 01\n")
	write(t, w.home, docsRel+"/spec/index.md", "# spec\n> 人写的契约\n\n| 文件 | status | summary |\n|---|---|---|\n| [[old]] | 草稿 | 旧的 |\n\n下面这句人写的话留着。\n")
	r := w.run(w.home, "home", "index", "--project", "example-app", "--layer", "spec").ok(t)
	want := "# spec\n> 人写的契约\n\n| 文件 | summary |\n|---|---|\n| [[a-spec]] | 第一份 \\| 带竖线 |\n| [[b-spec]] | 第二份 |\n\n下面这句人写的话留着。\n"
	if got := readFile(t, docsOf(w)+"/spec/index.md"); got != want {
		t.Fatalf("got:\n%s", got)
	}
	if !strings.Contains(r.out, "spec：2 条") {
		t.Fatal(r.out)
	}
	// again: no change, and it says so
	if r := w.run(w.home, "home", "index", "--project", "example-app", "--layer", "spec").ok(t); !strings.Contains(r.out, "没有变化") {
		t.Fatal(r.out)
	}
}

func TestIndexOfTheAdrLayerHasFileStatusSummary(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/adr/0002-b.md", "---\ntype: adr\nstatus: 生效\nsummary: \"第二条\"\n---\n")
	write(t, w.home, docsRel+"/adr/0001-a.md", "---\ntype: adr\nstatus: 被取代\nsummary: 第一条\n---\n")
	w.run(w.home, "home", "index", "--project", "example-app", "--layer", "adr").ok(t)
	want := "# adr\n> 契约：spec 的归档总结——永久。做了的记 why/how/result，决定不做的记 why-not。取代默认是 section 级，不是整份作废。\n\n" +
		"| 文件 | status | summary |\n|---|---|---|\n| [[0001-a]] | 被取代 | 第一条 |\n| [[0002-b]] | 生效 | 第二条 |\n"
	if got := readFile(t, docsOf(w)+"/adr/index.md"); got != want {
		t.Fatalf("got:\n%s", got)
	}
}

func TestIndexOfTheRawLayerWalksTheBucketsAndHasSourceTypeAndCaptured(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/raw/2026-11-02-b.md", "---\ntype: raw\nsource_type: web\ncaptured: 2026-11-02\nsummary: 乙\n---\n")
	write(t, w.home, docsRel+"/raw/decisions/51.md", "---\ntype: raw\nsource_type: conversation\ncaptured: 2026-10-23\ntitle: 没有 summary 就用 title\n---\n")
	write(t, w.home, docsRel+"/raw/index.md", "# raw\n> 契约：素材\n\n| 文件 | source_type | captured | summary |\n|---|---|---|---|\n| [[stale]] | x | y | z |\n\n> 一段说明\n\n| [[stray]] | x | y | z |\n")
	w.run(w.home, "home", "index", "--project", "example-app", "--layer", "raw").ok(t)
	want := "# raw\n> 契约：素材\n\n| 文件 | source_type | captured | summary |\n|---|---|---|---|\n" +
		"| [[51]] | conversation | 2026-10-23 | 没有 summary 就用 title |\n| [[2026-11-02-b]] | web | 2026-11-02 | 乙 |\n\n> 一段说明\n\n"
	if got := readFile(t, docsOf(w)+"/raw/index.md"); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestIndexKeepsAnIssueNumberOrTagInATitleThatIsNotAComment(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/raw/decisions/601.md", "---\ntype: raw\nsource_type: conversation\ncaptured: 2026-12-01\ntitle: 决定记录 —— #601 triage 与 todo 会话\n---\n")
	write(t, w.home, docsRel+"/raw/decisions/602.md", "---\ntype: raw\nsource_type: conversation\ncaptured: 2026-12-02\ntitle: \"决定记录 —— #602 加引号\"\n---\n")
	write(t, w.home, docsRel+"/raw/decisions/769.md", "---\ntype: raw\nsource_type: conversation\ncaptured: 2026-12-03\ntitle: #769 线上可观测性\n---\n")
	write(t, w.home, docsRel+"/raw/decisions/770.md", "---\ntype: raw\nsource_type: conversation\ncaptured: 2026-12-04\nsummary: 1200×630 的 #og，渲成两张   # 真注释\n---\n")
	w.run(w.home, "home", "index", "--project", "example-app", "--layer", "raw").ok(t)
	got := readFile(t, docsOf(w)+"/raw/index.md")
	for _, row := range []string{
		"| [[601]] | conversation | 2026-12-01 | 决定记录 —— #601 triage 与 todo 会话 |",
		"| [[602]] | conversation | 2026-12-02 | 决定记录 —— #602 加引号 |",
		"| [[769]] | conversation | 2026-12-03 | #769 线上可观测性 |",
		"| [[770]] | conversation | 2026-12-04 | 1200×630 的 #og，渲成两张 |",
	} {
		if !strings.Contains(got, row+"\n") {
			t.Errorf("missing row %q in:\n%s", row, got)
		}
	}
}

func TestIndexWithNoLayerDoesTheLayersThatExistAndSkipsTheRest(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/adr/0001-a.md", "---\nstatus: 生效\nsummary: 一\n---\n")
	r := w.run(w.home, "home", "index", "--project", "example-app").ok(t)
	if !strings.Contains(r.out, "spec：没有 docs/spec/，跳过") || !strings.Contains(r.out, "raw：没有 docs/raw/，跳过") || !strings.Contains(r.out, "adr：1 条") {
		t.Fatal(r.out)
	}
	if _, err := os.Stat(docsOf(w) + "/spec/index.md"); err == nil {
		t.Fatal("wrote an index for a layer that is not there")
	}
	if r := w.run(w.home, "home", "index", "--project", "example-app", "--layer", "design"); r.code == 0 || !strings.Contains(r.err, "没有生成的索引") {
		t.Fatal(r)
	}
}

func TestIndexOfAProjectThatIsNotConnectedSaysSo(t *testing.T) {
	w := newWorld(t, opts{origin: "git@github.com:acme/unregistered.git"})
	if r := w.run(w.code, "home", "index"); r.code == 0 || !strings.Contains(r.err, "/idea-loop:setup") {
		t.Fatal(r)
	}
}

func TestADRNewGivesTheNextFourDigitNumber(t *testing.T) { // acceptance: with 0001 and 0003 there, 0004
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/adr/0001-first.md", "x\n")
	write(t, w.home, docsRel+"/adr/0003-third.md", "x\n")
	write(t, w.home, docsRel+"/adr/index.md", "# adr\n")
	r := w.run(w.home, "home", "adr", "new", "--project", "example-app", "dyna-home").ok(t)
	if r.out != "0004-dyna-home.md\n" {
		t.Fatal(r.out)
	}
	// from a session in the code repository, with no --project, and a name that already ends in .md
	if r := w.run(w.code, "home", "adr", "new", "x.md").ok(t); r.out != "0004-x.md\n" {
		t.Fatal(r.out)
	}
	// the number is never handed back: the highest goes up, a gap stays a gap
	write(t, w.home, docsRel+"/adr/0004-dyna-home.md", "x\n")
	if r := w.run(w.code, "home", "adr", "new", "next").ok(t); r.out != "0005-next.md\n" {
		t.Fatal(r.out)
	}
}

func TestADRNewOfAnEmptyOrMissingAdrDirectoryIsNumberOne(t *testing.T) {
	w := moved(t, opts{})
	if r := w.run(w.home, "home", "adr", "new", "--project", "example-app", "first").ok(t); r.out != "0001-first.md\n" {
		t.Fatal(r.out)
	}
}

func TestADRNewRefusesNamesThatAreNotAName(t *testing.T) {
	w := moved(t, opts{})
	for _, bad := range []string{"", "a/b", "has space", ".hidden", "0007-already-numbered"} {
		if r := w.run(w.home, "home", "adr", "new", "--project", "example-app", bad); r.code == 0 || r.out != "" {
			t.Errorf("%q: %+v", bad, r)
		}
	}
}

func TestIndexOfTheDomainReferenceAndRecordsLayersWalksSubdirectoriesKeepsHandWrittenTextAndIsStable(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/domain/scoring.md", "---\ntype: domain\nsummary: 打分规则\n---\n")
	write(t, w.home, docsRel+"/domain/agent/loop.md", "---\ntype: domain\ntitle: 没有 summary 就用 title\n---\n")
	write(t, w.home, docsRel+"/domain/agent/a-first.md", "---\ntype: domain\nsummary: 子目录里的 | 带竖线\n---\n")
	write(t, w.home, docsRel+"/domain/.hidden/secret.md", "---\nsummary: 隐藏目录不收\n---\n")
	write(t, w.home, docsRel+"/reference/manual.md", "---\ntype: reference\nsummary: 手册\n---\n")
	write(t, w.home, docsRel+"/reference/design/tokens.md", "---\ntype: reference\n---\n")
	write(t, w.home, docsRel+"/reference/design/shot.png", "png")
	write(t, w.home, docsRel+"/reference/design/page.html", "<html></html>")
	write(t, w.home, docsRel+"/records/retro-candidates/b.md", "---\ntype: record\nsummary: 候选乙\n---\n")
	write(t, w.home, docsRel+"/records/out-of-scope/a.md", "---\ntype: record\nsummary: 不做甲\n---\n")
	records := "# records\n> 人写的契约\n\n| 目录 | 收什么 | 谁写 | 谁读 |\n|---|---|---|---|\n| `out-of-scope/` | 不做清单 | 会话 | triage |\n\n一段人写的说明。\n"
	write(t, w.home, docsRel+"/records/index.md", records)

	r := w.run(w.home, "home", "index", "--project", "example-app").ok(t)
	for _, l := range []string{"domain：3 条", "reference：2 条", "records：2 条"} {
		if !strings.Contains(r.out, l) {
			t.Errorf("missing %q in:\n%s", l, r.out)
		}
	}
	wantDomain := "# domain\n> 契约：领域知识——业务机制、规则、数据结论，跨特性、长期有效。\n\n| 文件 | summary |\n|---|---|\n" +
		"| [[a-first]] | 子目录里的 \\| 带竖线 |\n| [[loop]] | 没有 summary 就用 title |\n| [[scoring]] | 打分规则 |\n"
	if got := readFile(t, docsOf(w)+"/domain/index.md"); got != wantDomain {
		t.Errorf("domain got:\n%q\nwant:\n%q", got, wantDomain)
	}
	wantReference := "# reference\n> 契约：常驻手册——随时查询的约定、工作流定义与参考资料。\n\n| 文件 | summary |\n|---|---|\n" +
		"| [[tokens]] |  |\n| [[manual]] | 手册 |\n"
	if got := readFile(t, docsOf(w)+"/reference/index.md"); got != wantReference {
		t.Errorf("reference got:\n%q\nwant:\n%q", got, wantReference)
	}
	wantRecords := records + "\n| 文件 | summary |\n|---|---|\n| [[a]] | 不做甲 |\n| [[b]] | 候选乙 |\n"
	if got := readFile(t, docsOf(w)+"/records/index.md"); got != wantRecords {
		t.Errorf("records got:\n%q\nwant:\n%q", got, wantRecords)
	}

	r = w.run(w.home, "home", "index", "--project", "example-app").ok(t)
	for _, l := range []string{"domain：3 条，索引没有变化", "reference：2 条，索引没有变化", "records：2 条，索引没有变化"} {
		if !strings.Contains(r.out, l) {
			t.Errorf("second run: missing %q in:\n%s", l, r.out)
		}
	}
}

func TestIndexSkipsALayerWithNothingToIndexAndNoIndexButEmptiesOneThatHasAnIndex(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/domain/.gitkeep", "")
	write(t, w.home, docsRel+"/spec/index.md", "# spec\n> 契约\n\n| 文件 | summary |\n|---|---|\n| [[gone]] | 已删的 spec |\n")
	r := w.run(w.home, "home", "index", "--project", "example-app").ok(t)
	if !strings.Contains(r.out, "domain：0 条，跳过") {
		t.Fatal(r.out)
	}
	if _, err := os.Stat(docsOf(w) + "/domain/index.md"); err == nil {
		t.Fatal("wrote an index for a placeholder directory")
	}
	if got, want := readFile(t, docsOf(w)+"/spec/index.md"), "# spec\n> 契约\n\n| 文件 | summary |\n|---|---|\n"; got != want {
		t.Fatalf("spec got:\n%q", got)
	}
}

func TestIndexTakesEachNewLayerAloneAndNamesAllSixWhenALayerIsUnknown(t *testing.T) {
	w := moved(t, opts{})
	for _, layer := range []string{"domain", "reference", "records"} {
		write(t, w.home, docsRel+"/"+layer+"/sub/x.md", "---\nsummary: 一份\n---\n")
		r := w.run(w.home, "home", "index", "--project", "example-app", "--layer", layer).ok(t)
		if !strings.Contains(r.out, layer+"：1 条，已写入") || strings.Count(r.out, "\n") != 1 {
			t.Errorf("--layer %s: %q", layer, r.out)
		}
	}
	r := w.run(w.home, "home", "index", "--project", "example-app", "--layer", "design")
	if r.code == 0 || !strings.Contains(r.err, "spec / adr / raw / domain / reference / records") {
		t.Fatal(r)
	}
	help := w.run(w.home, "home", "index", "--help").ok(t)
	if !strings.Contains(help.out, "spec | adr | raw | domain | reference | records") || !strings.Contains(help.out, "spec、adr、raw、domain、reference、records 六层") {
		t.Fatal(help.out)
	}
}

func TestIndexRefusesConflictMarkersInExistingIndex(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/raw/sample.md", "---\ntype: raw\nsource_type: note\ncaptured: 2026-12-30\nsummary: sample\n---\n")
	rawIdx := docsRel + "/raw/index.md"
	content := "# raw\n> 契约\n\n| 文件 | source_type | captured | summary |\n|---|---|---|---|\n| [[sample]] | note | 2026-12-30 | sample |\n<<<<<<< HEAD\n=======\n>>>>>>> main\n"
	write(t, w.home, rawIdx, content)
	r := w.run(w.home, "home", "index", "--project", "example-app", "--layer", "raw")
	if r.code == 0 {
		t.Fatalf("expected non-zero exit, got: %+v", r)
	}
	for _, want := range []string{filepath.Join(w.home, rawIdx), "7、8、9", "冲突标记"} {
		if !strings.Contains(r.err, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.err)
		}
	}
	if got := readFile(t, filepath.Join(w.home, rawIdx)); got != content {
		t.Fatalf("index modified on refusal:\n%s", got)
	}
}
