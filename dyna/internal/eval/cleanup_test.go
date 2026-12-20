package eval

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setModTime(t *testing.T, path string, ts time.Time) {
	t.Helper()
	if err := os.Chtimes(path, ts, ts); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func mkDirWithFile(t *testing.T, dir, relFile, content string, ts time.Time) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if relFile != "" {
		full := filepath.Join(dir, filepath.FromSlash(relFile))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		setModTime(t, full, ts)
	}
	setModTime(t, dir, ts)
}

func TestResolveKeepDays(t *testing.T) {
	if got, err := resolveKeepDays(0, false); err != nil || got != DefaultKeepDays {
		t.Fatalf("default: got (%d, %v), want (%d, nil)", got, err, DefaultKeepDays)
	}
	if got, err := resolveKeepDays(0, true); err != nil || got != 0 {
		t.Fatalf("explicit 0: got (%d, %v), want (0, nil)", got, err)
	}
	if got, err := resolveKeepDays(14, true); err != nil || got != 14 {
		t.Fatalf("explicit 14: got (%d, %v), want (14, nil)", got, err)
	}
	if _, err := resolveKeepDays(-1, true); err == nil {
		t.Fatal("expected error for negative keep-days")
	}
	if _, err := resolveKeepDays(-3, false); err == nil {
		t.Fatal("expected error for negative keep-days even when not explicit")
	}
}

func TestCleanupExpiredRuns(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	oldTime := now.Add(-10 * 24 * time.Hour)
	newTime := now.Add(-2 * 24 * time.Hour)
	recentTime := now.Add(-1 * 24 * time.Hour)

	t.Run("removes expired timestamp runs and empty parent dirs while preserving recent, excluded, and non-run dirs", func(t *testing.T) {
		out := t.TempDir()
		oldCaseRun := filepath.Join(out, "old-case", "20261210T080000")
		newCaseRun := filepath.Join(out, "new-case", "20261218T080000")
		oldAblationRun := filepath.Join(out, "ablation", "20261210T080000-extra")
		newAblationRun := filepath.Join(out, "ablation", "20261218T080000")
		settledOldRun := filepath.Join(out, "settled-case", "20261210T090000")
		excludedRun := filepath.Join(out, "current-case", "20261210T100000")
		plainDir := filepath.Join(out, "notes", "custom-subdir")
		mixedPlain := filepath.Join(out, "mixed-case", "keep-me")
		mixedOld := filepath.Join(out, "mixed-case", "20261210T080000")

		mkDirWithFile(t, oldCaseRun, "result.json", "{}", oldTime)
		mkDirWithFile(t, newCaseRun, "result.json", "{}", newTime)
		mkDirWithFile(t, oldAblationRun, "ablation-result.json", "{}", oldTime)
		mkDirWithFile(t, newAblationRun, "ablation-result.json", "{}", newTime)
		mkDirWithFile(t, settledOldRun, "result.json", "{}", oldTime)
		setModTime(t, filepath.Join(settledOldRun, "result.json"), recentTime)
		setModTime(t, settledOldRun, oldTime)
		mkDirWithFile(t, excludedRun, "result.json", "{}", oldTime)
		mkDirWithFile(t, plainDir, "note.txt", "hi", oldTime)
		mkDirWithFile(t, mixedPlain, "note.txt", "hi", oldTime)
		mkDirWithFile(t, mixedOld, "result.json", "{}", oldTime)

		var stderr bytes.Buffer
		cleanupExpiredRuns(out, DefaultKeepDays, now, excludedRun, &stderr)

		if fileExists(oldCaseRun) {
			t.Fatalf("expected expired run %s to be removed", oldCaseRun)
		}
		if fileExists(filepath.Join(out, "old-case")) {
			t.Fatalf("expected empty parent dir old-case to be removed")
		}
		if fileExists(oldAblationRun) {
			t.Fatalf("expected expired ablation run %s to be removed", oldAblationRun)
		}
		if !fileExists(newCaseRun) {
			t.Fatalf("expected recent run %s to be kept", newCaseRun)
		}
		if !fileExists(newAblationRun) {
			t.Fatalf("expected recent ablation run %s to be kept", newAblationRun)
		}
		if !fileExists(settledOldRun) {
			t.Fatalf("expected run with recent result.json %s to be kept", settledOldRun)
		}
		if !fileExists(excludedRun) {
			t.Fatalf("expected excluded run %s to be kept", excludedRun)
		}
		if !fileExists(plainDir) {
			t.Fatalf("expected non-timestamp dir %s to be kept", plainDir)
		}
		if fileExists(mixedOld) {
			t.Fatalf("expected expired run %s to be removed", mixedOld)
		}
		if !fileExists(mixedPlain) {
			t.Fatalf("expected non-timestamp sibling %s to be kept", mixedPlain)
		}
		if stderr.Len() != 0 {
			t.Fatalf("unexpected stderr warnings: %s", stderr.String())
		}
	})

	t.Run("keepDays 0 skips cleanup completely", func(t *testing.T) {
		out := t.TempDir()
		oldRun := filepath.Join(out, "old-case", "20261210T080000")
		mkDirWithFile(t, oldRun, "result.json", "{}", oldTime)

		var stderr bytes.Buffer
		cleanupExpiredRuns(out, 0, now, "", &stderr)

		if !fileExists(oldRun) {
			t.Fatalf("expected old run to be preserved when keepDays=0")
		}
	})
}

