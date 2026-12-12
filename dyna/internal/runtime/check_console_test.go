package runtime_test

// Session management where dyna drives the console is `dyna session`: the console's own command line is written
// once, in dyna's implementation, so a description whose 「会话管理」 calls it gets a line per command. The same
// console named in prose, or its commands in another capability's section, is not that.

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckReportsAConsoleCommandInSessionManagementOncePerCommand(t *testing.T) {
	bad := strings.Replace(fakeGood, "- **开一个 issue 会话**：`fake start`\n",
		"- **开一个 issue 会话**：在 Orca 里开：`orca worktree create --repo path:<clone> --json`，失败就 `P=1; orca worktree list --json`；再 `orca worktree create --repo path:<clone> --json`\n", 1)
	bad = strings.Replace(bad, "- **列出**：`fake cron list`", "- **列出**：`orca automations list --json`", 1)
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, bad)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	got := lines(r.all())
	if r.code != 1 || len(got) != 2 {
		t.Fatalf("want two lines, got %+v", r)
	}
	for i, cmd := range []string{"orca worktree create --repo path:<clone> --json", "P=1; orca worktree list --json"} {
		if !strings.Contains(got[i], "「会话管理」") || !strings.Contains(got[i], "`"+cmd+"`") || !strings.Contains(got[i], "dyna session") {
			t.Errorf("line %d: %q", i, got[i])
		}
	}
}

func TestCheckReportsAConsoleCommandInAFencedBlockOfSessionManagement(t *testing.T) {
	bad := strings.Replace(fakeGood, "- **开一个 issue 会话**：`fake start`\n",
		"- **开一个 issue 会话**：\n\n  ```\n  orca agent send <id> \"hi\"\n  ```\n", 1)
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, bad)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	if r.code != 1 || !strings.Contains(r.stdout, "`orca agent send <id> \"hi\"`") {
		t.Fatalf("%+v", r)
	}
}

func TestCheckPassesSessionManagementWrittenAsDynaSessionCommands(t *testing.T) {
	good := strings.Replace(fakeGood, "- **开一个 issue 会话**：`fake start`\n",
		"- **开一个 issue 会话**：Orca 的工作区：`dyna session open --repo <clone> --name <号>-<slug> --json`；会话 id 在 `$ORCA_AGENT_SESSION_ID`\n", 1)
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, good)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestCheckReportsAConsoleCommandADerivedDescriptionInheritsFromItsBase(t *testing.T) {
	root := fakePlugin(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "fake.md"), strings.Replace(fakeGood, "`fake start`", "`orca worktree create --json`", 1))
	writeFile(t, filepath.Join(dir, "fake-child.md"), "# fake-child\n\n标记：`FAKE_SESSION` + `FAKE_CHILD`\n基于：fake\n\n## 推送\n\n- **推一句话**：`child push`\n")
	r := dyna(checkEnv(root, ""), "runtime", "check", filepath.Join(dir, "fake-child.md"))
	if r.code != 1 || !strings.Contains(r.stdout, "`orca worktree create --json`") {
		t.Fatalf("%+v", r)
	}
}
