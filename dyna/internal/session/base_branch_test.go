//go:build unix

package session_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

func (w *world) dynaWithIO(cwd string, setup func(*app.IO), args ...string) outcome {
	var out, errb bytes.Buffer
	io := app.IO{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errb,
		Env:    func(k string) string { return w.env[k] },
		Cwd:    cwd,
	}
	if setup != nil {
		setup(&io)
	}
	code := app.Run(args, io)
	return outcome{out.String(), errb.String(), code}
}

type fakeSessionGH struct {
	repo          string
	defaultBranch string
	parentByNum   map[int]int
	prs           []map[string]any
	branches      []string
	failOn        string
}

func (f *fakeSessionGH) run(args []string) (string, error) {
	joined := strings.Join(args, " ")
	if f.failOn != "" && strings.Contains(joined, f.failOn) {
		return "", fmt.Errorf("simulated remote failure on %s", joined)
	}
	if len(args) >= 2 && args[0] == "api" {
		p := args[1]
		if p == "repos/"+f.repo {
			def := f.defaultBranch
			if def == "" {
				def = "main"
			}
			b, _ := json.Marshal(map[string]string{"default_branch": def})
			return string(b), nil
		}
		if strings.HasPrefix(p, "repos/"+f.repo+"/issues/") {
			var n int
			fmt.Sscanf(strings.TrimPrefix(p, "repos/"+f.repo+"/issues/"), "%d", &n)
			m := map[string]any{
				"number":         n,
				"title":          fmt.Sprintf("issue %d", n),
				"state":          "open",
				"repository_url": "https://api.github.com/repos/" + f.repo,
			}
			if par := f.parentByNum[n]; par != 0 {
				m["parent_issue_url"] = fmt.Sprintf("https://api.github.com/repos/%s/issues/%d", f.repo, par)
			}
			b, _ := json.Marshal(m)
			return string(b), nil
		}
		if pfx, ok := strings.CutPrefix(p, "repos/"+f.repo+"/git/matching-refs/heads/"); ok {
			rows := []map[string]string{}
			for _, br := range f.branches {
				if strings.HasPrefix(br, pfx) {
					rows = append(rows, map[string]string{"ref": "refs/heads/" + br})
				}
			}
			b, _ := json.Marshal(rows)
			return string(b), nil
		}
	}
	if len(args) >= 2 && args[0] == "pr" && args[1] == "list" {
		rows := f.prs
		if rows == nil {
			rows = []map[string]any{}
		}
		b, _ := json.Marshal(rows)
		return string(b), nil
	}
	return "", fmt.Errorf("unexpected gh call: %v", args)
}

func TestOpenOverridesDefaultBaseWithParentIntegrationBranchForSingleRepoGitHub(t *testing.T) {
	cases := []struct {
		name     string
		baseFlag string
		devBase  string
		wantBase string
	}{
		{name: "omit base uses parent integration branch", baseFlag: "", wantBase: "origin/issue/100-epic"},
		{name: "origin/main overridden", baseFlag: "origin/main", wantBase: "origin/issue/100-epic"},
		{name: "main overridden", baseFlag: "main", wantBase: "origin/issue/100-epic"},
		{name: "custom base preserved", baseFlag: "feat/custom", wantBase: "feat/custom"},
		{name: "dev baseBranch origin/develop overridden", baseFlag: "origin/develop", devBase: "develop", wantBase: "origin/issue/100-epic"},
		{name: "non-dev base origin/main preserved when dev base is develop", baseFlag: "origin/main", devBase: "develop", wantBase: "origin/main"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := orcaWorld(t)
			homeDir, clone := projectHome(t, w, false)
			if tc.devBase != "" {
				write(t, filepath.Join(homeDir, "projects/app/DEVELOPMENT.md"), "# 开发\n\n## 分支\n\n- 基准分支：`"+tc.devBase+"`\n")
			}
			w.answer("worktree-create", map[string]any{"worktree": orcaRow("/ws/101-sub", "issue/101-sub", "101-sub", "todo")}, 0)

			gh := &fakeSessionGH{
				repo:        "acme/app",
				parentByNum: map[int]int{101: 100},
				prs: []map[string]any{
					{
						"number":      500,
						"title":       "Epic rollup",
						"body":        "Refs acme/app#100",
						"state":       "OPEN",
						"isDraft":     true,
						"headRefName": "issue/100-epic",
						"baseRefName": "main",
					},
				},
			}

			argv := []string{"session", "open", "--project", "app", "--name", "101-sub", "--branch", "issue/101-sub", "--issue", "101", "--json"}
			if tc.baseFlag != "" {
				argv = append(argv, "--base", tc.baseFlag)
			}
			r := w.dynaWithIO(noCwd, func(io *app.IO) {
				io.GH = func(string) issues.GH { return gh.run }
			}, argv...)
			if r.code != 0 {
				t.Fatalf("code=%d stderr=%s", r.code, r.stderr)
			}
			got := strings.Join(createCall(t, w), " ")
			if !strings.Contains(got, "--repo path:"+clone+" ") {
				t.Fatalf("wrong repo: %s", got)
			}
			if !strings.Contains(got, "--base-branch "+tc.wantBase+" ") {
				t.Fatalf("got %q, want --base-branch %s", got, tc.wantBase)
			}
		})
	}
}

