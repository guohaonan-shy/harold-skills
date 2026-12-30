package home_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Ported from idea-loop/scripts/project-map.test.mjs (`commit`), then the two guards `home commit` gained: a
// slug two files of docs/ share, and a [[…]] that points at no file.

func TestCommitTakesOnlyTheListedFiles(t *testing.T) { // "commit: two files written and a third staged by another session…"
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/spec/a.md", "x\n")
	write(t, w.home, docsRel+"/spec/b.md", "x\n")
	write(t, w.home, docsRel+"/other-session.md", "x\n")
	gitIn(t, w.home, "add", docsRel+"/other-session.md")
	w.run(w.home, "home", "commit", "docs(spec): a", docsRel+"/spec/a.md").ok(t)
	if got := filesOf(t, w.home, "HEAD"); len(got) != 1 || got[0] != docsRel+"/spec/a.md" {
		t.Fatal(got)
	}
	if subjects(t, w.home)[0] != "docs(spec): a" {
		t.Fatal(subjects(t, w.home))
	}
	if got := gitIn(t, w.home, "diff", "--cached", "--name-only"); got != docsRel+"/other-session.md" {
		t.Fatal("the other session's staged file stays staged:", got)
	}
	if got := gitIn(t, w.home, "ls-files", "--others", "--exclude-standard"); got != docsRel+"/spec/b.md" {
		t.Fatal("the unlisted file stays untracked:", got)
	}
}

func TestCommitPathsAreRelativeToCwdAbsoluteWorkAndADeletionIsCommitted(t *testing.T) { // "commit: paths are relative to where it is run…"
	w := moved(t, opts{})
	docs := filepath.Join(w.home, docsRel)
	write(t, w.home, docsRel+"/gone.md", "x\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "add gone")
	if err := os.Remove(filepath.Join(docs, "gone.md")); err != nil {
		t.Fatal(err)
	}
	write(t, w.home, docsRel+"/new.md", "a different text, so git does not call this a rename\n")
	w.run(docs, "home", "commit", "tidy", "gone.md", filepath.Join(docs, "new.md")).ok(t)
	got := filesOf(t, w.home, "HEAD")
	if len(got) != 2 || got[0] != docsRel+"/gone.md" || got[1] != docsRel+"/new.md" {
		t.Fatal(got)
	}
	if s := gitIn(t, w.home, "status", "--porcelain"); s != "" {
		t.Fatal(s)
	}
}

func TestCommitOfAFileOutsideHomeIsRefusedAndNothingIsCommitted(t *testing.T) { // "commit: a file outside home is refused…"
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/inside.md", "x\n")
	before := gitIn(t, w.home, "rev-parse", "HEAD")
	for _, bad := range []string{filepath.Join(w.root, "code", "example-app", "README.md"), "../outside.md", filepath.Join(w.root, "home-evil", "x.md")} {
		r := w.run(w.home, "home", "commit", "nope", docsRel+"/inside.md", bad)
		if r.code == 0 || !strings.Contains(r.err, "不在 home") {
			t.Errorf("%s: %+v", bad, r)
		}
	}
	if gitIn(t, w.home, "rev-parse", "HEAD") != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
		t.Fatal("something was committed or staged")
	}
}

func TestCommitWithoutAMessageOrFilesIsRefused(t *testing.T) { // "commit without a message or without files: refused"
	w := moved(t, opts{})
	if w.run(w.home, "home", "commit").code == 0 || w.run(w.home, "home", "commit", "only a message").code == 0 {
		t.Fatal("accepted")
	}
}

func TestCommitOfAFileWithNoChangeMakesNoCommitAndExitsZero(t *testing.T) { // "commit: a listed file with no change…"
	w := moved(t, opts{})
	before := gitIn(t, w.home, "rev-parse", "HEAD")
	r := w.run(w.home, "home", "commit", "nothing", docsRel+"/index.md").ok(t)
	if gitIn(t, w.home, "rev-parse", "HEAD") != before || !strings.Contains(r.out, "没有改动") {
		t.Fatal(r.out)
	}
}

func TestCommitInAHomeWithoutOriginDoesNotComplainAboutPushing(t *testing.T) { // "commit: home without an origin…"
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/a.md", "x\n")
	r := w.run(w.home, "home", "commit", "a", docsRel+"/a.md").ok(t)
	if strings.Contains(r.out, "没推上去") || subjects(t, w.home)[0] != "a" {
		t.Fatal(r.out)
	}
}

func TestCommitWithAnOriginThatCannotBeReachedSaysSoAndKeepsTheCommit(t *testing.T) { // "commit: home with an origin that cannot be reached…"
	w := moved(t, opts{})
	gitIn(t, w.home, "remote", "add", "origin", filepath.Join(w.root, "no-such-remote.git"))
	write(t, w.home, docsRel+"/a.md", "x\n")
	r := w.run(w.home, "home", "commit", "a", docsRel+"/a.md").ok(t)
	if !strings.Contains(r.out, "home 没推上去：") || subjects(t, w.home)[0] != "a" {
		t.Fatal(r.out)
	}
}

func bareRemote(t *testing.T, w world) string {
	remote := filepath.Join(w.root, "remote.git")
	gitIn(t, w.root, "init", "-q", "--bare", "-b", "main", remote)
	gitIn(t, w.home, "remote", "add", "origin", remote)
	return remote
}

func TestCommitPushesToAnOriginThatIsStillEmpty(t *testing.T) { // "commit: home with a working origin that is still empty: pushed"
	w := moved(t, opts{})
	remote := bareRemote(t, w)
	write(t, w.home, docsRel+"/a.md", "x\n")
	r := w.run(w.home, "home", "commit", "a", docsRel+"/a.md").ok(t)
	if strings.Contains(r.out, "没推上去") || subjects(t, remote, "main")[0] != "a" {
		t.Fatal(r.out)
	}
}

