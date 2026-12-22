package issues_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCrossStageHandoffRequiresCommittedDocumentsOnBothBackends(t *testing.T) {
	for _, backend := range []string{"github", "linear"} {
		t.Run(backend, func(t *testing.T) {
			tracker, id := multiTracker, "[5]"
			if backend == "linear" {
				tracker = linearStageTracker + multiTracker[len("# Issue tracker：GitHub\n"):]
				id = "[FA-5]"
			}
			p := docsWith(t, map[string]string{"retry": specText(sp{Issues: id})}, str(tracker), "")
			h := p.env["IDEA_LOOP_HOME"]
			gitAt(t, h, "init", "-q", "-b", "main")
			gitAt(t, h, "add", "-A")
			gitAt(t, h, "commit", "-qm", "initial")
			must(t, os.WriteFile(filepath.Join(p.docs, "note.md"), []byte("new doc"), 0o644))
			for _, command := range []string{"check", "set"} {
				var r result
				if backend == "github" {
					r = run(p, newFake(open(5, "status:triage")), command, p.docs, "todo", "5")
				} else {
					srv := newFakeLinearServer()
					srv.addIssue("FA-5", 5, "Retry", "Backlog", []string{"triage"})
					r = runLinear(p, newFake(), nil, srv, command, p.docs, "todo", "FA-5")
					eq(t, len(srv.updateCalls), 0)
				}
				refused(t, r, "dyna home commit")
			}
		})
	}
}

func TestCrossStageHandoffPushGateMatrix(t *testing.T) {
	for _, backend := range []string{"github", "linear"} {
		for _, transition := range [][2]string{{"triage", "todo"}, {"triage", "in-design"}, {"in-design", "todo"}, {"in-progress", "triage"}, {"in-progress", "in-design"}} {
			for _, command := range []string{"check", "set"} {
				t.Run(backend+"/"+transition[0]+"-"+transition[1]+"/"+command, func(t *testing.T) {
					tracker, id, number := multiTracker, "[5]", "5"
					if backend == "linear" {
						tracker = linearStageTracker + multiTracker[len("# Issue tracker：GitHub\n"):]
						id, number = "[FA-5]", "FA-5"
					}
					options := sp{Issues: id}
					if transition[1] == "in-design" {
						options.UI = "- 点重试"
					}
					if transition[0] == "in-design" {
						options.Freeze = true
					}
					p := docsWith(t, map[string]string{"retry": specText(options)}, str(tracker), "")
					h := p.env["IDEA_LOOP_HOME"]
					gitAt(t, h, "init", "-q", "-b", "main")
					must(t, os.WriteFile(filepath.Join(h, ".gitignore"), []byte(".tmp/\napi/\n"), 0o644))
					gitAt(t, h, "add", "-A")
					gitAt(t, h, "commit", "-qm", "initial")
					wt := filepath.Join(filepath.Dir(h), "issue-worktree")
					gitAt(t, h, "worktree", "add", "-qb", "issue/5-handoff", wt)
					p.docs = filepath.Join(wt, "projects", "example-app", "docs")
					invoke := func() result {
						if backend == "github" {
							f := newFake(open(5, "status:"+transition[0]))
							r := run(p, f, command, p.docs, transition[1], number)
							if r.code != 0 {
								eq(t, len(writes(f.calls)), 0)
							}
							return r
						}
						srv := newFakeLinearServer()
						state, labels := "Backlog", []string{"triage"}
						if transition[0] == "in-design" {
							labels = []string{"in-design"}
						}
						if transition[0] == "in-progress" {
							state, labels = "In Progress", []string{"coding"}
						}
						srv.addIssue("FA-5", 5, "Retry", state, labels)
						r := runLinear(p, newFake(), nil, srv, command, p.docs, transition[1], number)
						if r.code != 0 {
							eq(t, len(srv.updateCalls), 0)
						}
						return r
					}
					allow := func() {
						t.Helper()
						r := invoke()
						if r.code != 0 {
							t.Fatalf("expected allowed: %+v", r)
						}
					}
					for _, dir := range []string{".tmp", "api"} {
						must(t, os.MkdirAll(filepath.Join(wt, dir), 0o755))
						must(t, os.WriteFile(filepath.Join(wt, dir, "scratch"), []byte("ignored"), 0o644))
					}
					must(t, os.WriteFile(filepath.Join(wt, "outside.md"), []byte("unrelated"), 0o644))
					allow()
					note := filepath.Join(p.docs, "note.md")
					must(t, os.WriteFile(note, []byte("new doc"), 0o644))
					refused(t, invoke(), "dyna home commit")
					gitAt(t, wt, "add", note)
					refused(t, invoke(), "dyna home commit")
					gitAt(t, wt, "commit", "-qm", "doc")
					allow()
					must(t, os.WriteFile(note, []byte("changed"), 0o644))
					refused(t, invoke(), "dyna home commit")
					gitAt(t, wt, "add", note)
					gitAt(t, wt, "commit", "-qm", "update")
					must(t, os.Remove(note))
					refused(t, invoke(), "dyna home commit")
					gitAt(t, wt, "add", note)
					gitAt(t, wt, "commit", "-qm", "delete")
					remote := filepath.Join(filepath.Dir(h), "origin.git")
					gitAt(t, h, "init", "--bare", "-q", remote)
					gitAt(t, wt, "remote", "add", "origin", remote)
					refused(t, invoke(), "dyna git push")
					gitAt(t, wt, "push", "-qu", "origin", "HEAD")
					allow()
					must(t, os.WriteFile(note, []byte("next"), 0o644))
					gitAt(t, wt, "add", note)
					gitAt(t, wt, "commit", "-qm", "next")
					refused(t, invoke(), "dyna git push")
					gitAt(t, wt, "push", "-q", "origin", "HEAD")
					allow()
				})
			}
		}
	}
}

