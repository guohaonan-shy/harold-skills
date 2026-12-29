package home_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// When a multi-repository project's issue closes, home's issue branch (where the issue's spec, design and tickets
// were committed) is merged into home's main branch and pushed: fast-forward when it can, a merge commit otherwise;
// a conflict in docs/spec/index.md only is settled by writing the index again from the specs, any other conflict
// stops with main where it was and the conflicting files named.

func envOf(w world) home.Env {
	return func(k string) string { return map[string]string{"IDEA_LOOP_HOME": w.home, "HOME": w.root}[k] }
}

const specDocs = "projects/example-app/docs"

func addSpec(t *testing.T, dir, slug string) {
	t.Helper()
	write(t, dir, specDocs+"/spec/"+slug+"/"+slug+".md", "---\ntitle: "+slug+"\nsummary: "+slug+" 的一句话\n---\n\n# "+slug+"\n")
	if err := spec.Reindex(filepath.Join(dir, specDocs)); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "spec "+slug)
}

func withOrigin(t *testing.T, w world) string {
	t.Helper()
	bare := filepath.Join(w.root, "home-origin.git")
	gitIn(t, w.root, "init", "-q", "--bare", "-b", "main", bare)
	gitIn(t, w.home, "remote", "add", "origin", bare)
	gitIn(t, w.home, "push", "-q", "-u", "origin", "main")
	return bare
}

func TestClosingMergesTheIssueBranchIntoHomesMainFastForwardAndPushes(t *testing.T) {
	w, wt := homeWorktree(t)
	bare := withOrigin(t, w)
	addSpec(t, wt, "cross")
	lines, err := home.MergeIssueBranch("example-app", 7, envOf(w))
	if err != nil {
		t.Fatal(err)
	}
	if gitIn(t, w.home, "rev-parse", "main") != gitIn(t, w.home, "rev-parse", "issue/7-cross") {
		t.Fatal("main is not the issue branch's commit:", lines)
	}
	if gitIn(t, bare, "rev-parse", "main") != gitIn(t, w.home, "rev-parse", "main") {
		t.Fatal("not pushed:", lines)
	}
	if !strings.Contains(readFile(t, filepath.Join(w.home, specDocs, "spec", "index.md")), "[[cross]]") {
		t.Fatal("index in home lacks the spec")
	}
	if !strings.Contains(strings.Join(lines, "\n"), "快进") {
		t.Fatal(lines)
	}
}

