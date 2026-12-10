package app

import (
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/version"
)

func TestEvalModuleHelpAndRegistry(t *testing.T) {
	out, errs, code := run(nil, "eval", "--help")
	if code != 0 || !strings.Contains(out, "replay") {
		t.Fatalf("eval --help: code=%d out=%q errs=%q", code, out, errs)
	}
	out, errs, code = run(nil, "eval", "replay", "--help")
	if code != 0 {
		t.Fatalf("eval replay --help: code=%d errs=%q", code, errs)
	}
	for _, flag := range []string{
		"--list", "--case", "--cases", "--settle", "--run", "--base", "--repo", "--out", "--model",
		"--timeout-min", "--cases-root", "--before-plugin", "--after-plugin", "--worktree",
		"--run-large", "--pr", "--home-repo", "--before-dyna", "--after-dyna",
	} {
		if !strings.Contains(out, flag) {
			t.Errorf("eval replay --help missing %s", flag)
		}
	}
	reg := registry.Export(NewRoot(IO{}), version.Version)
	cmd, ok := reg.Find("eval replay")
	if !ok {
		t.Fatal("eval replay missing from registry")
	}
	if cmd.Caller != registry.CallerSession || cmd.Summary == "" {
		t.Fatalf("eval replay metadata incomplete: %+v", cmd)
	}
}
