package reference

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/ui"
)

func run(env map[string]string, args ...string) (out, errs string, code int) {
	c := Command(Deps{Env: func(k string) string { return env[k] }})
	var o, e bytes.Buffer
	c.SetArgs(args)
	c.SetOut(&o)
	c.SetErr(&e)
	c.SetIn(strings.NewReader(""))
	if err := c.Execute(); err != nil {
		var ex *nexterr.Exit
		if errors.As(err, &ex) {
			return o.String(), e.String() + ex.Msg, ex.Code
		}
		return o.String(), e.String() + err.Error(), 1
	}
	return o.String(), e.String(), 0
}

// fakeNode is a directory holding a `node` that says it is version and, run with anything else, prints its
// arguments and the CHROME_PATH it was given and exits with FAKE_EXIT.
func fakeNode(t *testing.T, version string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake node is a shell script")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "` + version + `"; exit 0; fi
echo "script=$(basename "$1")"
shift
echo "args=$*"
echo "chrome=$CHROME_PATH"
echo "to stderr" >&2
exit ${FAKE_EXIT:-0}
`
	if err := os.WriteFile(filepath.Join(dir, "node"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// envWith is the test's environment: PATH is dir plus the shell's own (the fake node is a /bin/sh script).
func envWith(dir string, kv ...string) map[string]string {
	env := map[string]string{"PATH": dir + string(os.PathListSeparator) + "/bin:/usr/bin"}
	for i := 0; i+1 < len(kv); i += 2 {
		env[kv[i]] = kv[i+1]
	}
	return env
}

func aFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(p, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNoNodeOrAnOldOneExitsOneAndSaysToInstallNode18(t *testing.T) {
	empty := t.TempDir()
	cases := map[string]map[string]string{
		"no node":  {"PATH": empty},
		"node 16":  envWith(fakeNode(t, "v16.20.2")),
		"not node": envWith(fakeNode(t, "something else")),
	}
	for name, env := range cases {
		out, errs, code := run(env, "site", "http://localhost", t.TempDir())
		if code != 1 {
			t.Errorf("%s: exit %d, want 1 (out %q)", name, code, out)
		}
		if !strings.Contains(errs, "Node 18") {
			t.Errorf("%s: %q does not say to install Node 18+", name, errs)
		}
		if strings.Contains(out, "script=") {
			t.Errorf("%s: measure.mjs ran anyway: %q", name, out)
		}
	}
}

func TestArgumentsOutputAndExitCodePassThrough(t *testing.T) {
	t.Setenv("FAKE_EXIT", "7") // the rest of the process's environment reaches the script too
	env := envWith(fakeNode(t, "v18.0.0"), "CHROME_PATH", "/x")
	out, errs, code := run(env, "crop", "a.png", "1,2,3,4", "out.png", "--zoom", "8")
	if code != 7 {
		t.Errorf("exit %d, want the script's 7", code)
	}
	if !strings.Contains(out, "script=measure.mjs\n") || !strings.Contains(out, "args=crop a.png 1,2,3,4 out.png --zoom 8\n") {
		t.Errorf("stdout %q: want measure.mjs run with the arguments as given", out)
	}
	if errs != "to stderr\n" {
		t.Errorf("stderr %q: want the script's own, nothing added", errs)
	}
}

func TestChromePathIsTheOneDynaFindsUnlessSet(t *testing.T) {
	found := aFile(t)
	dir := fakeNode(t, "v22.1.0")
	out, errs, code := run(envWith(dir, ui.EnvChrome, found), "shot", "x.html", "out.png")
	if code != 0 || !strings.Contains(out, "chrome="+found+"\n") {
		t.Errorf("CHROME_PATH unset: exit %d, %q %q; want chrome=%s", code, out, errs, found)
	}
	out, errs, code = run(envWith(dir, ui.EnvChrome, found, "CHROME_PATH", "/my/chrome"), "shot", "x.html", "out.png")
	if code != 0 || !strings.Contains(out, "chrome=/my/chrome\n") {
		t.Errorf("CHROME_PATH set: exit %d, %q %q; want it as it is", code, out, errs)
	}
}

const designCanvas = `<!doctype html><script src="canvas.js"></script>
<template id="login-default--mobile" data-name="登录 · 手机 390 · 默认" data-page="login" data-device="mobile" data-state="login-default" data-w="390"><main>hi</main></template>`

func TestCheckRefusesADesignCanvasAndPointsToTheLint(t *testing.T) {
	file := filepath.Join(t.TempDir(), "v1.html")
	if err := os.WriteFile(file, []byte(designCanvas), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errs, code := run(envWith(fakeNode(t, "v22.1.0")), "check", file)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if strings.Contains(out, "script=") {
		t.Errorf("measure.mjs ran on a design canvas: %q", out)
	}
	if !strings.Contains(errs, "dyna design lint "+file) || !strings.Contains(errs, "login-default--mobile") {
		t.Errorf("%q: want the block named and `dyna design lint <file>`", errs)
	}
}

func TestCheckRunsOnATasteCard(t *testing.T) {
	file := filepath.Join(t.TempDir(), "index.html")
	card := `<!doctype html><script src="canvas.js"></script><template id="type" data-name="Type"><p>Aa</p></template>`
	if err := os.WriteFile(file, []byte(card), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code := run(envWith(fakeNode(t, "v22.1.0")), "check", file)
	if code != 0 || !strings.Contains(out, "args=check "+file+"\n") {
		t.Errorf("exit %d, %q: want the taste card checked", code, out)
	}
}

func realNodeOrSkip(t *testing.T) map[string]string {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("no node on this machine")
	}
	return map[string]string{"PATH": os.Getenv("PATH"), "HOME": os.Getenv("HOME")}
}

// The real measure.mjs: a call it does not take gets its usage line and exit 1, as it prints them.
func TestTheRealScriptsUsageAndExitCodeComeBack(t *testing.T) {
	env := realNodeOrSkip(t)
	out, errs, code := run(env, "site", "http://localhost")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.HasPrefix(out, "node measure.mjs site <url> <dir> | image") || errs != "" {
		t.Errorf("stdout %q stderr %q: want upstream's usage line as it prints it", out, errs)
	}
}

// Feature test 9: a local page measured in a real Chrome.
func TestSiteMeasuresALocalPage(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	env := realNodeOrSkip(t)
	if _, err := ui.FindChrome(os.Getenv); err != nil {
		t.Skip("no Chrome on this machine: ", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><title>t</title><body style="margin:0;font:16px/1.5 Georgia;background:#fafafa;color:#222">
<h1 style="font-size:48px;color:#0a5">Hello</h1><button style="border-radius:12px;box-shadow:0 2px 8px #0003;background:#0a5;color:#fff;padding:12px 20px">Go</button></body>`))
	}))
	defer srv.Close()
	dir := filepath.Join(t.TempDir(), "ref")
	out, errs, code := run(env, "site", srv.URL, dir)
	if code != 0 {
		t.Fatalf("exit %d\nstdout %s\nstderr %s", code, out, errs)
	}
	for _, f := range []string{"desktop-1.png", "phone-1.png", "digest.json", "digest.md"} {
		if st, err := os.Stat(filepath.Join(dir, f)); err != nil || st.Size() == 0 {
			t.Errorf("%s: %v", f, err)
		}
	}
	if !strings.Contains(out, "Digest: ") {
		t.Errorf("stdout %q: want the digest's summary", out)
	}
}
