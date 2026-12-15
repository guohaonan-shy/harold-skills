//go:build linear_e2e

package issues_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

const linearE2EDuplicateA = "[dyna-e2e] duplicate-a"

func rowKeys[T any](t *testing.T, out string, key func(T) string) []string {
	t.Helper()
	var rows []T
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("解析列表 JSON 失败：%v\nraw: %s", err, out)
	}
	var keys []string
	for _, r := range rows {
		keys = append(keys, key(r))
	}
	return keys
}

// runLinearE2ERelations runs the new / sub / block / related / set canceled --duplicate-of steps against the real team.
func runLinearE2ERelations(t *testing.T, env *linearE2EEnv, apiKey string) {
	p := docsWith(t, nil, str(linearE2ETracker), "")

	t.Run("12_new_unique_title_opens_once_then_refuses", func(t *testing.T) {
		title := "[dyna-e2e] new " + time.Now().UTC().Format("20060102T150405.000000000")
		body := fileWith(t, goodBody)
		r := runLinearE2E(p, apiKey, nil, "new", p.docs, title, body)
		eq(t, r.code, 0, r.err)
		key := strings.TrimSpace(r.out)
		if !regexp.MustCompile(`^` + linearE2ETeamKey + `-\d+$`).MatchString(key) {
			t.Fatalf("期望打印新号，实际：%q", r.out)
		}
		it, err := env.lc.Issue(key)
		must(t, err)
		t.Cleanup(func() { deleteLinearIssue(t, env.do, it.ID) })

		sh := runLinearE2E(p, apiKey, nil, "show", p.docs, key)
		eq(t, sh.code, 0, sh.err)
		eq(t, parseShowJSON(t, sh.out)["state"], "backlog")

		again := runLinearE2E(p, apiKey, nil, "new", p.docs, title, body)
		if again.code == 0 {
			t.Fatalf("期望同标题第二次被拒，实际又开了：%s", again.out)
		}
		mustMatch(t, `已经有同标题的开着的 issue `+key, again.err)
		t.Logf("new 第一次：%s（show：backlog）；第二次：%s", key, strings.TrimSpace(again.err))
	})

	_, cKey := ensureLinearE2EIssue(t, env, linearE2EBacklogC)
	_, dKey := ensureLinearE2EIssue(t, env, linearE2EBacklogD)

	t.Run("13_sub_add_list_remove_read_back", func(t *testing.T) {
		resetIssueStage(t, p, apiKey, "triage", env.parentKey, "e2e reset: sub parent")
		subKeys := func() []string {
			r := runLinearE2E(p, apiKey, nil, "sub", "list", p.docs, env.parentKey)
			eq(t, r.code, 0, r.err)
			return rowKeys(t, r.out, func(x issues.LinearSubRow) string { return x.Number })
		}
		r := runLinearE2E(p, apiKey, nil, "sub", "add", p.docs, env.parentKey, cKey)
		eq(t, r.code, 0, r.err)
		added := subKeys()
		if !slices.Contains(added, cKey) || !slices.Contains(added, env.childKey) {
			t.Fatalf("sub add 后期望 %s 下有 %s 与 %s，实际：%v", env.parentKey, cKey, env.childKey, added)
		}
		t.Logf("sub add：%s；sub list：%v", strings.ReplaceAll(strings.TrimSpace(r.out), "\n", " / "), added)

		r = runLinearE2E(p, apiKey, nil, "sub", "remove", p.docs, env.parentKey, cKey)
		eq(t, r.code, 0, r.err)
		removed := subKeys()
		if slices.Contains(removed, cKey) || !slices.Contains(removed, env.childKey) {
			t.Fatalf("sub remove 后期望只剩 %s，实际：%v", env.childKey, removed)
		}
		it, err := env.lc.Issue(cKey)
		must(t, err)
		eq(t, it.ParentKey, "", "摘下后平台上没有父 issue")
		t.Logf("sub remove：%s；sub list：%v", strings.ReplaceAll(strings.TrimSpace(r.out), "\n", " / "), removed)
	})

	t.Run("14_block_and_related_add_list_remove_read_back", func(t *testing.T) {
		blockers := func() []string {
			r := runLinearE2E(p, apiKey, nil, "block", "list", p.docs, cKey)
			eq(t, r.code, 0, r.err)
			return rowKeys(t, r.out, func(x issues.LinearIssueRow) string { return x.Number })
		}
		r := runLinearE2E(p, apiKey, nil, "block", "add", p.docs, cKey, dKey)
		eq(t, r.code, 0, r.err)
		if got := blockers(); !slices.Contains(got, dKey) {
			t.Fatalf("block add 后期望 %s 被 %s 挡着，实际：%v", cKey, dKey, got)
		}
		sh := parseShowJSON(t, runLinearE2E(p, apiKey, nil, "show", p.docs, cKey).out)
		t.Logf("block add：%s；block list：%v；show.blockedBy=%v", strings.TrimSpace(r.out), blockers(), sh["blockedBy"])

		r = runLinearE2E(p, apiKey, nil, "block", "remove", p.docs, cKey, dKey)
		eq(t, r.code, 0, r.err)
		if got := blockers(); slices.Contains(got, dKey) {
			t.Fatalf("block remove 后期望不再被挡，实际：%v", got)
		}
		t.Logf("block remove：%s；block list：%v", strings.TrimSpace(r.out), blockers())

		r = runLinearE2E(p, apiKey, nil, "related", "add", p.docs, cKey, dKey)
		eq(t, r.code, 0, r.err)
		lr := runLinearE2E(p, apiKey, nil, "related", "list", p.docs, dKey)
		eq(t, lr.code, 0, lr.err)
		if got := rowKeys(t, lr.out, func(x issues.LinearIssueRow) string { return x.Number }); !slices.Contains(got, cKey) {
			t.Fatalf("related add 后期望从 %s 一端也看得到 %s，实际：%v", dKey, cKey, got)
		}
		r = runLinearE2E(p, apiKey, nil, "related", "remove", p.docs, dKey, cKey)
		eq(t, r.code, 0, r.err)
		lr = runLinearE2E(p, apiKey, nil, "related", "list", p.docs, cKey)
		if got := rowKeys(t, lr.out, func(x issues.LinearIssueRow) string { return x.Number }); slices.Contains(got, dKey) {
			t.Fatalf("related remove 后期望没有相关关系，实际：%v", got)
		}
		t.Logf("related add %s %s 后从 %s 读到；从 %s 一端 remove 后两端都没有", cKey, dKey, dKey, dKey)
	})

	t.Run("15_set_canceled_duplicate_of", func(t *testing.T) {
		aID, aKey := ensureLinearE2EIssue(t, env, linearE2EDuplicateA)
		rels, err := env.lc.Relations(aKey)
		must(t, err)
		for _, rel := range rels {
			if rel.Type == "duplicate" && rel.From.Identifier == aKey {
				must(t, env.lc.DeleteRelation(rel.ID))
			}
		}
		resetIssueStage(t, p, apiKey, "in-progress", aKey, "e2e reset: duplicate")

		r := runLinearE2E(p, apiKey, nil, "set", p.docs, "canceled", aKey, "--duplicate-of="+cKey)
		eq(t, r.code, 0, r.err)

		sh := runLinearE2E(p, apiKey, nil, "show", p.docs, aKey)
		eq(t, sh.code, 0, sh.err)
		got := parseShowJSON(t, sh.out)
		eq(t, got["state"], "canceled")
		rels, err = env.lc.Relations(aKey)
		must(t, err)
		if !slices.ContainsFunc(rels, func(rel issues.LinearRelation) bool {
			return rel.Type == "duplicate" && rel.From.Identifier == aKey && rel.To.Identifier == cKey
		}) {
			t.Fatalf("期望 %s 上有指向 %s 的 duplicate 关系，实际：%+v", aKey, cKey, rels)
		}
		comments, err := env.lc.Comments(aID)
		must(t, err)
		want := "跟 " + cKey + " 重复"
		if n := len(comments); n == 0 || !strings.Contains(comments[n-1].Body, want) {
			t.Fatalf("期望最后一条评论含「%s」，实际：%+v", want, comments)
		}
		it, err := env.lc.Issue(aKey)
		must(t, err)

		again := runLinearE2E(p, apiKey, nil, "set", p.docs, "canceled", aKey, "--duplicate-of="+cKey)
		eq(t, again.code, 0, again.err)
		after, err := env.lc.Comments(aID)
		must(t, err)
		eq(t, len(after), len(comments), "重跑不再评论")
		t.Logf("set canceled %s --duplicate-of=%s：%s；show.state=%s（平台状态 %s）；duplicate 关系 %s → %s；最后一条评论 %q；重跑：%s",
			aKey, cKey, strings.ReplaceAll(strings.TrimSpace(r.out), "\n", " / "), got["state"], it.StateName, aKey, cKey,
			comments[len(comments)-1].Body, strings.TrimSpace(again.out))
	})
}
