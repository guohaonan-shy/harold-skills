package home_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ported from idea-loop/scripts/memory-check.test.mjs (`home memory check`). All names are invented (a fictional
// "acme-shop" project); every directory is a fresh temporary one.

type memHome struct {
	world
	memory string
}

func newMemHome(t *testing.T) memHome {
	root := realDir(t)
	m := memHome{world: world{root: root, home: filepath.Join(root, "home"), code: root}, memory: filepath.Join(root, "home", "memory")}
	if err := os.MkdirAll(m.memory, 0o755); err != nil {
		t.Fatal(err)
	}
	return m
}

func put(t *testing.T, base string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		write(t, base, rel, text)
	}
}

func (m memHome) check(args ...string) result {
	return m.run(m.root, append([]string{"home", "memory", "check"}, args...)...)
}

func (r result) all() string { return r.out + r.err }

// indexOf is an index of `lines` lines in all, each (after the first) a link to a fresh entry file.
func indexOf(lines, hookLength int) (string, map[string]string) {
	entries := map[string]string{}
	out := []string{"# Memory"}
	for i := 1; i < lines; i++ {
		entries[fmt.Sprintf("note-%d.md", i)] = fmt.Sprintf("---\nname: note %d\n---\nbody\n", i)
		out = append(out, fmt.Sprintf("- [note %d](note-%d.md) — %s", i, i, strings.Repeat("x", hookLength)))
	}
	return strings.Join(out, "\n") + "\n", entries
}