func TestCommitRebasesOnAMovedRemoteAndKeepsAnotherSessionsStagedFile(t *testing.T) { // "commit: the remote moved on meanwhile…"
	w := moved(t, opts{})
	remote := bareRemote(t, w)
	gitIn(t, w.home, "push", "-q", "-u", "origin", "main")
	other := filepath.Join(w.root, "other-device")
	gitIn(t, w.root, "clone", "-q", remote, other)
	write(t, other, docsRel+"/from-other-device.md", "x\n")
	gitIn(t, other, "add", "-A")
	gitIn(t, other, "commit", "-q", "-m", "other device")
	gitIn(t, other, "push", "-q", "origin", "main")

	write(t, w.home, docsRel+"/a.md", "x\n")
	write(t, w.home, docsRel+"/other-session.md", "x\n")
	gitIn(t, w.home, "add", docsRel+"/other-session.md")
	r := w.run(w.home, "home", "commit", "a", docsRel+"/a.md").ok(t)
	if strings.Contains(r.out, "没推上去") {
		t.Fatal(r.out)
	}
	if got := subjects(t, remote, "main"); got[0] != "a" || got[1] != "other device" {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(w.home, docsRel, "from-other-device.md")); err != nil {
		t.Fatal("the other device's file did not arrive")
	}
	if got := gitIn(t, w.home, "diff", "--cached", "--name-only"); got != docsRel+"/other-session.md" {
		t.Fatal(got)
	}
}

func TestCommitRetriesOnceOnAHeldIndexLock(t *testing.T) { // "commit: a held index.lock that is gone within a second…", "…that stays…"
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/a.md", "x\n")
	lock := filepath.Join(w.home, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = os.Remove(lock)
	}()
	w.run(w.home, "home", "commit", "a", docsRel+"/a.md").ok(t)
	if subjects(t, w.home)[0] != "a" {
		t.Fatal("not committed after the lock went")
	}

	write(t, w.home, docsRel+"/b.md", "x\n")
	before := gitIn(t, w.home, "rev-parse", "HEAD")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := w.run(w.home, "home", "commit", "b", docsRel+"/b.md")
	_ = os.Remove(lock)
	if r.code == 0 || !strings.Contains(r.err, "index.lock") || gitIn(t, w.home, "rev-parse", "HEAD") != before {
		t.Fatalf("%+v", r)
	}
}

func TestCommitInAHomeThatIsNotAGitRepositoryIsRefused(t *testing.T) { // "commit: a home that is not a git repository: refused"
	root := realDir(t)
	home := filepath.Join(root, "home")
	write(t, home, "a.md", "x\n")
	w := world{root: root, home: home, code: root}
	r := w.run(home, "home", "commit", "a", "a.md")
	if r.code == 0 || !strings.Contains(r.err, "不是 git 仓库") {
		t.Fatalf("%+v", r)
	}
}

// ---- the guards ----

func commitCount(t *testing.T, dir string) string {
	return gitIn(t, dir, "rev-list", "--count", "HEAD")
}

func TestCommitRefusesAFileThatLinksToADeletedSlugAndListsFileLineAndSlug(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/spec/a/a.md", "---\nsummary: 一份\n---\n\n正文。\n\n看这里 [[deleted-slug]] 已经没有了。\n")
	before := commitCount(t, w.home)
	r := w.run(w.home, "home", "commit", "docs: a", docsRel+"/spec/a/a.md")
	if r.code != 1 || r.out != "" {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"home commit 拒绝", docsRel + "/spec/a/a.md:7", "[[deleted-slug]]", "下一条：", "dyna home commit"} {
		if !strings.Contains(r.err, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.err)
		}
	}
	if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
		t.Fatal("a commit or a staged file came out of a refusal")
	}
	// the link fixed: the same command goes through
	write(t, w.home, docsRel+"/spec/a/a.md", "---\nsummary: 一份\n---\n\n看这里 [[index]]。\n")
	w.run(w.home, "home", "commit", "docs: a", docsRel+"/spec/a/a.md").ok(t)
}

func TestCommitFindsADeadLinkInAFileThatIsNotTheListedOne(t *testing.T) { // deleting a file leaves the others' links dead
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/adr/0001-x.md", "见 [[0002-y]]。\n")
	write(t, w.home, docsRel+"/adr/0002-y.md", "y\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "two adrs")
	if err := os.Remove(filepath.Join(w.home, docsRel, "adr", "0002-y.md")); err != nil {
		t.Fatal(err)
	}
	r := w.run(w.home, "home", "commit", "rm y", docsRel+"/adr/0002-y.md")
	if r.code != 1 || !strings.Contains(r.err, docsRel+"/adr/0001-x.md:1  [[0002-y]]") {
		t.Fatalf("%+v", r)
	}
	if gitIn(t, w.home, "log", "-1", "--format=%s") != "two adrs" {
		t.Fatal("committed anyway")
	}
}

func TestCommitRefusesTwoFilesWithTheSameSlug(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/adr/same-name.md", "y\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "the first one")
	write(t, w.home, docsRel+"/raw/same-name.md", "x\n")
	before := commitCount(t, w.home)
	r := w.run(w.home, "home", "commit", "dup", docsRel+"/raw/same-name.md")
	if r.code != 1 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"slug 重名", "same-name", docsRel + "/raw/same-name.md", docsRel + "/adr/same-name.md"} {
		if !strings.Contains(r.err, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.err)
		}
	}
	if commitCount(t, w.home) != before {
		t.Fatal("committed anyway")
	}
}