func TestOpenOverridesDefaultBaseWithParentIntegrationBranchForSingleRepoLinear(t *testing.T) {
	for _, issueArg := range []string{"FA-101", "https://linear.app/test-org/issue/FA-101/sub-task"} {
		t.Run(issueArg, func(t *testing.T) {
			w := orcaWorld(t)
			homeDir, _ := projectHome(t, w, false)
			write(t, filepath.Join(homeDir, "projects/app/ISSUE_TRACKER.md"), "# Issue tracker：Linear\n\n团队：`FA`\n")
			w.answer("worktree-create", map[string]any{"worktree": orcaRow("/ws/fa-101", "issue/fa-101-sub", "fa-101", "todo")}, 0)

			gh := &fakeSessionGH{
				repo:     "acme/app",
				branches: []string{"issue/fa-100-epic"},
			}
			linearGQL := func(query string, vars map[string]any) ([]byte, error) {
				id, _ := vars["id"].(string)
				if id != "FA-101" {
					return nil, fmt.Errorf("unexpected linear issue id %q", id)
				}
				return []byte(`{"data":{"issue":{"id":"id-101","identifier":"FA-101","number":101,"title":"sub","state":{"id":"s1","name":"Todo","type":"unstarted"},"labels":{"nodes":[]},"parent":{"id":"id-100","identifier":"FA-100"}}}}`), nil
			}

			r := w.dynaWithIO(noCwd, func(io *app.IO) {
				io.GH = func(string) issues.GH { return gh.run }
				io.LinearGraphQL = linearGQL
			}, "session", "open", "--project", "app", "--name", "fa-101", "--branch", "issue/fa-101-sub", "--issue", issueArg, "--base", "origin/main", "--json")
			if r.code != 0 {
				t.Fatalf("code=%d stderr=%s", r.code, r.stderr)
			}
			got := strings.Join(createCall(t, w), " ")
			if !strings.Contains(got, "--base-branch origin/issue/fa-100-epic ") {
				t.Fatalf("got %q, want --base-branch origin/issue/fa-100-epic", got)
			}
		})
	}
}

func TestOpenFailsClosedOnAmbiguousParentBranchesOrRemoteError(t *testing.T) {
	t.Run("multiple matching parent branches without rollup PR", func(t *testing.T) {
		w := orcaWorld(t)
		projectHome(t, w, false)
		gh := &fakeSessionGH{
			repo:        "acme/app",
			parentByNum: map[int]int{101: 100},
			branches:    []string{"issue/100-a", "issue/100-b"},
		}

		r := w.dynaWithIO(noCwd, func(io *app.IO) {
			io.GH = func(string) issues.GH { return gh.run }
		}, "session", "open", "--project", "app", "--name", "101-sub", "--branch", "issue/101-sub", "--issue", "101", "--base", "origin/main", "--json")
		if r.code == 0 {
			t.Fatalf("expected non-zero exit on ambiguous parent branches, got stdout=%s", r.stdout)
		}
		if !strings.Contains(r.stderr, "多条父集成分支") {
			t.Fatalf("expected ambiguity error, got stderr=%s", r.stderr)
		}
		if len(w.calls()) != 0 {
			t.Fatalf("orca must not be called when base resolution fails: %q", w.calls())
		}
	})

	t.Run("remote query error fails closed", func(t *testing.T) {
		w := orcaWorld(t)
		projectHome(t, w, false)
		gh := &fakeSessionGH{
			repo:        "acme/app",
			parentByNum: map[int]int{101: 100},
			failOn:      "matching-refs",
		}

		r := w.dynaWithIO(noCwd, func(io *app.IO) {
			io.GH = func(string) issues.GH { return gh.run }
		}, "session", "open", "--project", "app", "--name", "101-sub", "--branch", "issue/101-sub", "--issue", "101", "--json")
		if r.code == 0 {
			t.Fatalf("expected non-zero exit on remote error, got stdout=%s", r.stdout)
		}
		if len(w.calls()) != 0 {
			t.Fatalf("orca must not be called when remote query fails: %q", w.calls())
		}
	})
}

func TestOpenMultiRepoWithIssueStaysOnHomeAndDoesNotQueryGitHub(t *testing.T) {
	w := orcaWorld(t)
	homeDir, _ := projectHome(t, w, true)
	w.answer("worktree-create", map[string]any{"worktree": orcaRow("/ws/101-multi", "issue/101-multi", "101-multi", "todo")}, 0)

	r := w.dynaWithIO(noCwd, func(io *app.IO) {
		io.GH = func(string) issues.GH {
			return func(args []string) (string, error) {
				return "", fmt.Errorf("gh should not be called for multi-repo: %v", args)
			}
		}
	}, "session", "open", "--project", "app", "--name", "101-multi", "--branch", "issue/101-multi", "--issue", "101", "--json")
	if r.code != 0 {
		t.Fatalf("code=%d stderr=%s", r.code, r.stderr)
	}
	got := strings.Join(createCall(t, w), " ")
	if !strings.Contains(got, "--repo path:"+homeDir+" ") || !strings.Contains(got, "--branch issue/101-multi --base-branch main ") {
		t.Fatalf("unexpected create call: %s", got)
	}
}