func TestClosingMakesAMergeCommitWhenHomesMainMovedOn(t *testing.T) {
	w, wt := homeWorktree(t)
	addSpec(t, wt, "cross")
	write(t, w.home, "memory/MEMORY.md", "- a memory\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "memory")
	lines, err := home.MergeIssueBranch("example-app", 7, envOf(w))
	if err != nil {
		t.Fatal(err)
	}
	parents := strings.Fields(gitIn(t, w.home, "log", "-1", "--format=%P", "main"))
	if len(parents) != 2 {
		t.Fatal("not a merge commit:", parents, lines)
	}
	if _, err := os.Stat(filepath.Join(w.home, specDocs, "spec", "cross", "cross.md")); err != nil {
		t.Fatal("the spec is not in home:", err)
	}
	if _, err := os.Stat(filepath.Join(w.home, "memory", "MEMORY.md")); err != nil {
		t.Fatal("main's own commit lost:", err)
	}
}

func TestAConflictInTheSpecIndexOnlyIsSettledByWritingTheIndexAgain(t *testing.T) {
	w, wt := homeWorktree(t)
	addSpec(t, wt, "cross")
	addSpec(t, w.home, "other") // main gets another spec meanwhile: both sides changed the index's table
	if _, err := home.MergeIssueBranch("example-app", 7, envOf(w)); err != nil {
		t.Fatal(err)
	}
	index := readFile(t, filepath.Join(w.home, specDocs, "spec", "index.md"))
	if !strings.Contains(index, "[[cross]]") || !strings.Contains(index, "[[other]]") || strings.Contains(index, "<<<<<<<") {
		t.Fatal(index)
	}
	if st := gitIn(t, w.home, "status", "--porcelain"); st != "" {
		t.Fatal("home left unclean:", st)
	}
	if len(strings.Fields(gitIn(t, w.home, "log", "-1", "--format=%P", "main"))) != 2 {
		t.Fatal("not merged")
	}
}

func TestAnyOtherConflictStopsWithMainUntouchedAndNamesTheFiles(t *testing.T) {
	w, wt := homeWorktree(t)
	write(t, wt, "projects/example-app/AGENTS.md", "# 分支上改的地图\n")
	gitIn(t, wt, "commit", "-q", "-am", "map on the branch")
	write(t, w.home, "projects/example-app/AGENTS.md", "# 主分支上改的地图\n")
	gitIn(t, w.home, "commit", "-q", "-am", "map on main")
	before := gitIn(t, w.home, "rev-parse", "main")
	_, err := home.MergeIssueBranch("example-app", 7, envOf(w))
	if err == nil || !strings.Contains(err.Error(), "projects/example-app/AGENTS.md") {
		t.Fatal("want a stop naming the file, got", err)
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("main moved")
	}
	if st := gitIn(t, w.home, "status", "--porcelain"); st != "" {
		t.Fatal("merge left half done:", st)
	}
}

func TestNoIssueBranchOfTheProjectMeansNothingToMerge(t *testing.T) {
	w, _ := homeWorktree(t)
	before := gitIn(t, w.home, "rev-parse", "main")
	lines, err := home.MergeIssueBranch("example-app", 8, envOf(w)) // #8 has no branch
	if err != nil || len(lines) != 0 {
		t.Fatal(lines, err)
	}
	lines, err = home.MergeIssueBranch("other-app", 7, envOf(w)) // issue/7-cross is example-app's
	if err != nil || len(lines) != 0 {
		t.Fatal(lines, err)
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("main moved")
	}
}

func TestAnIssueBranchLeftOnlyOnOriginIsMergedWhenItHoldsTheProjectsKnowledge(t *testing.T) {
	w, wt := homeWorktree(t)
	bare := withOrigin(t, w)
	addSpec(t, wt, "cross")
	gitIn(t, wt, "push", "-q", "origin", "issue/7-cross")
	gitIn(t, w.home, "worktree", "remove", wt)
	gitIn(t, w.home, "branch", "-D", "issue/7-cross") // a session cleaned up before the issue closed
	if _, err := home.MergeIssueBranch("other-app", 7, envOf(w)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(w.home, specDocs, "spec", "cross")); err == nil {
		t.Fatal("other-app's close merged example-app's branch")
	}
	lines, err := home.MergeIssueBranch("example-app", 7, envOf(w))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, filepath.Join(w.home, specDocs, "spec", "index.md")), "[[cross]]") {
		t.Fatal("not merged from origin:", lines)
	}
	if gitIn(t, bare, "rev-parse", "main") != gitIn(t, w.home, "rev-parse", "main") {
		t.Fatal("not pushed:", lines)
	}
}

func addLayerDoc(t *testing.T, dir, layer, rel, fm string) {
	t.Helper()
	write(t, dir, specDocs+"/"+layer+"/"+rel, fm)
	if _, err := home.WriteIndexes(filepath.Join(dir, specDocs), []string{layer}); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", layer+" "+rel)
}