func TestCommitDoesNotCountTicketsAndIndexFilesAsSharingASlug(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/spec/one/tickets/01-first.md", "# 01\n")
	write(t, w.home, docsRel+"/spec/two/tickets/01-first.md", "# 01\n")
	write(t, w.home, docsRel+"/spec/index.md", "# spec\n")
	write(t, w.home, docsRel+"/adr/index.md", "# adr\n")
	w.run(w.home, "home", "commit", "tickets", docsRel+"/spec/one/tickets/01-first.md", docsRel+"/spec/two/tickets/01-first.md", docsRel+"/spec/index.md", docsRel+"/adr/index.md").ok(t)
}

func TestCommitDoesNotCountLinksInInlineCodeOrCodeBlocks(t *testing.T) { // ADR 0042: formats shown as examples are not links
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/raw/x.md", "写成 `[[<basename>]]` 这样。\n\n```\n[[not-a-file]]\n```\n\n  ~~~md\n  [[also-not]]\n  ~~~\n\n``两个 `[[tick]]` 反引号``\n\n[[index]] 和 [[index|别名]] 和 [[index#段]]。\n")
	w.run(w.home, "home", "commit", "examples", docsRel+"/raw/x.md").ok(t)
}

func TestCommitStillChecksLinksInFrontmatter(t *testing.T) { // ADR 0042: a "[[…]]" in frontmatter is a real link
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/raw/x.md", "---\nrelated: [\"[[missing]]\"]\n---\nbody\n")
	r := w.run(w.home, "home", "commit", "fm", docsRel+"/raw/x.md")
	if r.code != 1 || !strings.Contains(r.err, docsRel+"/raw/x.md:2  [[missing]]") {
		t.Fatalf("%+v", r)
	}
}

func TestCommitOfAFileOutsideDocsIsNotHeldUpByTheDocs(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/raw/broken.md", "[[nowhere]]\n")
	write(t, w.home, "projects/example-app/AGENTS.md", "# map\n")
	w.run(w.home, "home", "commit", "map", "projects/example-app/AGENTS.md").ok(t)
}

func TestCommitChecksOnlyTheDocsOfTheProjectsItsFilesBelongTo(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, "projects/other-app/docs/raw/broken.md", "[[nowhere]]\n")
	write(t, w.home, docsRel+"/raw/fine.md", "x\n")
	w.run(w.home, "home", "commit", "fine", docsRel+"/raw/fine.md").ok(t)
}

func TestAttachmentLinksResolveToAFileOfThatName(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/design/shot.png", "png")
	write(t, w.home, docsRel+"/raw/x.md", "![[shot.png]] 和 [[design/shot.png]]\n")
	w.run(w.home, "home", "commit", "img", docsRel+"/raw/x.md", docsRel+"/design/shot.png").ok(t) // the attachment is in scope once listed
	write(t, w.home, docsRel+"/raw/y.md", "![[lost.png]]\n")
	if r := w.run(w.home, "home", "commit", "img", docsRel+"/raw/y.md"); r.code != 1 || !strings.Contains(r.err, "[[lost.png]]") {
		t.Fatalf("%+v", r)
	}
}

// A path above docs/ (the project directory, projects/) takes docs/ in with it, so docs/ is checked too
// (2026-11-26: `home commit <msg> ~/home/projects/<name>` pushed 389 files with 39 dead links past the guard).
func TestCommitOfADirectoryAboveDocsStillChecksDocs(t *testing.T) {
	for _, dir := range []string{"projects/example-app", "projects"} {
		t.Run(dir, func(t *testing.T) {
			w := moved(t, opts{})
			write(t, w.home, docsRel+"/spec/a/a.md", "见 [[deleted-slug]]。\n")
			before := commitCount(t, w.home)
			r := w.run(w.home, "home", "commit", "migrate", filepath.Join(w.home, dir))
			if r.code != 1 || !strings.Contains(r.err, docsRel+"/spec/a/a.md:1  [[deleted-slug]]") {
				t.Fatalf("%+v", r)
			}
			if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
				t.Fatal("a commit or a staged file came out of a refusal")
			}
		})
	}
}

// A file of the project outside docs/ does not take docs/ in, so a dead link there does not hold it up.
func TestCommitOfAProjectFileOutsideDocsDoesNotCheckDocs(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/spec/a/a.md", "见 [[deleted-slug]]。\n")
	write(t, w.home, "projects/example-app/memory/MEMORY.md", "x\n")
	w.run(w.home, "home", "commit", "memory", "projects/example-app/memory/MEMORY.md").ok(t)
}

// ---- the scope of the guards: the files docs/ will hold once this commit is made ----

// writeCanvasProcessFiles leaves the same-named process files that uiux-design writes: untracked.
func writeCanvasProcessFiles(t *testing.T, w world) {
	t.Helper()
	tmp := docsRel + "/design/tmp"
	write(t, w.home, tmp+"/a/canvas/work/round-1/notes.md", "round 1\n")
	write(t, w.home, tmp+"/a/canvas/work/round-2/notes.md", "round 2\n")
	write(t, w.home, tmp+"/b/intent.md", "b\n")
	write(t, w.home, tmp+"/c/intent.md", "c\n")
}

func TestCommitIgnoresUntrackedSameNamedCanvasProcessFiles(t *testing.T) {
	w := moved(t, opts{})
	writeCanvasProcessFiles(t, w)
	write(t, w.home, docsRel+"/spec/new/new.md", "---\nsummary: 新\n---\n\n见 [[index]]。\n")
	w.run(w.home, "home", "commit", "docs(spec): new", docsRel+"/spec/new/new.md").ok(t)
	if got := filesOf(t, w.home, "HEAD"); len(got) != 1 || got[0] != docsRel+"/spec/new/new.md" {
		t.Fatal(got)
	}
}

