//go:build linear_e2e

package issues_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

const (
	linearE2EBacklogC = "[dyna-e2e] backlog-c"
	linearE2EBacklogD = "[dyna-e2e] backlog-d"
	linearE2EModule   = "e2e-module"
)

// linearE2EFieldsTracker adds the categories `kind` and `type` read: the kinds are the workspace's own Bug / Feature /
// Improvement (not in a group), the module is a team label the set-up makes.
const linearE2EFieldsTracker = linearE2ETracker + `
## 分类 label

- 类型：工作区自带的 Bug / Feature / Improvement（不在组里）。
- 模块：

- ` + "`" + linearE2EModule + "`" + `：测试模块
`

// linearE2EPNG is a 1×1 PNG the set-up uploads into the stage issue's description.
var linearE2EPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0xf8, 0xcf, 0xc0, 0xf0,
	0x1f, 0x00, 0x05, 0x00, 0x01, 0xff, 0x89, 0x99, 0x3d, 0x1d, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45,
	0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}

// uploadLinearFile uploads data through fileUpload (a signed PUT) and returns its URL on uploads.linear.app. The
// storage host's TLS handshake is slow from some networks, so it tries up to three times, each with a fresh URL.
func uploadLinearFile(t *testing.T, do issues.LinearGraphQL, name, contentType string, data []byte) string {
	t.Helper()
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		asset, err := tryUploadLinearFile(do, name, contentType, data)
		if err == nil {
			return asset
		}
		lastErr = err
		t.Logf("上传第 %d 次失败：%v", attempt, err)
	}
	t.Fatalf("上传文件失败：%v", lastErr)
	return ""
}

