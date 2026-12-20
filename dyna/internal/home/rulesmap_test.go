package home_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRulesMapCheckSkipsWhenProjectHasNoRulesMap(t *testing.T) {
	w := moved(t, opts{})
	r := w.run(w.code, "home", "rules-map", "check").ok(t)
	if !strings.Contains(r.out, "未启用") || !strings.Contains(r.out, "RULES_MAP.md") {
		t.Fatalf("expected not-enabled notice, got: %s", r.out)
	}

	rj := w.run(w.code, "home", "rules-map", "check", "--json").ok(t)
	var payload struct {
		Enabled bool `json:"enabled"`
		OK      bool `json:"ok"`
	}
	if err := json.Unmarshal([]byte(rj.out), &payload); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, rj.out)
	}
	if payload.Enabled || !payload.OK {
		t.Fatalf("expected enabled=false ok=true, got %+v", payload)
	}
}

func TestRulesMapCheckDetectsDeletedGuardFileAndMissingGuardGlobAndAllowsNormalTests(t *testing.T) {
	w := moved(t, opts{})
	projDir := filepath.Join(w.home, "projects", "example-app")

	write(t, w.code, "scripts/version-guard.test.mjs", "export {}\n")
	write(t, w.code, "scripts/readme-guard.test.mjs", "export {}\n")
	write(t, w.code, "AGENTS.md", "# rules\n")
	write(t, projDir, "REVIEW.md", "# review\n")
	write(t, projDir, "RULES_MAP.md", strings.Join([]string{
		"---",
		"guard_globs:",
		"  - scripts/*-guard.test.mjs",
		"---",
		"",
		"# 规则对照表",
		"",
		"| 规则 | 强制层级 | 强制手段 | 文档/散文位置 |",
		"|---|---|---|---|",
		"| 开发不改版本号 | 检查/测试 | `scripts/version-guard.test.mjs` | `AGENTS.md` |",
		"| 同步改 README | 检查/测试 | `scripts/readme-guard.test.mjs` | `REVIEW.md` |",
		"| 沟通先说结论 | 纯散文 | 无 | 无 |",
		"",
	}, "\n"))

	// Baseline: all registered and present.
	r := w.run(w.code, "home", "rules-map", "check").ok(t)
	if !strings.Contains(r.out, "green") {
		t.Fatalf("expected green output, got: %s", r.out)
	}

	// Normal unit test not matching guard_globs must exit 0.
	write(t, w.code, "scripts/helper.test.mjs", "export {}\n")
	w.run(w.code, "home", "rules-map", "check").ok(t)

	// New guard file matching guard_globs but unregistered must fail with missing registration.
	write(t, w.code, "scripts/new-guard.test.mjs", "export {}\n")
	rMissing := w.run(w.code, "home", "rules-map", "check")
	if rMissing.code == 0 || !strings.Contains(rMissing.all(), "漏登") || !strings.Contains(rMissing.all(), "scripts/new-guard.test.mjs") {
		t.Fatalf("expected missing-registration failure, got: %+v", rMissing)
	}
	if err := os.Remove(filepath.Join(w.code, "scripts/new-guard.test.mjs")); err != nil {
		t.Fatal(err)
	}

	// Deleting a registered guard file must fail with dead reference.
	if err := os.Remove(filepath.Join(w.code, "scripts/version-guard.test.mjs")); err != nil {
		t.Fatal(err)
	}
	rDead := w.run(w.code, "home", "rules-map", "check")
	if rDead.code == 0 || !strings.Contains(rDead.all(), "死引用") || !strings.Contains(rDead.all(), "scripts/version-guard.test.mjs") {
		t.Fatalf("expected dead-reference failure, got: %+v", rDead)
	}
}

func TestRulesMapCheckVerifiesHooksDynaSubcommandsAndBothDocLocations(t *testing.T) {
	w := moved(t, opts{})
	projDir := filepath.Join(w.home, "projects", "example-app")

	write(t, w.code, "plugin/hooks/hooks.json", `{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          { "type": "command", "command": "\"${CLAUDE_PLUGIN_ROOT}/bin/dyna\" issues guard --hook" }
        ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "Write|Edit",
        "hooks": [
          { "type": "command", "command": "\"${CLAUDE_PLUGIN_ROOT}/bin/dyna\" spec skill-lint --hook" }
        ]
      }
    ]
  }
}
`)
	write(t, w.code, "scripts/lint-guard.test.mjs", "export {}\n")
	write(t, w.code, "AGENTS.md", "# agents\n")
	write(t, projDir, "docs/domain/rules.md", "# domain rules\n")

	validMap := strings.Join([]string{
		"---",
		"guard_globs:",
		"  - scripts/*-guard.test.mjs",
		"  - plugin/hooks/hooks.json",
		"---",
		"",
		"| 规则 | 强制层级 | 强制手段 | 文档/散文位置 |",
		"|---|---|---|---|",
		"| 规则一 | 检查/测试 | `scripts/lint-guard.test.mjs` | `AGENTS.md#发布约定` |",
		"| 规则二 | 钩子 | `plugin/hooks/hooks.json#PreToolUse:issues guard` | `docs/domain/rules.md` |",
		"| 规则三 | 检查/测试 | `dyna spec skill-lint` | `home:docs/domain/rules.md` |",
		"",
	}, "\n")
	write(t, projDir, "RULES_MAP.md", validMap)

	// Explicit --project-dir and --repo flags work from any cwd.
	w.run(w.root, "home", "rules-map", "check", "--project-dir", projDir, "--repo", w.code).ok(t)

	// Broken hook entry, unknown dyna subcommand, and missing doc path must all be reported as dead references.
	brokenMap := strings.Join([]string{
		"| 规则 | 强制层级 | 强制手段 | 文档/散文位置 |",
		"|---|---|---|---|",
		"| 坏钩子 | 钩子 | `plugin/hooks/hooks.json#PostToolUse:nonexistent-hook` | `AGENTS.md` |",
		"| 坏命令 | 检查/测试 | `dyna spec no-such-subcommand` | `AGENTS.md` |",
		"| 坏文档 | 纯散文 | 无 | `docs/domain/missing.md` |",
		"| 坏项目文档 | 纯散文 | 无 | `home:MISSING.md` |",
		"",
	}, "\n")
	write(t, projDir, "RULES_MAP.md", brokenMap)

	r := w.run(w.root, "home", "rules-map", "check", "--project-dir", projDir, "--repo", w.code)
	if r.code == 0 {
		t.Fatalf("expected non-zero exit for dead references, got: %+v", r)
	}
	for _, want := range []string{
		"死引用",
		"plugin/hooks/hooks.json#PostToolUse:nonexistent-hook",
		"dyna spec no-such-subcommand",
		"docs/domain/missing.md",
		"home:MISSING.md",
	} {
		if !strings.Contains(r.all(), want) {
			t.Errorf("expected output to mention %q, got:\n%s", want, r.all())
		}
	}
}