func TestCommitIgnoresCanvasProcessFilesOfADirectoryTheHomeIgnores(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, ".gitignore", docsRel+"/design/tmp/\n")
	writeCanvasProcessFiles(t, w)
	write(t, w.home, docsRel+"/spec/new/new.md", "---\nsummary: 新\n---\n\n见 [[index]]。\n")
	w.run(w.home, "home", "commit", "docs(spec): new", docsRel+"/spec/new/new.md").ok(t)
	// listing the project directory takes the ignored files in no more than git add does
	write(t, w.home, docsRel+"/spec/new2/new2.md", "x\n")
	w.run(w.home, "home", "commit", "docs(spec): new2", filepath.Join(w.home, "projects/example-app/docs")).ok(t)
	for _, f := range filesOf(t, w.home, "HEAD") {
		if strings.Contains(f, "/design/tmp/") {
			t.Fatal("an ignored file was committed:", f)
		}
	}
}

func TestCommitRefusesAListedFileThatSharesASlugWithATrackedOne(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/adr/same-name.md", "y\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "the first one")
	write(t, w.home, docsRel+"/raw/same-name.md", "x\n")
	r := w.run(w.home, "home", "commit", "dup", docsRel+"/raw/same-name.md")
	if r.code != 1 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"slug 重名", docsRel + "/raw/same-name.md", docsRel + "/adr/same-name.md"} {
		if !strings.Contains(r.err, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.err)
		}
	}
}

func TestCommitOfADirectoryRefusesTwoUntrackedFilesOfTheSameSlugInIt(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/raw/topic/one/same.md", "1\n")
	write(t, w.home, docsRel+"/raw/topic/two/same.md", "2\n")
	before := commitCount(t, w.home)
	r := w.run(w.home, "home", "commit", "topic", filepath.Join(w.home, docsRel, "raw/topic"))
	if r.code != 1 || !strings.Contains(r.err, docsRel+"/raw/topic/one/same.md") || !strings.Contains(r.err, docsRel+"/raw/topic/two/same.md") {
		t.Fatalf("%+v", r)
	}
	if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
		t.Fatal("a commit or a staged file came out of a refusal")
	}
}

func TestCommitTreatsAFileOnlyInTheWorkTreeAndNotListedAsNoLinkTarget(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/spec/a/a.md", "见 [[index]]。\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "a")
	write(t, w.home, docsRel+"/spec/a/a.md", "见 [[index]] 和 [[draft]]。\n")
	write(t, w.home, docsRel+"/raw/draft.md", "草稿\n")
	r := w.run(w.home, "home", "commit", "a", docsRel+"/spec/a/a.md")
	if r.code != 1 || !strings.Contains(r.err, docsRel+"/spec/a/a.md:1  [[draft]]") {
		t.Fatalf("%+v", r)
	}
	// the linked file listed with it: it goes through
	w.run(w.home, "home", "commit", "a and draft", docsRel+"/spec/a/a.md", docsRel+"/raw/draft.md").ok(t)
}

func TestCommitResolvesAnAttachmentLinkOnlyToATrackedOrListedFile(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/design/shot.png", "png")
	write(t, w.home, docsRel+"/raw/x.md", "![[shot.png]]\n")
	r := w.run(w.home, "home", "commit", "img", docsRel+"/raw/x.md")
	if r.code != 1 || !strings.Contains(r.err, "[[shot.png]]") {
		t.Fatalf("%+v", r)
	}
	w.run(w.home, "home", "commit", "img", docsRel+"/raw/x.md", docsRel+"/design/shot.png").ok(t)
}

// ---- a tracked file this commit does not list is judged as HEAD holds it ----

// Another session edited a tracked index so that it links to a spec it has not committed yet (found 2026-11-29 in
// the real home: that session's work held up every other commit of the project).
func TestCommitReadsATrackedFileThatIsNotListedAsHeadHoldsIt(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/spec/index.md", "# spec\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "spec index")
	write(t, w.home, docsRel+"/spec/index.md", "# spec\n\n[[new-spec]]\n") // the other session's edit, not committed
	write(t, w.home, docsRel+"/spec/new-spec/new-spec.md", "新\n")          // and its new spec, not committed
	write(t, w.home, docsRel+"/raw/mine.md", "见 [[index]]。\n")
	w.run(w.home, "home", "commit", "mine", docsRel+"/raw/mine.md").ok(t)
	if got := filesOf(t, w.home, "HEAD"); len(got) != 1 || got[0] != docsRel+"/raw/mine.md" {
		t.Fatal(got)
	}
}

func TestCommitReadsAListedTrackedFileFromTheWorkTree(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/spec/index.md", "# spec\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "spec index")
	write(t, w.home, docsRel+"/spec/index.md", "# spec\n\n[[new-spec]]\n")
	write(t, w.home, docsRel+"/spec/new-spec/new-spec.md", "新\n")
	r := w.run(w.home, "home", "commit", "index", docsRel+"/spec/index.md")
	if r.code != 1 || !strings.Contains(r.err, docsRel+"/spec/index.md:3  [[new-spec]]") {
		t.Fatalf("%+v", r)
	}
	w.run(w.home, "home", "commit", "index", docsRel+"/spec/index.md", docsRel+"/spec/new-spec/new-spec.md").ok(t)
}