func TestConflictInAnyAutoGeneratedLayerIndexIsRegenerated(t *testing.T) {
	cases := []struct {
		layer      string
		mainFile   string
		branchFile string
		mainFM     string
		branchFM   string
		wantMain   string
		wantBranch string
	}{
		{
			layer: "adr", mainFile: "0001-a.md", branchFile: "0002-b.md",
			mainFM:   "---\ntype: adr\nstatus: 生效\nsummary: a\n---\n",
			branchFM: "---\ntype: adr\nstatus: 生效\nsummary: b\n---\n",
			wantMain: "[[0001-a]]", wantBranch: "[[0002-b]]",
		},
		{
			layer: "raw", mainFile: "a.md", branchFile: "b.md",
			mainFM:   "---\ntype: raw\nsource_type: note\ncaptured: 2026-12-30\nsummary: a\n---\n",
			branchFM: "---\ntype: raw\nsource_type: note\ncaptured: 2026-12-30\nsummary: b\n---\n",
			wantMain: "[[a]]", wantBranch: "[[b]]",
		},
		{
			layer: "domain", mainFile: "a.md", branchFile: "b.md",
			mainFM:   "---\ntype: domain\nsummary: a\n---\n",
			branchFM: "---\ntype: domain\nsummary: b\n---\n",
			wantMain: "[[a]]", wantBranch: "[[b]]",
		},
		{
			layer: "reference", mainFile: "a.md", branchFile: "b.md",
			mainFM:   "---\ntype: reference\nsummary: a\n---\n",
			branchFM: "---\ntype: reference\nsummary: b\n---\n",
			wantMain: "[[a]]", wantBranch: "[[b]]",
		},
		{
			layer: "records", mainFile: "a.md", branchFile: "b.md",
			mainFM:   "---\ntype: record\nsummary: a\n---\n",
			branchFM: "---\ntype: record\nsummary: b\n---\n",
			wantMain: "[[a]]", wantBranch: "[[b]]",
		},
	}

	for _, tc := range cases {
		t.Run(tc.layer, func(t *testing.T) {
			w, wt := homeWorktree(t)
			addLayerDoc(t, wt, tc.layer, tc.branchFile, tc.branchFM)
			addLayerDoc(t, w.home, tc.layer, tc.mainFile, tc.mainFM)
			lines, err := home.MergeIssueBranch("example-app", 7, envOf(w))
			if err != nil {
				t.Fatalf("unexpected error for %s: %v", tc.layer, err)
			}
			index := readFile(t, filepath.Join(w.home, specDocs, tc.layer, "index.md"))
			if !strings.Contains(index, tc.wantMain) || !strings.Contains(index, tc.wantBranch) || strings.Contains(index, "<<<<<<<") {
				t.Fatalf("bad regenerated %s index:\n%s", tc.layer, index)
			}
			if !strings.Contains(strings.Join(lines, "\n"), "已重新生成") {
				t.Fatalf("missing regenerated message: %v", lines)
			}
			if st := gitIn(t, w.home, "status", "--porcelain"); st != "" {
				t.Fatal("home left unclean:", st)
			}
		})
	}
}

func TestLayerIndexConflictMixedWithOtherFileAbortsAndNamesOtherFile(t *testing.T) {
	w, wt := homeWorktree(t)
	addLayerDoc(t, wt, "raw", "b.md", "---\ntype: raw\nsource_type: note\ncaptured: 2026-12-30\nsummary: b\n---\n")
	write(t, wt, "projects/example-app/AGENTS.md", "# branch\n")
	gitIn(t, wt, "add", "projects/example-app/AGENTS.md")
	gitIn(t, wt, "commit", "-q", "-m", "branch map")
	addLayerDoc(t, w.home, "raw", "a.md", "---\ntype: raw\nsource_type: note\ncaptured: 2026-12-30\nsummary: a\n---\n")
	write(t, w.home, "projects/example-app/AGENTS.md", "# main\n")
	gitIn(t, w.home, "add", "projects/example-app/AGENTS.md")
	gitIn(t, w.home, "commit", "-q", "-m", "main map")
	before := gitIn(t, w.home, "rev-parse", "main")
	_, err := home.MergeIssueBranch("example-app", 7, envOf(w))
	if err == nil || !strings.Contains(err.Error(), "projects/example-app/AGENTS.md") {
		t.Fatalf("want stop naming non-index file, got: %v", err)
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("main moved")
	}
	if st := gitIn(t, w.home, "status", "--porcelain"); st != "" {
		t.Fatal("merge left unclean:", st)
	}
}

