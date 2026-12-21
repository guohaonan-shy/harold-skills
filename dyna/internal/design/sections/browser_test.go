package sections

// The browser side of the sections command, run for real: testdata/browser/browser.test.mjs hands the code `measure`,
// `shoot`, `screen`, `cover`, `time`, `step` and `pinned` print to a Playwright page (the code is Playwright code by
// design: the session runs it with `playwright-cli run-code`) and checks what it measured and shot. The code builders,
// the `sections` command and the PNG decoding and comparison all answer from this package and package ui, through the
// helper binary testdata/sectionscli; nothing here reads the old idea-loop scripts.
//
// Every case really opens Chromium and waits in real time — about 6 minutes for the whole file — so `go test ./...`
// does not run it: it runs only with IDEA_LOOP_BROWSER_TESTS=1 set (the same switch the old browser test had, spec
// sections-browser-test-out-of-full-suite), on its own:
//
//	cd dyna && IDEA_LOOP_BROWSER_TESTS=1 go test ./internal/design/sections -run TestBrowserCodeRunsInARealBrowser -timeout 15m
//
// Each case times out after 120 s and the browser start-up after 60 s (in the .mjs), so a stuck browser fails one case
// and the run still ends. With the switch on, missing Node, Playwright, or Chromium fails this test instead of skipping.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// browserOptIn is the environment variable that turns the browser test on (value 1).
const browserOptIn = "IDEA_LOOP_BROWSER_TESTS"

func TestBrowserCodeRunsInARealBrowser(t *testing.T) {
	if os.Getenv(browserOptIn) != "1" {
		t.Skip("about 6 minutes in a real browser: set " + browserOptIn + "=1 and run it on its own")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is not on PATH (required when %s=1); install Node.js and global @playwright/cli (npm i -g @playwright/cli)", browserOptIn)
	}
	test, err := filepath.Abs(filepath.Join("testdata", "browser", "browser.test.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "sectionscli")
	if out, err := exec.Command("go", "build", "-o", bin, "./testdata/sectionscli").CombinedOutput(); err != nil {
		t.Fatalf("building the helper: %v\n%s", err, out)
	}

	cmd := exec.Command(node, "--test", test)
	cmd.Dir = filepath.Join("..", "..", "..", "..") // the repository root: Playwright is looked up from here
	cmd.Env = append(os.Environ(), "SECTIONS_BIN="+bin, browserOptIn+"=1")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	summary, failMsg := evaluateBrowserTestOutcome(err, out.String())
	t.Log(summary)
	if failMsg != "" {
		t.Fatal(failMsg)
	}
}

func tail(s string, n int) string {
	if len(s) > n {
		return "…" + s[len(s)-n:]
	}
	return s
}

func TestFindPlaywright(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH")
	}
	testFile, err := filepath.Abs(filepath.Join("testdata", "browser", "find-playwright.test.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, "--test", testFile).CombinedOutput()
	if err != nil {
		t.Fatalf("find-playwright.test.mjs failed: %v\n%s", err, out)
	}
}

func TestBrowserTestSwitchAndMissingEnv(t *testing.T) {
	runSelf := func(t *testing.T, extraEnv []string) (string, error) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.v", "-test.run=^TestBrowserCodeRunsInARealBrowser$")
		env := make([]string, 0, len(os.Environ())+len(extraEnv))
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, browserOptIn+"=") {
				continue
			}
			env = append(env, kv)
		}
		cmd.Env = append(env, extraEnv...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	t.Run("skips when opt-in is unset", func(t *testing.T) {
		out, err := runSelf(t, nil)
		if err != nil {
			t.Fatalf("expected skip with exit 0, got %v\n%s", err, out)
		}
		if !strings.Contains(out, "--- SKIP: TestBrowserCodeRunsInARealBrowser") {
			t.Fatalf("expected SKIP line, got:\n%s", out)
		}
	})

	t.Run("fails when opt-in is set and node is missing", func(t *testing.T) {
		emptyBin := t.TempDir()
		out, err := runSelf(t, []string{browserOptIn + "=1", "PATH=" + emptyBin})
		if err == nil {
			t.Fatalf("expected failure when node is missing, got exit 0:\n%s", out)
		}
		for _, want := range []string{"--- FAIL: TestBrowserCodeRunsInARealBrowser", "node", "npm i -g @playwright/cli"} {
			if !strings.Contains(out, want) {
				t.Fatalf("expected output to contain %q, got:\n%s", want, out)
			}
		}
	})

	t.Run("fails when opt-in is set and no playwright is available", func(t *testing.T) {
		nodePath, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH")
		}
		goPath, err := exec.LookPath("go")
		if err != nil {
			t.Skip("go is not on PATH")
		}
		minBin := t.TempDir()
		if err := os.Symlink(nodePath, filepath.Join(minBin, "node")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(goPath, filepath.Join(minBin, "go")); err != nil {
			t.Fatal(err)
		}
		goCacheOut, err := exec.Command(goPath, "env", "GOCACHE", "GOMODCACHE", "GOPATH").Output()
		if err != nil {
			t.Fatal(err)
		}
		goEnvLines := strings.Split(strings.TrimSpace(string(goCacheOut)), "\n")
		if len(goEnvLines) != 3 {
			t.Fatalf("unexpected go env output: %q", string(goCacheOut))
		}
		extra := []string{
			browserOptIn + "=1",
			"HOME=" + t.TempDir(),
			"PATH=" + minBin,
			"GOCACHE=" + goEnvLines[0],
			"GOMODCACHE=" + goEnvLines[1],
			"GOPATH=" + goEnvLines[2],
		}
		out, err := runSelf(t, extra)
		if err == nil {
			t.Fatalf("expected failure when Playwright is missing, got exit 0:\n%s", out)
		}
		for _, want := range []string{"--- FAIL: TestBrowserCodeRunsInARealBrowser", "Searched sources:", "npm i -g @playwright/cli"} {
			if !strings.Contains(out, want) {
				t.Fatalf("expected output to contain %q, got:\n%s", want, out)
			}
		}
	})

	t.Run("fails when all reported cases are skipped", func(t *testing.T) {
		report := "# tests 56\n# pass 0\n# fail 0\n# skipped 56\n"
		_, failMsg := evaluateBrowserTestOutcome(nil, report)
		if failMsg == "" {
			t.Fatal("expected failure message when all cases are skipped")
		}
		for _, want := range []string{"skipped", "npm i -g @playwright/cli"} {
			if !strings.Contains(failMsg, want) {
				t.Fatalf("expected failure message to contain %q, got: %s", want, failMsg)
			}
		}
	})
}

func evaluateBrowserTestOutcome(runErr error, report string) (string, string) {
	counts := map[string]string{}
	for _, k := range []string{"tests", "pass", "fail", "skipped"} {
		if m := regexp.MustCompile(`(?m)^# ` + k + ` (\d+)`).FindStringSubmatch(report); m != nil {
			counts[k] = m[1]
		}
	}
	summary := fmt.Sprintf("browser tests: %s run, %s passed, %s failed, %s skipped", counts["tests"], counts["pass"], counts["fail"], counts["skipped"])
	if runErr != nil {
		return summary, fmt.Sprintf("the browser test failed: %v\n%s", runErr, tail(report, 6000))
	}
	if counts["tests"] != "" && counts["tests"] == counts["skipped"] {
		return summary, fmt.Sprintf("all %s browser tests were skipped (0 passed, 0 failed) with %s=1; install @playwright/cli (npm i -g @playwright/cli)\n%s", counts["skipped"], browserOptIn, tail(report, 6000))
	}
	return summary, ""
}