func TestCommitCountsAnUnlistedTrackedFileDeletedInTheWorkTreeAsStillThere(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/adr/0001-x.md", "见 [[0002-y]]。\n")
	write(t, w.home, docsRel+"/adr/0002-y.md", "y\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "two adrs")
	if err := os.Remove(filepath.Join(w.home, docsRel, "adr", "0002-y.md")); err != nil { // another session's deletion
		t.Fatal(err)
	}
	write(t, w.home, docsRel+"/raw/mine.md", "x\n")
	w.run(w.home, "home", "commit", "mine", docsRel+"/raw/mine.md").ok(t)
}

// ---- the spec index this commit takes in lists only the specs the commit holds (#551) ----

// specFile writes docs/spec/<slug>/<slug>.md with a summary.
func specFile(t *testing.T, w world, slug, summary string) {
	t.Helper()
	write(t, w.home, docsRel+"/spec/"+slug+"/"+slug+".md", "---\nsummary: "+summary+"\n---\n\n正文。\n")
}

func headText(t *testing.T, w world, rel string) string {
	t.Helper()
	return gitIn(t, w.home, "show", "HEAD:"+rel)
}

// Another session's spec is only on the disk; `dyna spec index` put it in the index all the same (home c6a141c put
// four such rows into a project's index). Committing my spec with the index leaves that row out of the commit.
func TestCommitOfTheSpecIndexLeavesOutSpecsTheCommitDoesNotHold(t *testing.T) {
	w := moved(t, opts{})
	specFile(t, w, "old", "已提交的")
	write(t, w.home, docsRel+"/spec/index.md", "# spec\n> 契约：写在表上面的字。\n\n| 文件 | summary |\n|---|---|\n| [[old]] | 已提交的 |\n\n表下面的字。\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "old spec")
	specFile(t, w, "theirs", "别的会话的草稿")
	specFile(t, w, "mine", "我的")
	w.run(w.home, "spec", "index", filepath.Join(w.home, docsRel)).ok(t)
	if idx := readFile(t, filepath.Join(w.home, docsRel, "spec/index.md")); !strings.Contains(idx, "[[theirs]]") {
		t.Fatal("spec index lists what the disk has:", idx)
	}
	r := w.run(w.home, "home", "commit", "docs(spec): 起草 mine", docsRel+"/spec/mine/mine.md", docsRel+"/spec/index.md").ok(t)
	got := headText(t, w, docsRel+"/spec/index.md")
	for _, want := range []string{"| [[mine]] | 我的 |", "| [[old]] | 已提交的 |", "> 契约：写在表上面的字。", "表下面的字。"} {
		if !strings.Contains(got, want) {
			t.Errorf("the committed index lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "theirs") {
		t.Fatal("the committed index lists a spec the commit does not hold:\n" + got)
	}
	if !strings.Contains(r.out, "theirs") {
		t.Fatal("not told which rows were left out:", r.out)
	}
	if s := gitIn(t, w.home, "ls-files", "--others", "--exclude-standard"); !strings.Contains(s, "spec/theirs/theirs.md") {
		t.Fatal("the other session's spec stays untracked:", s)
	}
}

// Whatever the index on the disk says when it is committed (another session's commit rewrote it after I ran
// `dyna spec index`), the committed table is the specs the commit holds: my spec is listed with it.
func TestCommitOfTheSpecIndexListsTheSpecsCommittedWithIt(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/spec/index.md", "# spec\n\n| 文件 | summary |\n|---|---|\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "empty index")
	specFile(t, w, "mine", "我的")
	w.run(w.home, "home", "commit", "docs(spec): 起草 mine", docsRel+"/spec/mine/mine.md", docsRel+"/spec/index.md").ok(t)
	if got := headText(t, w, docsRel+"/spec/index.md"); !strings.Contains(got, "| [[mine]] | 我的 |") {
		t.Fatal("the committed index lacks the spec committed with it:\n" + got)
	}
}

// ---- what HEAD already has wrong is told, not refused (#551) ----

// main already has dead links in a file this commit does not change (the index home c6a141c pushed): an unrelated
// commit goes through and is told about them.
func TestCommitGoesThroughDeadLinksHeadAlreadyHasAndSaysSo(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/spec/index.md", "# spec\n\n| 文件 | summary |\n|---|---|\n| [[conan-cli]] | 别的会话的草稿 |\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "an index with a dead link")
	write(t, w.home, docsRel+"/raw/mine.md", "见 [[index]]。\n")
	r := w.run(w.home, "home", "commit", "mine", docsRel+"/raw/mine.md").ok(t)
	if subjects(t, w.home)[0] != "mine" {
		t.Fatal("not committed:", r.out)
	}
	for _, want := range []string{docsRel + "/spec/index.md:5  [[conan-cli]]", "HEAD"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.out)
		}
	}
}

// Listing a directory takes in files with HEAD's dead links unchanged: still no refusal. A listed file that adds a
// dead link is refused, and only the new link is named as the reason.
func TestCommitRefusesOnlyTheDeadLinksItBringsIn(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/raw/old.md", "见 [[gone]]。\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "old dead link")
	write(t, w.home, docsRel+"/raw/new.md", "x\n")
	w.run(w.home, "home", "commit", "raw", filepath.Join(w.home, docsRel, "raw")).ok(t)

	write(t, w.home, docsRel+"/raw/new.md", "见 [[also-gone]]。\n")
	r := w.run(w.home, "home", "commit", "new link", docsRel+"/raw/new.md")
	if r.code != 1 || !strings.Contains(r.err, docsRel+"/raw/new.md:1  [[also-gone]]") {
		t.Fatalf("%+v", r)
	}
	if strings.Contains(r.err, "[[gone]]") {
		t.Fatal("HEAD's dead link is named as a reason:\n" + r.err)
	}
}

func TestCommitGoesThroughASlugHeadAlreadyHasTwice(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/adr/same.md", "1\n")
	write(t, w.home, docsRel+"/raw/same.md", "2\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "a duplicate")
	write(t, w.home, docsRel+"/raw/mine.md", "x\n")
	r := w.run(w.home, "home", "commit", "mine", docsRel+"/raw/mine.md").ok(t)
	if !strings.Contains(r.out, "same") {
		t.Fatal("not told about HEAD's duplicate:", r.out)
	}
	// a third file of that slug is this commit's doing
	write(t, w.home, docsRel+"/design/same.md", "3\n")
	if r := w.run(w.home, "home", "commit", "third", docsRel+"/design/same.md"); r.code != 1 || !strings.Contains(r.err, "slug 重名") {
		t.Fatalf("%+v", r)
	}
}

func TestCommitAllowsListedDesignTmpFinalArtifactsAndExemptsIntentSlug(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, ".gitignore", docsRel+"/design/tmp/\n")
	write(t, w.home, docsRel+"/design/tmp/prep-type-tags/intent.md", "# prev intent\n")
	gitIn(t, w.home, "add", ".gitignore")
	gitIn(t, w.home, "add", "-f", docsRel+"/design/tmp/prep-type-tags/intent.md")
	gitIn(t, w.home, "commit", "-q", "-m", "ignore design tmp and keep prev intent")

	base := docsRel + "/design/tmp/free-tier-lifetime-quota"
	write(t, w.home, base+"/intent.md", "# intent\n\n见 [[index]]。\n")
	write(t, w.home, base+"/canvas/v1.html", "<h1>v1</h1>\n")
	write(t, w.home, base+"/canvas/v3.html", "<h1>v3</h1>\n")
	write(t, w.home, base+"/canvas/assets/used.png", "used")
	write(t, w.home, base+"/canvas/assets/unused.png", "unused")
	write(t, w.home, docsRel+"/spec/free-tier-lifetime-quota/free-tier-lifetime-quota.md", "---\nsummary: 新需求\n---\n\n正文。\n")

	r := w.run(w.home, "home", "commit", "design(free-tier-lifetime-quota): 设计定稿",
		docsRel+"/spec/free-tier-lifetime-quota",
		base+"/intent.md",
		base+"/canvas/v3.html",
		base+"/canvas/assets/used.png",
	)
	r.ok(t)

	got := filesOf(t, w.home, "HEAD")
	want := map[string]bool{
		docsRel + "/spec/free-tier-lifetime-quota/free-tier-lifetime-quota.md": true,
		base + "/intent.md":              true,
		base + "/canvas/v3.html":         true,
		base + "/canvas/assets/used.png": true,
	}
	if len(got) != len(want) {
		t.Fatalf("unexpected committed files: %v", got)
	}
	for _, f := range got {
		if !want[f] {
			t.Fatalf("unexpected file committed: %s (all: %v)", f, got)
		}
	}
	for _, excluded := range []string{base + "/canvas/v1.html", base + "/canvas/assets/unused.png"} {
		if gitIn(t, w.home, "ls-files", excluded) != "" {
			t.Fatalf("excluded file was tracked: %s", excluded)
		}
	}
}

func TestCommitKeepsIgnoreRulesForDirectoriesAndFilesOutsideDesignTmp(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, ".gitignore", docsRel+"/design/tmp/\n"+docsRel+"/raw/ignored.md\n")
	gitIn(t, w.home, "add", ".gitignore")
	gitIn(t, w.home, "commit", "-q", "-m", "gitignore")

	write(t, w.home, docsRel+"/design/tmp/a/intent.md", "# intent\n")
	write(t, w.home, docsRel+"/design/tmp/a/canvas/v1.html", "<h1>v1</h1>\n")
	write(t, w.home, docsRel+"/raw/ignored.md", "ignored\n")
	write(t, w.home, docsRel+"/raw/normal.md", "normal\n")
	before := commitCount(t, w.home)

	r := w.run(w.home, "home", "commit", "docs dir", docsRel).ok(t)
	if got := filesOf(t, w.home, "HEAD"); len(got) != 1 || got[0] != docsRel+"/raw/normal.md" {
		t.Fatalf("directory commit dragged ignored design/tmp files: %v (out: %s)", got, r.out)
	}

	before = commitCount(t, w.home)
	r = w.run(w.home, "home", "commit", "dir inside tmp", docsRel+"/design/tmp/a")
	if r.code == 0 {
		t.Fatalf("expected refusal for ignored directory under design/tmp, got: %+v", r)
	}
	if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
		t.Fatal("a commit or a staged file came out of a refusal")
	}

	before = commitCount(t, w.home)
	r = w.run(w.home, "home", "commit", "ignored raw", docsRel+"/raw/ignored.md")
	if r.code == 0 {
		t.Fatalf("expected refusal for ignored file outside design/tmp, got: %+v", r)
	}
	if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
		t.Fatal("a commit or a staged file came out of a refusal")
	}

	r = w.run(w.home, "home", "commit", "missing tmp file", docsRel+"/design/tmp/a/nope.md")
	if r.code == 0 {
		t.Fatalf("expected refusal for missing ignored file under design/tmp, got: %+v", r)
	}
	if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
		t.Fatal("a commit or a staged file came out of a refusal")
	}
}

