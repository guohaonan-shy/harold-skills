package app

import (
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/version"
)

func TestEvalAblateHelpAndRegistry(t *testing.T) {
	out, errs, code := run(nil, "eval", "--help")
	if code != 0 || !strings.Contains(out, "ablate") {
		t.Fatalf("eval --help: code=%d out=%q errs=%q", code, out, errs)
	}
	out, errs, code = run(nil, "eval", "ablate", "--help")
	if code != 0 {
		t.Fatalf("eval ablate --help: code=%d errs=%q", code, errs)
	}
	if !strings.Contains(out, "<插件内路径>") {
		t.Errorf("eval ablate --help missing positional <插件内路径>: %s", out)
	}
	for _, flag := range []string{
		"--section", "--case", "--cases", "--runs",
		"--repo", "--out", "--model", "--timeout-min",
		"--cases-root", "--after-plugin", "--worktree", "--home-repo", "--after-dyna",
	} {
		if !strings.Contains(out, flag) {
			t.Errorf("eval ablate --help missing %s", flag)
		}
	}
	if strings.Contains(out, "--threshold") {
		t.Errorf("eval ablate --help still offers --threshold: %s", out)
	}
	reg := registry.Export(NewRoot(IO{}), version.Version)
	cmd, ok := reg.Find("eval ablate")
	if !ok {
		t.Fatal("eval ablate missing from registry")
	}
	if cmd.Caller != registry.CallerSession || cmd.Summary == "" {
		t.Fatalf("eval ablate metadata incomplete: %+v", cmd)
	}
}