func TestCrossStageHandoffRequiresPushedHeadOnBothBackends(t *testing.T) {
	for _, backend := range []string{"github", "linear"} {
		t.Run(backend, func(t *testing.T) {
			tracker, id := multiTracker, "[5]"
			if backend == "linear" {
				tracker = linearStageTracker + multiTracker[len("# Issue tracker：GitHub\n"):]
				id = "[FA-5]"
			}
			p := docsWith(t, map[string]string{"retry": specText(sp{Issues: id})}, str(tracker), "")
			h := p.env["IDEA_LOOP_HOME"]
			gitAt(t, h, "init", "-q", "-b", "main")
			gitAt(t, h, "add", "-A")
			gitAt(t, h, "commit", "-qm", "initial")
			remote := filepath.Join(filepath.Dir(h), "origin.git")
			gitAt(t, h, "init", "--bare", "-q", remote)
			gitAt(t, h, "remote", "add", "origin", remote)
			invoke := func(command, target string, repair bool) result {
				args := []string{command, p.docs, target, "5"}
				if backend == "linear" {
					args[3] = "FA-5"
				}
				if repair {
					args = append(args, "--repair", "--comment=restore status")
				}
				if target == "canceled" {
					args = append(args, "--comment=out of scope")
				}
				if backend == "github" {
					return run(p, newFake(open(5, "status:triage")), args...)
				}
				srv := newFakeLinearServer()
				srv.addIssue("FA-5", 5, "Retry", "Backlog", []string{"triage"})
				return runLinear(p, newFake(), nil, srv, args...)
			}
			for _, command := range []string{"check", "set"} {
				refused(t, invoke(command, "todo", false), "dyna git push")
				if command == "set" {
					refused(t, invoke(command, "todo", true), "dyna git push")
				}
			}
			if r := invoke("check", "canceled", false); r.code != 0 {
				t.Fatalf("closing blocked: %+v", r)
			}
			gitAt(t, h, "push", "-qu", "origin", "HEAD")
			for _, command := range []string{"check", "set"} {
				if r := invoke(command, "todo", false); r.code != 0 {
					t.Fatalf("after push: %+v", r)
				}
			}
			gitAt(t, remote, "update-ref", "-d", "refs/heads/main")
			refused(t, invoke("check", "todo", false), "dyna git push")
		})
	}
}