func TestCommitStillChecksDeadLinksAndNonExemptDuplicatesInIgnoredDesignTmp(t *testing.T) {
	t.Run("dead link in listed ignored intent.md is refused", func(t *testing.T) {
		w := moved(t, opts{})
		write(t, w.home, ".gitignore", docsRel+"/design/tmp/\n")
		gitIn(t, w.home, "add", ".gitignore")
		gitIn(t, w.home, "commit", "-q", "-m", "gitignore")
		intent := docsRel + "/design/tmp/a/intent.md"
		canvas := docsRel + "/design/tmp/a/canvas/v1.html"
		write(t, w.home, intent, "# intent\n\n见 [[missing]]。\n")
		write(t, w.home, canvas, "<h1>v1</h1>\n")
		before := commitCount(t, w.home)
		r := w.run(w.home, "home", "commit", "bad link", intent, canvas)
		if r.code != 1 || !strings.Contains(r.err, intent+":3  [[missing]]") {
			t.Fatalf("%+v", r)
		}
		if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
			t.Fatal("a commit or a staged file came out of a refusal")
		}
	})

	t.Run("duplicate non-intent md in ignored design/tmp is refused", func(t *testing.T) {
		w := moved(t, opts{})
		write(t, w.home, ".gitignore", docsRel+"/design/tmp/\n")
		gitIn(t, w.home, "add", ".gitignore")
		gitIn(t, w.home, "commit", "-q", "-m", "gitignore")
		write(t, w.home, docsRel+"/design/tmp/a/notes.md", "a\n")
		gitIn(t, w.home, "add", "-f", docsRel+"/design/tmp/a/notes.md")
		gitIn(t, w.home, "commit", "-q", "-m", "first notes")
		write(t, w.home, docsRel+"/design/tmp/b/notes.md", "b\n")
		before := commitCount(t, w.home)
		r := w.run(w.home, "home", "commit", "dup notes", docsRel+"/design/tmp/b/notes.md")
		if r.code != 1 || !strings.Contains(r.err, "slug 重名") || !strings.Contains(r.err, "design/tmp/<设计名>/intent.md") {
			t.Fatalf("%+v", r)
		}
		if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
			t.Fatal("a commit or a staged file came out of a refusal")
		}
	})

	t.Run("duplicate nested intent.md deeper than top level is refused", func(t *testing.T) {
		w := moved(t, opts{})
		write(t, w.home, ".gitignore", docsRel+"/design/tmp/\n")
		gitIn(t, w.home, "add", ".gitignore")
		gitIn(t, w.home, "commit", "-q", "-m", "gitignore")
		first := docsRel + "/design/tmp/a/sub/intent.md"
		second := docsRel + "/design/tmp/b/sub/intent.md"
		write(t, w.home, first, "a\n")
		gitIn(t, w.home, "add", "-f", first)
		gitIn(t, w.home, "commit", "-q", "-m", "first nested intent")
		write(t, w.home, second, "b\n")
		before := commitCount(t, w.home)
		r := w.run(w.home, "home", "commit", "dup nested intent", second)
		if r.code != 1 || !strings.Contains(r.err, "slug 重名") || !strings.Contains(r.err, first) || !strings.Contains(r.err, second) {
			t.Fatalf("%+v", r)
		}
		if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
			t.Fatal("a commit or a staged file came out of a refusal")
		}
	})

	t.Run("duplicate intent.md outside design/tmp is refused", func(t *testing.T) {
		w := moved(t, opts{})
		write(t, w.home, docsRel+"/adr/intent.md", "a\n")
		gitIn(t, w.home, "add", docsRel+"/adr/intent.md")
		gitIn(t, w.home, "commit", "-q", "-m", "adr intent")
		write(t, w.home, docsRel+"/raw/intent.md", "b\n")
		before := commitCount(t, w.home)
		r := w.run(w.home, "home", "commit", "dup outside intent", docsRel+"/raw/intent.md")
		if r.code != 1 || !strings.Contains(r.err, "slug 重名") || !strings.Contains(r.err, docsRel+"/adr/intent.md") || !strings.Contains(r.err, docsRel+"/raw/intent.md") {
			t.Fatalf("%+v", r)
		}
		if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
			t.Fatal("a commit or a staged file came out of a refusal")
		}
	})
}