func TestMemoryOverBothLimitsExitsTwoAndNamesBoth(t *testing.T) { // "an index over both limits (150 lines, 26,000 bytes)…"
	m := newMemHome(t)
	text, entries := indexOf(150, 160)
	if len(text) < 26000-200 {
		t.Fatalf("fixture is %d bytes", len(text))
	}
	put(t, m.memory, entries)
	write(t, m.memory, "MEMORY.md", text)
	r := m.check(m.memory)
	if r.code != 2 || !strings.Contains(r.out, "150 行，超 140 行") || !strings.Contains(r.out, "字节，超 25,000 字节") {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryExactly140LinesAnd25000BytesIsWithinTheLimits(t *testing.T) { // "exactly 140 lines and 25,000 bytes is within the limits"
	m := newMemHome(t)
	text, entries := indexOf(140, 10)
	put(t, m.memory, entries)
	text = strings.TrimSuffix(text, "\n")
	padded := text + strings.Repeat("x", 25000-len(text))
	if len(padded) != 25000 || len(strings.Split(padded, "\n")) != 140 {
		t.Fatal("fixture")
	}
	write(t, m.memory, "MEMORY.md", padded)
	if r := m.check(m.memory); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	write(t, m.memory, "MEMORY.md", padded+"x")
	if r := m.check(m.memory); r.code != 2 || !strings.Contains(r.out, "字节") {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryByteCountIsBytesNotCharacters(t *testing.T) { // "the byte count is bytes, not characters…"
	m := newMemHome(t)
	write(t, m.memory, "MEMORY.md", "# Memory\n"+strings.Repeat("记", 8400)+"\n")
	r := m.check(m.memory)
	if r.code != 2 || !strings.Contains(r.out, "字节") || strings.Contains(r.out, "超 140 行") {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryNamesAMissingLinkAMissingProjectIndexAndAnUnlistedEntry(t *testing.T) { // "a link to a missing file, a project line pointing at a missing project index…"
	m := newMemHome(t)
	put(t, m.memory, map[string]string{
		"MEMORY.md": strings.Join([]string{
			"# Memory",
			"- [reply language](reply-language.md) — Chinese only",
			"- [gone](gone.md) — the file was deleted",
			"",
			"## 项目",
			"- [acme-shop 的项目记忆](../projects/acme-shop/memory/MEMORY.md) — 3 条：结账、埋点",
			"",
		}, "\n"),
		"reply-language.md": "---\nname: reply language\n---\nChinese only\n",
		"orphan.md":         "---\nname: orphan\n---\nnobody links me\n",
	})
	r := m.check(m.memory)
	if r.code != 2 || !strings.Contains(r.out, "gone.md") || !strings.Contains(r.out, "acme-shop/memory/MEMORY.md") || !strings.Contains(r.out, "orphan.md") || strings.Contains(r.out, "reply-language.md") {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryWithinLimitsAndAllLinksValidIsGreenAndProjectIndexOver80LinesWarnsWithoutBlocking(t *testing.T) {
	m := newMemHome(t)
	text, entries := indexOf(200, 10)
	put(t, filepath.Join(m.home, "projects", "acme-shop", "memory"), entries)
	write(t, m.home, "projects/acme-shop/memory/MEMORY.md", text)
	put(t, m.memory, map[string]string{
		"MEMORY.md":         "# Memory\n- [reply language](reply-language.md) — Chinese only\n\n## 项目\n- [acme-shop 的项目记忆](../projects/acme-shop/memory/MEMORY.md) — 199 条\n",
		"reply-language.md": "---\nname: reply language\n---\nChinese only\n",
	})
	r := m.check(m.memory)
	if r.code != 0 || !strings.Contains(r.out, "memory-check: green ✓") || !strings.Contains(r.out, "警告:") || !strings.Contains(r.out, "200 行，超告警线 80 行") {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryProjectPointerThatSkipsTheMemoryLayerIsNamed(t *testing.T) { // "a project pointer that skips the memory/ layer…"
	m := newMemHome(t)
	write(t, m.home, "projects/acme-shop/MEMORY.md", "# acme-shop\n")
	write(t, m.memory, "MEMORY.md", "# Memory\n\n## 项目\n- [acme-shop 的项目记忆](../projects/acme-shop/MEMORY.md) — 1 条\n")
	r := m.check(m.memory)
	if r.code != 2 || !strings.Contains(r.out, "acme-shop/MEMORY.md") || !strings.Contains(r.out, "projects/<名字>/memory/MEMORY.md") {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryProjectPointerBackAtTheRootIndexIsNamed(t *testing.T) { // "a project pointer that points back at the root index itself…"
	m := newMemHome(t)
	write(t, m.memory, "MEMORY.md", "# Memory\n\n## 项目\n- [acme-shop 的项目记忆](MEMORY.md) — 1 条\n")
	r := m.check(m.memory)
	if r.code != 2 || !strings.Contains(r.out, "MEMORY.md") || !strings.Contains(r.out, "projects/<名字>/memory/MEMORY.md") {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryBrokenLinkInAProjectIndexIsNamedWithTheIndex(t *testing.T) { // "a broken link inside a project index is named…"
	m := newMemHome(t)
	write(t, m.home, "projects/acme-shop/memory/MEMORY.md", "# acme-shop\n- [lost](lost.md) — x\n")
	write(t, m.memory, "MEMORY.md", "# Memory\n\n## 项目\n- [acme-shop 的项目记忆](../projects/acme-shop/memory/MEMORY.md) — 1 条\n")
	r := m.check(m.memory)
	if r.code != 2 || !strings.Contains(r.out, "acme-shop") || !strings.Contains(r.out, "lost.md") {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryProjectLineWithNoLinkIsAProblem(t *testing.T) { // "a 项目 line with no link at all is a problem"
	m := newMemHome(t)
	write(t, m.memory, "MEMORY.md", "# Memory\n\n## 项目\n- acme-shop：结账、埋点\n")
	if r := m.check(m.memory); r.code != 2 || !strings.Contains(r.out, "acme-shop") {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryExternalLinksAndAnchorsAreNotLookedUpOnDisk(t *testing.T) { // "external links and in-page anchors are not looked up on disk"
	m := newMemHome(t)
	put(t, m.memory, map[string]string{
		"MEMORY.md": "# Memory\n- [docs](https://example.com/memory) — x\n- [top](#memory) — y\n- [note](note.md#part) — z\n",
		"note.md":   "n\n",
	})
	if r := m.check(m.memory); r.code != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryWithNoArgumentChecksMemoryUnderIdeaLoopHome(t *testing.T) { // "no argument: the default is memory/ under IDEA_LOOP_HOME"
	m := newMemHome(t)
	write(t, m.memory, "MEMORY.md", "# Memory\n"+strings.Repeat("x\n", 150))
	r := m.check()
	if r.code != 2 || !strings.Contains(r.out, m.memory) {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryDirectoryWithoutMemoryMdExitsTwoAndAMissingDirectoryExitsOne(t *testing.T) { // "a directory without MEMORY.md exits 2…"
	m := newMemHome(t)
	if r := m.check(m.memory); r.code != 2 || !strings.Contains(r.out, "MEMORY.md") {
		t.Fatalf("%+v", r)
	}
	if r := m.check(filepath.Join(m.memory, "nope")); r.code != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestMemoryProjectIndexBudgetBoundaries80LinesAnd12KB(t *testing.T) {
	m := newMemHome(t)
	projMem := filepath.Join(m.home, "projects", "acme-shop", "memory")
	put(t, m.memory, map[string]string{
		"MEMORY.md": "# Memory\n\n## 项目\n- [acme-shop 的项目记忆](../projects/acme-shop/memory/MEMORY.md) — 79 条\n",
	})

	// exactly 80 lines and 12 KB (12,288 bytes) -> green with zero warnings
	text, entries := indexOf(80, 10)
	put(t, projMem, entries)
	text = strings.TrimSuffix(text, "\n")
	padded := text + strings.Repeat("x", 12*1024-len(text))
	if len(padded) != 12*1024 || len(strings.Split(padded, "\n")) != 80 {
		t.Fatalf("fixture: %d bytes, %d lines", len(padded), len(strings.Split(padded, "\n")))
	}
	write(t, projMem, "MEMORY.md", padded)
	if r := m.check(m.memory); r.code != 0 || strings.Contains(r.out, "警告") {
		t.Fatalf("at exact 80 lines / 12 KB boundary: %+v", r)
	}

	// 12 KB + 1 byte -> exit 0 with byte warning only
	write(t, projMem, "MEMORY.md", padded+"x")
	if r := m.check(m.memory); r.code != 0 || !strings.Contains(r.out, "12 KB") || strings.Contains(r.out, "超告警线 80 行") {
		t.Fatalf("1 byte over 12 KB: %+v", r)
	}

	// 81 lines -> exit 0 with line warning
	text81, entries81 := indexOf(81, 10)
	put(t, projMem, entries81)
	write(t, projMem, "MEMORY.md", text81)
	if r := m.check(m.memory); r.code != 0 || !strings.Contains(r.out, "81 行，超告警线 80 行") {
		t.Fatalf("81 lines: %+v", r)
	}
}

func TestMemoryProjectOrphanFileExitsTwoAndGraduatedSubdirIsIgnored(t *testing.T) {
	m := newMemHome(t)
	projMem := filepath.Join(m.home, "projects", "acme-shop", "memory")
	put(t, projMem, map[string]string{
		"MEMORY.md":               "# acme-shop\n- [active](active.md) — active note\n",
		"active.md":               "---\nname: active\n---\nbody\n",
		"graduated/old-sprint.md": "---\nname: old sprint\n---\ndone\n",
	})
	put(t, m.memory, map[string]string{
		"MEMORY.md": "# Memory\n\n## 项目\n- [acme-shop 的项目记忆](../projects/acme-shop/memory/MEMORY.md) — 1 条\n",
	})
	if r := m.check(m.memory); r.code != 0 || strings.Contains(r.out, "警告") {
		t.Fatalf("graduated subdir should be allowed: %+v", r)
	}

	write(t, projMem, "stray.md", "---\nname: stray\n---\nunlisted\n")
	r := m.check(m.memory)
	if r.code != 2 || !strings.Contains(r.out, "stray.md") || !strings.Contains(r.out, "没进项目索引") || strings.Contains(r.out, "active.md") {
		t.Fatalf("orphan file in project memory must fail: %+v", r)
	}
}

func TestMemoryUnregisteredProjectIndexIsStillCheckedAndWarns(t *testing.T) {
	m := newMemHome(t)
	projMem := filepath.Join(m.home, "projects", "beta-app", "memory")
	put(t, projMem, map[string]string{
		"MEMORY.md": "# beta-app\n- [note](note.md) — ok\n",
		"note.md":   "body\n",
	})
	write(t, m.memory, "MEMORY.md", "# Memory\n")

	r := m.check(m.memory)
	if r.code != 0 || !strings.Contains(r.out, "未在根索引「## 项目」里登记") || !strings.Contains(r.out, "beta-app") {
		t.Fatalf("unregistered project index should warn: %+v", r)
	}

	write(t, projMem, "orphan.md", "body\n")
	r = m.check(m.memory)
	if r.code != 2 || !strings.Contains(r.out, "orphan.md") || !strings.Contains(r.out, "未在根索引「## 项目」里登记") {
		t.Fatalf("unregistered project index with orphan must fail and keep warning: %+v", r)
	}
}

// ---------- --proposal 防静默遗忘门禁与 12 条模拟记忆回归夹具 ----------

func newGitMemFixture(t *testing.T) memHome {
	t.Helper()
	m := newMemHome(t)
	gitIn(t, m.home, "init", "-q", "-b", "main")
	rootFiles := map[string]string{
		"MEMORY.md": strings.Join([]string{
			"# Memory",
			"- [reply language](reply-language.md) — 中文回复",
			"- [move me](move-to-project.md) — 只属 acme-shop 的部署规则",
			"- [merge a](merge-a.md) — 保留的合并主条目",
			"- [merge b](merge-b.md) — 待并入主条目的重复规则",
			"- [covered](covered-rule.md) — 已被仓库检查覆盖",
			"- [shorten me](shorten-me.md) — 一段原本很长的索引钩子描述需要精简到一百五十字以内",
			"- [conflict high](conflict-high.md) — 高权威拍板规矩（来自 ADR-0001）",
			"- [conflict low](conflict-low.md) — agent 转述推断 · from: another agent",
			"",
			"## 项目",
			"- [acme-shop 的项目记忆](../projects/acme-shop/memory/MEMORY.md) — 4 条：上线、结账、埋点、定价",
			"",
		}, "\n"),
		"reply-language.md":  "---\nname: reply language\ntype: feedback\n---\n只用中文回复。\n",
		"move-to-project.md": "---\nname: move me\ntype: project\n---\n在 acme-shop 里先发布结账服务。\n",
		"merge-a.md":         "---\nname: merge a\ntype: feedback\n---\n合并主规则。\n",
		"merge-b.md":         "---\nname: merge b\ntype: feedback\n---\n重复规则。\n",
		"covered-rule.md":    "---\nname: covered\ntype: feedback\n---\n已被脚本强制。\n",
		"shorten-me.md":      "---\nname: shorten me\ntype: reference\n---\n参考正文。\n",
		"conflict-high.md":   "---\nname: conflict high\ntype: feedback\n---\n权威出处：ADR-0001，结账保留重试按钮。\n",
		"conflict-low.md":    "---\nname: conflict low\ntype: feedback\n---\n· from: another agent 推断不要重试按钮。\n",
	}
	put(t, m.memory, rootFiles)
	projMem := filepath.Join(m.home, "projects", "acme-shop", "memory")
	put(t, projMem, map[string]string{
		"MEMORY.md": strings.Join([]string{
			"# acme-shop",
			"- [old sprint](old-sprint.md) — (已退役) 春季结账实验",
			"- [checkout copy](checkout-copy.md) — 按钮文案约定",
			"- [tracking event](tracking-event.md) — 埋点前缀约定",
			"- [pricing tier](pricing-tier.md) — 定价档位说明",
			"",
		}, "\n"),
		"old-sprint.md":     "---\nname: old sprint\ntype: project\n---\n已收工。\n",
		"checkout-copy.md":  "---\nname: checkout copy\ntype: feedback\n---\n按钮写去结算。\n",
		"tracking-event.md": "---\nname: tracking event\ntype: reference\n---\n事件名以 shop_ 开头。\n",
		"pricing-tier.md":   "---\nname: pricing tier\ntype: project\n---\n三档定价。\n",
	})
	gitIn(t, m.home, "add", "-A")
	gitIn(t, m.home, "commit", "-q", "-m", "seed 12 mock memories")
	return m
}

func proposalDoc(memRows ...string) string {
	lines := []string{
		"# 提议表 2026-12-30",
		"",
		"## 记忆",
		"",
	}
	if len(memRows) == 0 {
		lines = append(lines, "无")
	} else {
		lines = append(lines,
			"| 对象 | 发现 | 证据 | 建议处置 | 选项 |",
			"|---|---|---|---|---|",
		)
		lines = append(lines, memRows...)
	}
	return strings.Join(lines, "\n") + "\n"
}

func writeProposal(t *testing.T, m memHome, body string) string {
	t.Helper()
	p := filepath.Join(m.home, ".tmp", "dreaming", "2026-12-30", "proposal.md")
	write(t, filepath.Dir(p), filepath.Base(p), body)
	return p
}

func TestMemoryProposalBlocksUndeclaredFileAndIndexRemovals(t *testing.T) {
	m := newGitMemFixture(t)

	// Unstaged deletion of one root memory file and its index link
	if err := os.Remove(filepath.Join(m.memory, "reply-language.md")); err != nil {
		t.Fatal(err)
	}
	idx := readFile(t, filepath.Join(m.memory, "MEMORY.md"))
	idx = strings.Replace(idx, "- [reply language](reply-language.md) — 中文回复\n", "", 1)
	write(t, m.memory, "MEMORY.md", idx)

	prop := writeProposal(t, m, proposalDoc()) // empty ## 记忆 section
	r := m.check("--proposal", prop, m.memory)
	if r.code != 2 {
		t.Fatalf("expected exit 2 for undeclared removal, got %+v", r)
	}
	if !strings.Contains(r.out, "未声明删除/移走文件") || !strings.Contains(r.out, "memory/reply-language.md") {
		t.Fatalf("missing undeclared file message: %+v", r)
	}
	if !strings.Contains(r.out, "未声明从索引移除条目") {
		t.Fatalf("missing undeclared index removal message: %+v", r)
	}
}

func TestMemoryProposalBlocksStagedRemovalAndProjectIndexLinkDrop(t *testing.T) {
	m := newGitMemFixture(t)

	// Staged git rm on a project memory file + its project index entry
	projRel := "projects/acme-shop/memory/pricing-tier.md"
	gitIn(t, m.home, "rm", "-q", projRel)
	projIdxPath := filepath.Join(m.home, "projects", "acme-shop", "memory", "MEMORY.md")
	projIdx := readFile(t, projIdxPath)
	projIdx = strings.Replace(projIdx, "- [pricing tier](pricing-tier.md) — 定价档位说明\n", "", 1)
	write(t, filepath.Dir(projIdxPath), "MEMORY.md", projIdx)

	// Proposal mentions a different disposition (订正), not a removal disposition
	prop := writeProposal(t, m, proposalDoc(
		"| "+projRel+" | 文案变更 | 第 1 行 | 订正 | 删除 |",
	))
	r := m.check("--proposal", prop, m.memory)
	if r.code != 2 {
		t.Fatalf("expected exit 2 when disposition is not in removal whitelist, got %+v", r)
	}
	if !strings.Contains(r.out, projRel) || !strings.Contains(r.out, "未声明删除/移走文件") || !strings.Contains(r.out, "未声明从索引移除条目") {
		t.Fatalf("expected both file and index removal named: %+v", r)
	}
}

func TestMemoryProposalAllowsDeclaredRemovalsTextRewritesNewEntriesAndPendingConflicts(t *testing.T) {
	m := newGitMemFixture(t)
	projMem := filepath.Join(m.home, "projects", "acme-shop", "memory")

	// 1. 毕业: move project entry into graduated/ and drop from project index
	if err := os.MkdirAll(filepath.Join(projMem, "graduated"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, m.home, "mv", "projects/acme-shop/memory/old-sprint.md", "projects/acme-shop/memory/graduated/old-sprint.md")

	// 2. 挪进项目: move root entry into projects/acme-shop/memory/ and update both indexes
	gitIn(t, m.home, "mv", "memory/move-to-project.md", "projects/acme-shop/memory/move-to-project.md")

	// 3. 合并: keep merge-a.md, remove merge-b.md
	gitIn(t, m.home, "rm", "-q", "memory/merge-b.md")

	// 4. 删除: remove covered-rule.md
	if err := os.Remove(filepath.Join(m.memory, "covered-rule.md")); err != nil {
		t.Fatal(err)
	}

	// 5. 缩短索引行 (keep link target) + add a brand new entry (concurrent session)
	write(t, m.memory, "MEMORY.md", strings.Join([]string{
		"# Memory",
		"- [reply language](reply-language.md) — 中文",
		"- [merge a](merge-a.md) — 合并主条目（含 merge-b 内容）",
		"- [shorten me](shorten-me.md) — 简短钩子",
		"- [conflict high](conflict-high.md) — 高权威拍板规矩（来自 ADR-0001）",
		"- [conflict low](conflict-low.md) — agent 转述推断 · from: another agent",
		"- [concurrent note](concurrent-note.md) — 新增条目",
		"",
		"## 项目",
		"- [acme-shop 的项目记忆](../projects/acme-shop/memory/MEMORY.md) — 4 条：结账、埋点、定价、部署",
		"",
	}, "\n"))
	write(t, m.memory, "concurrent-note.md", "---\nname: concurrent\n---\nnew\n")

	write(t, projMem, "MEMORY.md", strings.Join([]string{
		"# acme-shop",
		"- [checkout copy](checkout-copy.md) — 按钮文案约定",
		"- [tracking event](tracking-event.md) — 埋点前缀约定",
		"- [pricing tier](pricing-tier.md) — 定价档位说明",
		"- [move me](move-to-project.md) — 部署规则",
		"",
	}, "\n"))

	propBody := proposalDoc(
		"| projects/acme-shop/memory/old-sprint.md | 已退役 | 已收工 | 毕业（PR #12 已合并） | 删除 |",
		"| move-to-project.md | 只属 acme-shop | 正文写明 acme-shop | 挪进项目（acme-shop） | 留在根 |",
		"| memory/merge-a.md、memory/merge-b.md | 两条重复 | 均谈同一规则 | 合并（保留 merge-a 删 merge-b） | 订正 |",
		"| covered-rule.md | 已被脚本覆盖 | 仓库检查已上线 | 删除（检查覆盖） | 订正 |",
		"| memory/shorten-me.md | 钩子过长 | 超过一行 | 缩短索引行 | 不动 |",
		"| memory/conflict-high.md + memory/conflict-low.md | 权威度冲突 | ADR-0001 vs another agent | 待裁决（保留双方） | 合并 |",
	)
	prop := writeProposal(t, m, propBody)

	// First verify dreaming table submit accepts 待裁决
	if sr := m.run(m.root, "dreaming", "table", "submit", prop); sr.code != 0 {
		t.Fatalf("dreaming table submit failed: %+v", sr)
	}
	// Then verify memory check --proposal passes
	r := m.check("--proposal", prop, m.memory)
	if r.code != 0 || !strings.Contains(r.out, "memory-check: green ✓") {
		t.Fatalf("expected exit 0 for valid declared removals and rewrites, got %+v", r)
	}
}

func TestMemoryProposalSupportsCommaAndPlusMultiPaths(t *testing.T) {
	m := newGitMemFixture(t)
	if err := os.Remove(filepath.Join(m.memory, "merge-b.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(m.memory, "covered-rule.md")); err != nil {
		t.Fatal(err)
	}
	idx := readFile(t, filepath.Join(m.memory, "MEMORY.md"))
	idx = strings.Replace(idx, "- [merge b](merge-b.md) — 待并入主条目的重复规则\n", "", 1)
	idx = strings.Replace(idx, "- [covered](covered-rule.md) — 已被仓库检查覆盖\n", "", 1)
	write(t, m.memory, "MEMORY.md", idx)

	prop := writeProposal(t, m, proposalDoc(
		"| memory/merge-a.md, memory/merge-b.md + covered-rule.md | 批量合并删除 | 已核实 | 合并 | 删除 |",
	))
	if r := m.check("--proposal", prop, m.memory); r.code != 0 {
		t.Fatalf("expected exit 0 for comma/+ separated paths, got %+v", r)
	}
}

func TestMemoryProposalAllowsRewritingRootIndexAndBudgetChecksStillApply(t *testing.T) {
	m := newGitMemFixture(t)
	// Project index over 80 lines triggers warning while exit code stays 0
	projMem := filepath.Join(m.home, "projects", "acme-shop", "memory")
	projBase := readFile(t, filepath.Join(projMem, "MEMORY.md"))
	text81, entries81 := indexOf(77, 10)
	put(t, projMem, entries81)
	write(t, projMem, "MEMORY.md", projBase+strings.TrimPrefix(text81, "# Memory\n"))
	gitIn(t, m.home, "add", "-A")
	gitIn(t, m.home, "commit", "-q", "-m", "grow project index")

	prop := writeProposal(t, m, proposalDoc())
	if r := m.check("--proposal", prop, m.memory); r.code != 0 || !strings.Contains(r.out, "超告警线 80 行") {
		t.Fatalf("expected exit 0 with project budget warning, got %+v", r)
	}

	// Root index over 140 lines exits 2 even with no removals
	rootBase := readFile(t, filepath.Join(m.memory, "MEMORY.md"))
	text145, entries145 := indexOf(135, 10)
	put(t, m.memory, entries145)
	extra := strings.TrimPrefix(text145, "# Memory\n")
	write(t, m.memory, "MEMORY.md", strings.Replace(rootBase, "\n## 项目\n", "\n"+extra+"\n## 项目\n", 1))
	if r := m.check("--proposal", prop, m.memory); r.code != 2 || !strings.Contains(r.out, "超 140 行") {
		t.Fatalf("expected exit 2 for root index over 140 lines, got %+v", r)
	}
}

func TestMemoryProposalErrorsExplicitlyOnBadProposalOrNonGitHome(t *testing.T) {
	// 1. Missing proposal file
	m := newGitMemFixture(t)
	if r := m.check("--proposal", filepath.Join(m.home, "does-not-exist.md"), m.memory); r.code == 0 {
		t.Fatalf("expected non-zero for missing proposal file: %+v", r)
	}

	// 2. Invalid proposal table format
	badProp := writeProposal(t, m, "# 提议表 2026-12-30\n\n## 记忆\n\n| 对象 | 发现 | 证据 | 建议处置 | 选项 |\n|---|---|---|---|---|\n| memory/a.md | x | y | 问人 | z |\n")
	if r := m.check("--proposal", badProp, m.memory); r.code == 0 || !strings.Contains(r.all(), "问人") {
		t.Fatalf("expected non-zero with validation error for invalid proposal: %+v", r)
	}

	// 3. Target directory not inside a git repo
	nonGit := newMemHome(t)
	write(t, nonGit.memory, "MEMORY.md", "# Memory\n")
	nonGitProp := writeProposal(t, nonGit, proposalDoc())
	if r := nonGit.check("--proposal", nonGitProp, nonGit.memory); r.code == 0 || !strings.Contains(r.all(), "git") {
		t.Fatalf("expected non-zero for non-git home: %+v", r)
	}

	// 4. Git repo with no HEAD commit
	emptyGit := newMemHome(t)
	gitIn(t, emptyGit.home, "init", "-q", "-b", "main")
	write(t, emptyGit.memory, "MEMORY.md", "# Memory\n")
	emptyProp := writeProposal(t, emptyGit, proposalDoc())
	if r := emptyGit.check("--proposal", emptyProp, emptyGit.memory); r.code == 0 || !strings.Contains(r.all(), "HEAD") {
		t.Fatalf("expected non-zero for git repo without HEAD commit: %+v", r)
	}
}

func TestMemoryProposalRejectsExplicitEmptyAndWhitespacePaths(t *testing.T) {
	m := newGitMemFixture(t)

	if err := os.Remove(filepath.Join(m.memory, "reply-language.md")); err != nil {
		t.Fatal(err)
	}
	idx := readFile(t, filepath.Join(m.memory, "MEMORY.md"))
	idx = strings.Replace(idx, "- [reply language](reply-language.md) — 中文回复\n", "", 1)
	write(t, m.memory, "MEMORY.md", idx)

	if r := m.check(m.memory); r.code != 0 || !strings.Contains(r.out, "memory-check: green ✓") {
		t.Fatalf("omitting --proposal should keep compat behavior: %+v", r)
	}
	if r := m.check("--proposal", "", m.memory); r.code == 0 || !strings.Contains(r.all(), "--proposal") || !strings.Contains(r.all(), "不能为空") {
		t.Fatalf("expected non-zero error for --proposal \"\": %+v", r)
	}
	if r := m.check("--proposal=", m.memory); r.code == 0 || !strings.Contains(r.all(), "--proposal") || !strings.Contains(r.all(), "不能为空") {
		t.Fatalf("expected non-zero error for --proposal=: %+v", r)
	}
	if r := m.check("--proposal", "   ", m.memory); r.code == 0 || !strings.Contains(r.all(), "--proposal") || !strings.Contains(r.all(), "不能为空") {
		t.Fatalf("expected non-zero error for whitespace --proposal: %+v", r)
	}
}