func TestMergeRefusesBranchWithConflictMarkersOnFastForwardAndMergeCommit(t *testing.T) {
	t.Run("fast-forward", func(t *testing.T) {
		w, wt := homeWorktree(t)
		write(t, wt, specDocs+"/raw/index.md", "# raw\n<<<<<<< HEAD\n=======\n>>>>>>> main\n")
		gitIn(t, wt, "add", "-A")
		gitIn(t, wt, "commit", "-q", "-m", "bad raw index")
		before := gitIn(t, w.home, "rev-parse", "main")
		_, err := home.MergeIssueBranch("example-app", 7, envOf(w))
		if err == nil || !strings.Contains(err.Error(), specDocs+"/raw/index.md:2、3、4") {
			t.Fatalf("want conflict marker refusal, got: %v", err)
		}
		if gitIn(t, w.home, "rev-parse", "main") != before {
			t.Fatal("main moved")
		}
	})

	t.Run("merge commit", func(t *testing.T) {
		w, wt := homeWorktree(t)
		write(t, wt, specDocs+"/raw/bad.md", "ok\n<<<<<<< HEAD\n=======\n>>>>>>> main\n")
		gitIn(t, wt, "add", "-A")
		gitIn(t, wt, "commit", "-q", "-m", "bad note")
		write(t, w.home, "memory/MEMORY.md", "- moved\n")
		gitIn(t, w.home, "add", "-A")
		gitIn(t, w.home, "commit", "-q", "-m", "main moved")
		before := gitIn(t, w.home, "rev-parse", "main")
		_, err := home.MergeIssueBranch("example-app", 7, envOf(w))
		if err == nil || !strings.Contains(err.Error(), specDocs+"/raw/bad.md:2、3、4") {
			t.Fatalf("want conflict marker refusal, got: %v", err)
		}
		if gitIn(t, w.home, "rev-parse", "main") != before {
			t.Fatal("main moved")
		}
	})

	t.Run("origin ahead does not move local main on refusal", func(t *testing.T) {
		w, wt := homeWorktree(t)
		bare := withOrigin(t, w)
		peer := filepath.Join(w.root, "peer-home")
		gitIn(t, w.root, "clone", "-q", bare, peer)
		write(t, peer, "peer.md", "from peer\n")
		gitIn(t, peer, "add", "peer.md")
		gitIn(t, peer, "commit", "-q", "-m", "peer commit")
		gitIn(t, peer, "push", "-q", "origin", "main")
		peerTip := gitIn(t, bare, "rev-parse", "main")

		write(t, wt, specDocs+"/raw/index.md", "# raw\n<<<<<<< HEAD\n=======\n>>>>>>> main\n")
		gitIn(t, wt, "add", "-A")
		gitIn(t, wt, "commit", "-q", "-m", "bad raw index")
		before := gitIn(t, w.home, "rev-parse", "main")

		_, err := home.MergeIssueBranch("example-app", 7, envOf(w))
		if err == nil || !strings.Contains(err.Error(), specDocs+"/raw/index.md:2、3、4") {
			t.Fatalf("want conflict marker refusal, got: %v", err)
		}
		if got := gitIn(t, w.home, "rev-parse", "main"); got != before {
			t.Fatalf("local main moved from %s to %s", before, got)
		}
		if _, err := os.Stat(filepath.Join(w.home, "peer.md")); err == nil {
			t.Fatal("peer.md appeared in local home worktree")
		}
		if gitIn(t, bare, "rev-parse", "main") != peerTip {
			t.Fatal("origin main moved")
		}
		if st := gitIn(t, w.home, "status", "--porcelain"); st != "" {
			t.Fatal("home left unclean:", st)
		}
	})
}

func TestMergeAbortsIfMainIndexHasConflictMarkersDuringRegeneration(t *testing.T) {
	w, wt := homeWorktree(t)
	addLayerDoc(t, wt, "raw", "b.md", "---\ntype: raw\nsource_type: note\ncaptured: 2026-12-30\nsummary: b\n---\n")
	write(t, w.home, specDocs+"/raw/a.md", "---\ntype: raw\nsource_type: note\ncaptured: 2026-12-30\nsummary: a\n---\n")
	write(t, w.home, specDocs+"/raw/index.md", "# raw\n\n| 文件 | source_type | captured | summary |\n|---|---|---|---|\n| [[a]] | note | 2026-12-30 | a |\n<<<<<<< HEAD\n=======\n>>>>>>> main\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "main has conflict markers in index")
	before := gitIn(t, w.home, "rev-parse", "main")
	_, err := home.MergeIssueBranch("example-app", 7, envOf(w))
	if err == nil || !strings.Contains(err.Error(), "6、7、8") || !strings.Contains(err.Error(), "冲突标记") {
		t.Fatalf("want regeneration conflict marker refusal, got: %v", err)
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("main moved")
	}
	if st := gitIn(t, w.home, "status", "--porcelain"); st != "" {
		t.Fatal("merge left unclean:", st)
	}
}