func TestCommitAllowsCaseInsensitiveIntentFileAndDeletedTrackedDesignTmpFile(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, ".gitignore", docsRel+"/design/tmp/\n")
	write(t, w.home, docsRel+"/design/tmp/a/intent.md", "# a\n")
	gitIn(t, w.home, "add", ".gitignore")
	gitIn(t, w.home, "add", "-f", docsRel+"/design/tmp/a/intent.md")
	gitIn(t, w.home, "commit", "-q", "-m", "first intent")

	write(t, w.home, docsRel+"/design/tmp/b/INTENT.md", "# b\n")
	w.run(w.home, "home", "commit", "second INTENT", docsRel+"/design/tmp/b/INTENT.md").ok(t)

	if err := os.Remove(filepath.Join(w.home, docsRel, "design/tmp/a/intent.md")); err != nil {
		t.Fatal(err)
	}
	before := commitCount(t, w.home)
	r := w.run(w.home, "home", "commit", "rm old intent", docsRel+"/design/tmp/a/intent.md")
	if r.code == 0 || !strings.Contains(r.err, "ignored") {
		t.Fatalf("expected deleted ignored design/tmp path to respect .gitignore, got: %+v", r)
	}
	if commitCount(t, w.home) != before {
		t.Fatal("a commit came out of a refusal")
	}
	// git add exits 1 with "ignored" after staging the deletion of a tracked file in an ignored dir.
}

func TestCommitTreatsWildcardPathspecsLiterally(t *testing.T) {
	t.Run("forced design/tmp asset with brackets does not pull matching file", func(t *testing.T) {
		w := moved(t, opts{})
		write(t, w.home, ".gitignore", docsRel+"/design/tmp/\n")
		gitIn(t, w.home, "add", ".gitignore")
		gitIn(t, w.home, "commit", "-q", "-m", "gitignore")

		base := docsRel + "/design/tmp/a"
		used := base + "/canvas/assets/banner[1].png"
		unused := base + "/canvas/assets/banner1.png"
		specFile := docsRel + "/spec/a/a.md"
		write(t, w.home, used, "used")
		write(t, w.home, unused, "unused")
		write(t, w.home, specFile, "---\nsummary: a\n---\n")

		w.run(w.home, "home", "commit", "design brackets", specFile, used).ok(t)

		got := filesOf(t, w.home, "HEAD")
		if len(got) != 2 || got[0] != used || got[1] != specFile {
			t.Fatalf("unexpected committed files: %v", got)
		}
		if gitIn(t, w.home, "ls-files", "--", unused) != "" {
			t.Fatalf("unused matching file was tracked: %s", unused)
		}
	})

	t.Run("normal path with brackets does not pull matching file", func(t *testing.T) {
		w := moved(t, opts{})
		wanted := docsRel + "/raw/note[1].md"
		other := docsRel + "/raw/note1.md"
		write(t, w.home, wanted, "wanted\n")
		write(t, w.home, other, "other\n")

		w.run(w.home, "home", "commit", "normal brackets", wanted).ok(t)

		got := filesOf(t, w.home, "HEAD")
		if len(got) != 1 || got[0] != wanted {
			t.Fatalf("unexpected committed files: %v", got)
		}
		if gitIn(t, w.home, "ls-files", "--", other) != "" {
			t.Fatalf("unlisted matching file was tracked: %s", other)
		}
	})
}