func TestSlimReplayRunDir(t *testing.T) {
	runDir := t.TempDir()
	now := time.Now()
	mkDirWithFile(t, filepath.Join(runDir, "before", "project"), "README.md", "big", now)
	mkDirWithFile(t, filepath.Join(runDir, "after", "project"), "README.md", "big", now)
	mkDirWithFile(t, filepath.Join(runDir, "before-plugin"), "SKILL.md", "plugin", now)
	mkDirWithFile(t, filepath.Join(runDir, "before", "home"), "AGENTS.md", "home", now)
	mkDirWithFile(t, filepath.Join(runDir, "before"), "artifact.md", "art", now)
	mkDirWithFile(t, filepath.Join(runDir, "before"), "run.stream.jsonl", "{}\n", now)
	mkDirWithFile(t, filepath.Join(runDir, "after"), "artifact.md", "art", now)
	mkDirWithFile(t, filepath.Join(runDir, "judge"), "result.txt", "{}", now)
	mkDirWithFile(t, runDir, "result.json", "{}", now)

	var stderr bytes.Buffer
	slimReplayRunDir(runDir, &stderr)

	for _, gone := range []string{
		filepath.Join(runDir, "before", "project"),
		filepath.Join(runDir, "after", "project"),
		filepath.Join(runDir, "before-plugin"),
	} {
		if fileExists(gone) {
			t.Fatalf("expected %s to be removed", gone)
		}
	}
	for _, kept := range []string{
		filepath.Join(runDir, "result.json"),
		filepath.Join(runDir, "judge", "result.txt"),
		filepath.Join(runDir, "before", "artifact.md"),
		filepath.Join(runDir, "before", "run.stream.jsonl"),
		filepath.Join(runDir, "before", "home", "AGENTS.md"),
		filepath.Join(runDir, "after", "artifact.md"),
	} {
		if !fileExists(kept) {
			t.Fatalf("expected %s to be kept", kept)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected stderr: %s", stderr.String())
	}
}

func TestSlimAblationTrialDir(t *testing.T) {
	trialDir := t.TempDir()
	now := time.Now()
	mkDirWithFile(t, filepath.Join(trialDir, "baseline", "project"), "README.md", "big", now)
	mkDirWithFile(t, filepath.Join(trialDir, "ablated", "project"), "README.md", "big", now)
	mkDirWithFile(t, filepath.Join(trialDir, "baseline"), "artifact.md", "art", now)
	mkDirWithFile(t, filepath.Join(trialDir, "baseline"), "run.stream.jsonl", "{}\n", now)
	mkDirWithFile(t, filepath.Join(trialDir, "ablated"), "artifact.md", "art", now)
	mkDirWithFile(t, filepath.Join(trialDir, "judge"), "result.txt", "{}", now)
	mkDirWithFile(t, trialDir, "trial-result.json", "{}", now)

	var stderr bytes.Buffer
	slimAblationTrialDir(trialDir, &stderr)

	for _, gone := range []string{
		filepath.Join(trialDir, "baseline", "project"),
		filepath.Join(trialDir, "ablated", "project"),
	} {
		if fileExists(gone) {
			t.Fatalf("expected %s to be removed", gone)
		}
	}
	for _, kept := range []string{
		filepath.Join(trialDir, "trial-result.json"),
		filepath.Join(trialDir, "judge", "result.txt"),
		filepath.Join(trialDir, "baseline", "artifact.md"),
		filepath.Join(trialDir, "baseline", "run.stream.jsonl"),
		filepath.Join(trialDir, "ablated", "artifact.md"),
	} {
		if !fileExists(kept) {
			t.Fatalf("expected %s to be kept", kept)
		}
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected stderr: %s", stderr.String())
	}
}

func seedOutRootForTTL(t *testing.T, out string) (oldRun, oldParent, newRun, plainDir string) {
	t.Helper()
	now := time.Now().UTC()
	oldTime := now.Add(-10 * 24 * time.Hour)
	newTime := now.Add(-2 * 24 * time.Hour)
	oldParent = filepath.Join(out, "expired-case")
	oldRun = filepath.Join(oldParent, "20261201T080000")
	newRun = filepath.Join(out, "recent-case", "20261218T080000")
	plainDir = filepath.Join(out, "notes", "keep-this-dir")
	mkDirWithFile(t, oldRun, "result.json", "{}", oldTime)
	mkDirWithFile(t, newRun, "result.json", "{}", newTime)
	mkDirWithFile(t, plainDir, "readme.txt", "keep", oldTime)
	return oldRun, oldParent, newRun, plainDir
}

func TestEvalReplaySlimAndSettle(t *testing.T) {
	t.Run("default replay slims workdirs and before-plugin while preserving settle and review files", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{
			before: "reply: plain",
			after:  "reply: FIXED",
			repoFiles: map[string]string{
				"idea-loop/.claude-plugin/plugin.json": `{"name":"idea-loop"}`,
				"idea-loop/MARK":                       "reply: plain\n",
			},
		})
		if err := os.WriteFile(filepath.Join(env.repo, "idea-loop", "MARK"), []byte("reply: FIXED\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		outDir := filepath.Join(env.root, "out")
		childEnv := append(os.Environ(),
			"RETRO_CLAUDE_BIN="+env.bin,
			"RETRO_CODEX_BIN="+env.codex,
			"FAKE_LOG="+env.log,
			"TMPDIR="+env.tmp,
			"IDEA_LOOP_DYNA_BIN="+testDynaBin(t),
		)
		r := execDyna(t, childEnv,
			"eval", "replay",
			"--case", "demo-case",
			"--repo", env.repo,
			"--cases-root", env.casesRoot,
			"--base", "HEAD",
			"--after-plugin", filepath.Join(env.repo, "idea-loop"),
			"--out", outDir,
			"--timeout-min", "1",
		)
		if r.code != 0 {
			t.Fatalf("replay failed code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		runDir := extractRunDir(t, r.stdout)

		for _, gone := range []string{
			filepath.Join(runDir, "before", "project"),
			filepath.Join(runDir, "after", "project"),
			filepath.Join(runDir, "before-plugin"),
		} {
			if fileExists(gone) {
				t.Fatalf("expected %s to be deleted by default slimming", gone)
			}
		}
		for _, kept := range []string{
			filepath.Join(runDir, "result.json"),
			filepath.Join(runDir, "judge", "result.txt"),
			filepath.Join(runDir, "before", "artifact.md"),
			filepath.Join(runDir, "before", "run.stream.jsonl"),
			filepath.Join(runDir, "after", "artifact.md"),
			filepath.Join(runDir, "after", "run.stream.jsonl"),
		} {
			if !fileExists(kept) {
				t.Fatalf("expected %s to be preserved after slimming", kept)
			}
		}

		settleRes := execDyna(t, childEnv,
			"eval", "replay",
			"--settle", "demo-case",
			"--run", runDir,
			"--cases-root", env.casesRoot,
		)
		if settleRes.code != 0 {
			t.Fatalf("settle failed code=%d\nstdout:\n%s\nstderr:\n%s", settleRes.code, settleRes.stdout, settleRes.stderr)
		}
	})

	t.Run("replay --keep-workdirs preserves project and before-plugin copies", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{
			before: "reply: plain",
			after:  "reply: FIXED",
			repoFiles: map[string]string{
				"idea-loop/.claude-plugin/plugin.json": `{"name":"idea-loop"}`,
				"idea-loop/MARK":                       "reply: plain\n",
			},
		})
		if err := os.WriteFile(filepath.Join(env.repo, "idea-loop", "MARK"), []byte("reply: FIXED\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		outDir := filepath.Join(env.root, "out")
		childEnv := append(os.Environ(),
			"RETRO_CLAUDE_BIN="+env.bin,
			"RETRO_CODEX_BIN="+env.codex,
			"FAKE_LOG="+env.log,
			"TMPDIR="+env.tmp,
			"IDEA_LOOP_DYNA_BIN="+testDynaBin(t),
		)
		r := execDyna(t, childEnv,
			"eval", "replay",
			"--case", "demo-case",
			"--repo", env.repo,
			"--cases-root", env.casesRoot,
			"--base", "HEAD",
			"--after-plugin", filepath.Join(env.repo, "idea-loop"),
			"--out", outDir,
			"--timeout-min", "1",
			"--keep-workdirs",
		)
		if r.code != 0 {
			t.Fatalf("replay --keep-workdirs failed code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		runDir := extractRunDir(t, r.stdout)

		for _, kept := range []string{
			filepath.Join(runDir, "before", "project", "README.md"),
			filepath.Join(runDir, "after", "project", "README.md"),
			filepath.Join(runDir, "before-plugin", "MARK"),
		} {
			if !fileExists(kept) {
				t.Fatalf("expected %s to be kept with --keep-workdirs", kept)
			}
		}
	})

	t.Run("replay preserves workdirs when exiting early before verdict", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "limit", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != ExitNoResult {
			t.Fatalf("expected ExitNoResult (%d), got %d\nstdout:\n%s", ExitNoResult, r.code, r.stdout)
		}
		runDir := extractRunDir(t, r.stdout)
		if !fileExists(filepath.Join(runDir, "before", "project", "README.md")) {
			t.Fatalf("expected before/project to be preserved on early exit before verdict")
		}
	})
}

func TestEvalAblateAndCoreSlim(t *testing.T) {
	t.Run("default ablate slims trial project copies while --keep-workdirs preserves them", func(t *testing.T) {
		t.Parallel()
		env := setupAblationE2e(t, "small")
		target := "skills/design/uiux-design/references/design/motion.md"

		r := runAblationCli(t, env, "ablate", []string{
			target,
			"--case", "demo-case",
			"--runs", "1",
		}, map[string]string{
			"FAKE_BEHAVIOR":   "read-and-boost",
			"FAKE_TARGET_REL": target,
		})
		if r.code != 0 {
			t.Fatalf("ablate failed code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		runDir := extractRunDir(t, r.stdout)
		trialDir := filepath.Join(runDir, "trials", "demo-case", "run-1")
		for _, gone := range []string{
			filepath.Join(trialDir, "baseline", "project"),
			filepath.Join(trialDir, "ablated", "project"),
		} {
			if fileExists(gone) {
				t.Fatalf("expected %s to be deleted by default", gone)
			}
		}
		for _, kept := range []string{
			filepath.Join(runDir, "ablation-result.json"),
			filepath.Join(runDir, "ablation-report.md"),
			filepath.Join(trialDir, "trial-result.json"),
			filepath.Join(trialDir, "judge", "result.txt"),
			filepath.Join(trialDir, "baseline", "run.stream.jsonl"),
			filepath.Join(trialDir, "ablated", "run.stream.jsonl"),
		} {
			if !fileExists(kept) {
				t.Fatalf("expected %s to be kept", kept)
			}
		}

		env2 := setupAblationE2e(t, "small")
		r2 := runAblationCli(t, env2, "ablate", []string{
			target,
			"--case", "demo-case",
			"--runs", "1",
			"--keep-workdirs",
		}, map[string]string{
			"FAKE_BEHAVIOR":   "read-and-boost",
			"FAKE_TARGET_REL": target,
		})
		if r2.code != 0 {
			t.Fatalf("ablate --keep-workdirs failed code=%d\nstdout:\n%s\nstderr:\n%s", r2.code, r2.stdout, r2.stderr)
		}
		runDir2 := extractRunDir(t, r2.stdout)
		trialDir2 := filepath.Join(runDir2, "trials", "demo-case", "run-1")
		for _, kept := range []string{
			filepath.Join(trialDir2, "baseline", "project", "README.md"),
			filepath.Join(trialDir2, "ablated", "project", "README.md"),
		} {
			if !fileExists(kept) {
				t.Fatalf("expected %s to be kept with --keep-workdirs", kept)
			}
		}
	})

	t.Run("core ablate slims trial project copies by default and preserves with --keep-workdirs", func(t *testing.T) {
		t.Parallel()
		env := setupCoreE2e(t, map[string][]any{
			"case-a": {coreMotion},
		})
		r := env.run(t, []string{"--core", "--model", "new-model", "--runs", "1"}, map[string]string{
			"FAKE_CORE_PLAN": `{"case-a":{"with":"yes","without":"no"}}`,
		})
		if r.code != 0 {
			t.Fatalf("core failed code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		runDir := extractRunDir(t, r.stdout)
		trialDir := filepath.Join(runDir, "trials", "case-a", "run-1")
		for _, gone := range []string{
			filepath.Join(trialDir, "baseline", "project"),
			filepath.Join(trialDir, "ablated", "project"),
		} {
			if fileExists(gone) {
				t.Fatalf("expected %s to be deleted by default", gone)
			}
		}
		for _, kept := range []string{
			filepath.Join(runDir, "core-result.json"),
			filepath.Join(runDir, "core-report.md"),
			filepath.Join(trialDir, "trial-result.json"),
			filepath.Join(trialDir, "judge", "result.txt"),
			filepath.Join(trialDir, "baseline", "run.stream.jsonl"),
			filepath.Join(trialDir, "ablated", "run.stream.jsonl"),
		} {
			if !fileExists(kept) {
				t.Fatalf("expected %s to be kept", kept)
			}
		}

		env2 := setupCoreE2e(t, map[string][]any{
			"case-a": {coreMotion},
		})
		r2 := env2.run(t, []string{"--core", "--model", "new-model", "--runs", "1", "--keep-workdirs"}, map[string]string{
			"FAKE_CORE_PLAN": `{"case-a":{"with":"yes","without":"no"}}`,
		})
		if r2.code != 0 {
			t.Fatalf("core --keep-workdirs failed code=%d\nstdout:\n%s\nstderr:\n%s", r2.code, r2.stdout, r2.stderr)
		}
		runDir2 := extractRunDir(t, r2.stdout)
		trialDir2 := filepath.Join(runDir2, "trials", "case-a", "run-1")
		for _, kept := range []string{
			filepath.Join(trialDir2, "baseline", "project", "README.md"),
			filepath.Join(trialDir2, "ablated", "project", "README.md"),
		} {
			if !fileExists(kept) {
				t.Fatalf("expected %s to be kept with --keep-workdirs", kept)
			}
		}
	})
}

func TestEvalStartupKeepDays(t *testing.T) {
	t.Run("replay default keep-days cleans expired runs, 0 preserves all, -1 exits 2", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		outDir := filepath.Join(env.root, "out")
		oldRun, oldParent, newRun, plainDir := seedOutRootForTTL(t, outDir)

		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 0 {
			t.Fatalf("replay failed code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		if fileExists(oldRun) || fileExists(oldParent) {
			t.Fatalf("expected expired run and empty parent to be deleted")
		}
		if !fileExists(newRun) || !fileExists(plainDir) {
			t.Fatalf("expected recent run and plain dir to be preserved")
		}

		envZero := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		oldRun0, _, newRun0, plainDir0 := seedOutRootForTTL(t, filepath.Join(envZero.root, "out"))
		r0 := runE2E(t, envZero, []string{"--keep-days", "0"}, runE2EOpts{})
		if r0.code != 0 {
			t.Fatalf("replay --keep-days 0 failed code=%d", r0.code)
		}
		if !fileExists(oldRun0) || !fileExists(newRun0) || !fileExists(plainDir0) {
			t.Fatalf("expected --keep-days 0 to preserve all directories")
		}

		rNeg := runE2E(t, envZero, []string{"--keep-days", "-1"}, runE2EOpts{})
		if rNeg.code != ExitBadArgs {
			t.Fatalf("expected ExitBadArgs (%d) for --keep-days -1, got %d\nstderr:\n%s", ExitBadArgs, rNeg.code, rNeg.stderr)
		}
	})

	t.Run("ablate and core keep-days cleans expired runs and rejects negative values", func(t *testing.T) {
		t.Parallel()
		target := "skills/design/uiux-design/references/design/motion.md"
		env := setupAblationE2e(t, "small")
		oldRun, oldParent, newRun, plainDir := seedOutRootForTTL(t, filepath.Join(env.root, "out"))
		r := runAblationCli(t, env, "ablate", []string{
			target,
			"--case", "demo-case",
			"--runs", "1",
		}, map[string]string{
			"FAKE_BEHAVIOR":   "read-and-boost",
			"FAKE_TARGET_REL": target,
		})
		if r.code != 0 {
			t.Fatalf("ablate failed code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		if fileExists(oldRun) || fileExists(oldParent) {
			t.Fatalf("expected expired run and empty parent to be deleted")
		}
		if !fileExists(newRun) || !fileExists(plainDir) {
			t.Fatalf("expected recent run and plain dir to be preserved")
		}

		rNeg := runAblationCli(t, env, "ablate", []string{
			target,
			"--case", "demo-case",
			"--runs", "1",
			"--keep-days", "-1",
		}, nil)
		if rNeg.code != ExitBadArgs {
			t.Fatalf("expected ExitBadArgs (%d) for ablate --keep-days -1, got %d", ExitBadArgs, rNeg.code)
		}

		coreEnv := setupCoreE2e(t, map[string][]any{"case-a": {coreMotion}})
		rCoreNeg := coreEnv.run(t, []string{"--core", "--model", "new-model", "--keep-days", "-1"}, nil)
		if rCoreNeg.code != ExitBadArgs {
			t.Fatalf("expected ExitBadArgs (%d) for core --keep-days -1, got %d", ExitBadArgs, rCoreNeg.code)
		}
	})
}