func tryUploadLinearFile(do issues.LinearGraphQL, name, contentType string, data []byte) (string, error) {
	var resp struct {
		FileUpload struct {
			Success    bool `json:"success"`
			UploadFile *struct {
				UploadURL string `json:"uploadUrl"`
				AssetURL  string `json:"assetUrl"`
				Headers   []struct {
					Key   string `json:"key"`
					Value string `json:"value"`
				} `json:"headers"`
			} `json:"uploadFile"`
		} `json:"fileUpload"`
	}
	if err := gqlDo(do, `mutation($contentType: String!, $filename: String!, $size: Int!) {
		fileUpload(contentType: $contentType, filename: $filename, size: $size) {
			success
			uploadFile { uploadUrl assetUrl headers { key value } }
		}
	}`, map[string]any{"contentType": contentType, "filename": name, "size": len(data)}, &resp); err != nil || !resp.FileUpload.Success || resp.FileUpload.UploadFile == nil {
		return "", fmt.Errorf("fileUpload 失败：%v", err)
	}
	up := resp.FileUpload.UploadFile
	req, err := http.NewRequest(http.MethodPut, up.UploadURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Cache-Control", "public, max-age=31536000")
	for _, h := range up.Headers {
		req.Header.Set(h.Key, h.Value)
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSHandshakeTimeout = 45 * time.Second
	res, err := (&http.Client{Transport: tr, Timeout: 90 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		body, _ := io.ReadAll(res.Body)
		return "", fmt.Errorf("HTTP %d %s", res.StatusCode, body)
	}
	return up.AssetURL, nil
}

// setDescription writes an issue's description directly.
func setDescription(t *testing.T, do issues.LinearGraphQL, issueID, md string) {
	t.Helper()
	var resp struct {
		IssueUpdate struct {
			Success bool `json:"success"`
		} `json:"issueUpdate"`
	}
	if err := gqlDo(do, `mutation($id: String!, $input: IssueUpdateInput!) { issueUpdate(id: $id, input: $input) { success } }`,
		map[string]any{"id": issueID, "input": map[string]any{"description": md}}, &resp); err != nil || !resp.IssueUpdate.Success {
		t.Fatalf("写正文失败：%v", err)
	}
}

// deleteLinearIssue moves an issue to the trash (issueDelete), for set-ups that open throwaway issues.
func deleteLinearIssue(t *testing.T, do issues.LinearGraphQL, issueID string) {
	t.Helper()
	var resp struct {
		IssueDelete struct {
			Success bool `json:"success"`
		} `json:"issueDelete"`
	}
	if err := gqlDo(do, `mutation($id: String!) { issueDelete(id: $id) { success } }`, map[string]any{"id": issueID}, &resp); err != nil || !resp.IssueDelete.Success {
		t.Fatalf("删除 issue %s 失败：%v", issueID, err)
	}
}

// ensureLinearE2EIssue finds an issue of the test team by title (closed ones too) or creates it.
func ensureLinearE2EIssue(t *testing.T, e *linearE2EEnv, title string) (id, key string) {
	t.Helper()
	var list struct {
		Issues struct {
			Nodes []struct {
				ID         string `json:"id"`
				Identifier string `json:"identifier"`
			} `json:"nodes"`
		} `json:"issues"`
	}
	if err := gqlDo(e.do, `query($teamKey: String!, $title: String!) {
		issues(first: 1, filter: { team: { key: { eq: $teamKey } }, title: { eq: $title } }) { nodes { id identifier } }
	}`, map[string]any{"teamKey": linearE2ETeamKey, "title": title}, &list); err != nil {
		t.Fatalf("查找 issue %q 失败：%v", title, err)
	}
	if len(list.Issues.Nodes) > 0 {
		return list.Issues.Nodes[0].ID, list.Issues.Nodes[0].Identifier
	}
	var created struct {
		IssueCreate struct {
			Success bool `json:"success"`
			Issue   *struct {
				ID         string `json:"id"`
				Identifier string `json:"identifier"`
			} `json:"issue"`
		} `json:"issueCreate"`
	}
	if err := gqlDo(e.do, `mutation($input: IssueCreateInput!) { issueCreate(input: $input) { success issue { id identifier } } }`,
		map[string]any{"input": map[string]any{"teamId": e.meta.ID, "title": title}}, &created); err != nil || !created.IssueCreate.Success || created.IssueCreate.Issue == nil {
		t.Fatalf("创建 issue %q 失败：%v", title, err)
	}
	return created.IssueCreate.Issue.ID, created.IssueCreate.Issue.Identifier
}

// ensureLinearE2EModuleLabel makes the plain team label the fields tracker names as its module.
func ensureLinearE2EModuleLabel(t *testing.T, e *linearE2EEnv) {
	t.Helper()
	if _, ok := e.meta.LabelByName(linearE2EModule); ok {
		return
	}
	var resp struct {
		IssueLabelCreate struct {
			Success bool `json:"success"`
		} `json:"issueLabelCreate"`
	}
	if err := gqlDo(e.do, `mutation($input: IssueLabelCreateInput!) { issueLabelCreate(input: $input) { success } }`,
		map[string]any{"input": map[string]any{"teamId": e.meta.ID, "name": linearE2EModule, "color": "#4ea7fc"}}, &resp); err != nil || !resp.IssueLabelCreate.Success {
		t.Fatalf("创建 label %s 失败：%v", linearE2EModule, err)
	}
	meta, err := e.lc.TeamMeta(linearE2ETeamKey)
	must(t, err)
	e.meta = meta
}

func parseRead(t *testing.T, out string) issues.LinearRead {
	t.Helper()
	var got issues.LinearRead
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("解析 read JSON 失败：%v\nraw: %s", err, out)
	}
	return got
}

// runLinearE2EFields runs the read / note / priority / kind / type / backlog / labels steps against the real team.
func runLinearE2EFields(t *testing.T, env *linearE2EEnv, do issues.LinearGraphQL, apiKey string) {
	fp := docsWith(t, nil, str(linearE2EFieldsTracker), "")
	fp.env["TMPDIR"] = t.TempDir()

	t.Run("7_read_downloads_the_uploaded_image", func(t *testing.T) {
		it, err := env.lc.Issue(env.stageKey)
		must(t, err)
		if len(issues.LinearUploads(it.Description)) == 0 {
			asset := uploadLinearFile(t, do, "dyna-e2e.png", "image/png", linearE2EPNG)
			setDescription(t, do, env.stageID, "测试准备上传的图：\n\n![dyna-e2e]("+asset+")\n")
		}

		r := runLinearE2E(fp, apiKey, nil, "read", fp.docs, env.stageKey)
		eq(t, r.code, 0, r.err)
		got := parseRead(t, r.out)
		eq(t, got.Number, env.stageKey)
		if len(got.Files) != 1 || got.Files[0].Path == "" {
			t.Fatalf("期望 files 一项落成本地文件，实际：%+v", got.Files)
		}
		b, err := os.ReadFile(got.Files[0].Path)
		must(t, err)
		if !bytes.Equal(b, linearE2EPNG) {
			t.Fatalf("本地文件不是上传的那张图（%d 字节）", len(b))
		}
		if !strings.Contains(got.Files[0].Path, filepath.Join("dyna-linear-files", env.stageKey)) {
			t.Fatalf("期望按 issue 号分子目录，实际：%s", got.Files[0].Path)
		}
		t.Logf("read %s：files[0] %s → %s（%d 字节，与上传的相同），评论 %d 条", env.stageKey, got.Files[0].URL, got.Files[0].Path, len(b), len(got.Comments))
	})

	t.Run("8_note_prints_its_address_and_read_ends_with_it", func(t *testing.T) {
		text := "dyna e2e note " + time.Now().UTC().Format(time.RFC3339Nano)
		r := runLinearE2E(fp, apiKey, nil, "note", fp.docs, env.stageKey, fileWith(t, text+"\n"))
		eq(t, r.code, 0, r.err)
		mustMatch(t, `^`+env.stageKey+`: 已评论 https://linear\.app/\S+$`, strings.TrimSpace(r.out))

		got := parseRead(t, runLinearE2E(fp, apiKey, nil, "read", fp.docs, env.stageKey).out)
		if n := len(got.Comments); n == 0 || got.Comments[n-1].Body != text {
			t.Fatalf("期望 read 的最后一条评论是刚发的，实际：%+v", got.Comments)
		}
		t.Logf("note：%s；read 最后一条评论：%q", strings.TrimSpace(r.out), got.Comments[len(got.Comments)-1].Body)
	})

	t.Run("9_priority_kind_type_read_back", func(t *testing.T) {
		ensureLinearE2EModuleLabel(t, env)
		for _, argv := range [][]string{
			{"priority", fp.docs, "P1", env.stageKey},
			{"kind", fp.docs, env.stageKey, "bug"},
			{"type", fp.docs, env.stageKey, linearE2EModule},
		} {
			r := runLinearE2E(fp, apiKey, nil, argv...)
			eq(t, r.code, 0, argv[0], r.err)
			t.Logf("%s：%s", argv[0], strings.TrimSpace(r.out))
		}
		got := parseRead(t, runLinearE2E(fp, apiKey, nil, "read", fp.docs, env.stageKey).out)
		if got.Priority == nil || *got.Priority != "P1" {
			t.Fatalf("期望优先级 P1，实际：%v", got.Priority)
		}
		it, err := env.lc.Issue(env.stageKey)
		must(t, err)
		eq(t, it.Priority, 2, "Linear 上是 High")
		if !slices.Contains(got.Labels, "Bug") || !slices.Contains(got.Labels, linearE2EModule) {
			t.Fatalf("期望读回 Bug 与模块 label，实际：%v", got.Labels)
		}
		t.Logf("read 回：priority=%s（Linear priority=%d，High） labels=%v", *got.Priority, it.Priority, got.Labels)

		r := runLinearE2E(fp, apiKey, nil, "kind", fp.docs, env.stageKey, "feature")
		eq(t, r.code, 0, r.err)
		got = parseRead(t, runLinearE2E(fp, apiKey, nil, "read", fp.docs, env.stageKey).out)
		if slices.Contains(got.Labels, "Bug") || !slices.Contains(got.Labels, "Feature") || !slices.Contains(got.Labels, linearE2EModule) {
			t.Fatalf("kind feature 后期望 Bug 已去、Feature 与模块 label 在，实际：%v", got.Labels)
		}
		t.Logf("kind feature 后 read 回 labels=%v", got.Labels)
	})

	t.Run("10_backlog_lists_C_not_D", func(t *testing.T) {
		cID, cKey := ensureLinearE2EIssue(t, env, linearE2EBacklogC)
		dID, dKey := ensureLinearE2EIssue(t, env, linearE2EBacklogD)
		env.rawSetStateAndLabels(t, cID, "Backlog", nil)
		env.rawSetStateAndLabels(t, dID, "Backlog", nil)
		if _, err := env.lc.Comment(dID, "还要你补：复现步骤（dyna e2e）"); err != nil {
			t.Fatalf("在 D 上写「还要你补」失败：%v", err)
		}

		r := runLinearE2E(fp, apiKey, nil, "backlog", fp.docs)
		eq(t, r.code, 0, r.err)
		var rows []issues.LinearBacklogRow
		must(t, json.Unmarshal([]byte(r.out), &rows))
		var keys []string
		for _, row := range rows {
			keys = append(keys, row.Number)
		}
		if !slices.Contains(keys, cKey) || slices.Contains(keys, dKey) {
			t.Fatalf("期望列出 C=%s、不列 D=%s，实际：%v", cKey, dKey, keys)
		}
		t.Logf("backlog：%v（C=%s 在，D=%s 不在）", keys, cKey, dKey)
	})

	t.Run("11_labels_reads_teams_and_writes_nothing", func(t *testing.T) {
		var sent []string
		recording := func(query string, vars map[string]any) ([]byte, error) {
			sent = append(sent, query)
			return do(query, vars)
		}
		bare := docsWith(t, nil, nil, "")
		r := runLinearE2E(bare, apiKey, recording, "labels", bare.docs, "--linear")
		eq(t, r.code, 0, r.err)
		var teams issues.LinearTeamsReport
		must(t, json.Unmarshal([]byte(r.out), &teams))
		if !slices.ContainsFunc(teams.Teams, func(x issues.LinearTeam) bool { return x.Key == linearE2ETeamKey }) {
			t.Fatalf("期望列出团队 %s，实际：%v", linearE2ETeamKey, teams.Teams)
		}

		r = runLinearE2E(bare, apiKey, recording, "labels", bare.docs, "--linear", "--team="+linearE2ETeamKey)
		eq(t, r.code, 0, r.err)
		var rep issues.LinearTeamReport
		must(t, json.Unmarshal([]byte(r.out), &rep))
		eq(t, rep.Team.Key, linearE2ETeamKey)
		if len(rep.States) == 0 || !slices.ContainsFunc(rep.Groups, func(g issues.LinearLabelGroup) bool { return g.Name == "idea-loop" }) {
			t.Fatalf("期望列出状态与 idea-loop 组，实际：%+v", rep)
		}
		for _, q := range sent {
			if strings.Contains(q, "mutation") {
				t.Fatalf("labels 不该写任何东西，发了：%s", q)
			}
		}
		t.Logf("labels 无团队：%v；--team=%s：%d 个状态，%d 个组，triageEnabled=%v，autoCloseParentIssues=%v，缺 %v，请求 %d 次、无 mutation",
			teams.Teams, linearE2ETeamKey, len(rep.States), len(rep.Groups), rep.TriageEnabled, rep.AutoCloseParentIssues, rep.Missing, len(sent))
	})
}