func TestCommitChecksUppercaseMarkdownExtension(t *testing.T) {
	t.Run("dead link in listed ignored INTENT.MD is refused with no staging", func(t *testing.T) {
		w := moved(t, opts{})
		write(t, w.home, ".gitignore", docsRel+"/design/tmp/\n")
		gitIn(t, w.home, "add", ".gitignore")
		gitIn(t, w.home, "commit", "-q", "-m", "gitignore")

		intent := docsRel + "/design/tmp/a/INTENT.MD"
		write(t, w.home, intent, "# intent\n\n见 [[missing]]。\n")
		before := commitCount(t, w.home)
		r := w.run(w.home, "home", "commit", "bad uppercase intent", intent)
		if r.code != 1 || !strings.Contains(r.err, intent+":3  [[missing]]") {
			t.Fatalf("expected dead link refusal for INTENT.MD, got: %+v", r)
		}
		if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
			t.Fatal("a commit or a staged file came out of a refusal")
		}
	})

	t.Run("pre-existing dead link in HEAD INTENT.MD does not block unrelated commit", func(t *testing.T) {
		w := moved(t, opts{})
		write(t, w.home, ".gitignore", docsRel+"/design/tmp/\n")
		intent := docsRel + "/design/tmp/a/INTENT.MD"
		write(t, w.home, intent, "# intent\n\n见 [[missing]]。\n")
		gitIn(t, w.home, "add", ".gitignore")
		gitIn(t, w.home, "add", "-f", intent)
		gitIn(t, w.home, "commit", "-q", "-m", "seed bad uppercase intent")

		other := docsRel + "/raw/ok.md"
		write(t, w.home, other, "ok\n")
		r := w.run(w.home, "home", "commit", "unrelated", other).ok(t)
		if !strings.Contains(r.out, intent+":3  [[missing]]") {
			t.Fatalf("expected pre-existing HEAD INTENT.MD dead link to be reported, got: %+v", r)
		}
	})

	t.Run("duplicate uppercase .MD files are refused with stripped slug", func(t *testing.T) {
		w := moved(t, opts{})
		first := docsRel + "/adr/NOTES.MD"
		second := docsRel + "/raw/notes.md"
		write(t, w.home, first, "first\n")
		gitIn(t, w.home, "add", first)
		gitIn(t, w.home, "commit", "-q", "-m", "first notes")

		write(t, w.home, second, "second\n")
		before := commitCount(t, w.home)
		r := w.run(w.home, "home", "commit", "dup notes", second)
		if r.code != 1 || !strings.Contains(r.err, "slug 重名") || !strings.Contains(r.err, "NOTES："+first+"、"+second) {
			t.Fatalf("expected duplicate refusal with stripped slug, got: %+v", r)
		}
		if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
			t.Fatal("a commit or a staged file came out of a refusal")
		}
	})
}

func TestCommitRefusesConflictMarkersInFilesAndExpandedDirectories(t *testing.T) {
	t.Run("listed file with conflict markers is refused without staging or committing", func(t *testing.T) {
		w := moved(t, opts{})
		bad := docsRel + "/raw/index.md"
		write(t, w.home, bad, "# raw\n<<<<<<< HEAD\n=======\n>>>>>>> main\n")
		before := commitCount(t, w.home)
		r := w.run(w.home, "home", "commit", "bad raw", bad)
		if r.code != 1 {
			t.Fatalf("expected exit 1, got %+v", r)
		}
		for _, want := range []string{"home commit 拒绝", bad + ":2、3、4", "未解决的冲突标记", "下一条："} {
			if !strings.Contains(r.err, want) {
				t.Errorf("stderr lacks %q:\n%s", want, r.err)
			}
		}
		if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
			t.Fatal("a commit or a staged file came out of a refusal")
		}
	})

	t.Run("directory expansion catches conflict markers inside nested file", func(t *testing.T) {
		w := moved(t, opts{})
		bad := docsRel + "/raw/issues/904.md"
		write(t, w.home, bad, "intro\n<<<<<<< HEAD\nleft\n||||||| base\nbase\n=======\nright\n>>>>>>> main\n")
		before := commitCount(t, w.home)
		r := w.run(w.home, "home", "commit", "dir commit", filepath.Join(w.home, docsRel, "raw"))
		if r.code != 1 || !strings.Contains(r.err, bad+":2、4、6、8") {
			t.Fatalf("expected directory expansion refusal, got %+v", r)
		}
		if commitCount(t, w.home) != before || gitIn(t, w.home, "diff", "--cached", "--name-only") != "" {
			t.Fatal("a commit or a staged file came out of a refusal")
		}
	})

	t.Run("markdown fenced examples, setext headings, and binary files are allowed", func(t *testing.T) {
		w := moved(t, opts{})
		md := docsRel + "/raw/example.md"
		bin := docsRel + "/design/shot.png"
		write(t, w.home, md, "Title\n=======\n\n```text\n<<<<<<< HEAD\n=======\n>>>>>>> main\n```\n")
		write(t, w.home, bin, "\x89PNG\r\n\x1a\n\x00\n<<<<<<< HEAD\n=======\n>>>>>>> main\n")
		w.run(w.home, "home", "commit", "safe examples and binary", md, bin).ok(t)
	})
}
