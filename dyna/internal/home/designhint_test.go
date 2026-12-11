package home_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

const designHint = "这个项目有设计资产，但没装 design-studio：画界面、走查、归档都做不了，装法："

const claudeRegistry = ".claude/plugins/installed_plugins.json"

// plainMap is what a session in a moved project starts with when there is nothing to add.
func (w world) plainMap() string {
	return "项目目录：" + filepath.Join(w.home, "projects", "example-app") + "\n" + mapText
}

// withDesign is a moved project whose project directory has design assets.
func withDesign(t *testing.T) world {
	t.Helper()
	w := moved(t, opts{})
	write(t, w.home, docsRel+"/design/prod/index.md", "# design\n")
	return w
}

// register writes a Claude Code registry that holds just the plugin name.
func (w world) register(t *testing.T, name string) {
	t.Helper()
	write(t, w.root, name+"/.claude-plugin/plugin.json", `{"name":"`+name+`"}`)
	write(t, w.root, claudeRegistry, `{"version":2,"plugins":{"`+name+`@harold-skills":[{"installPath":"`+filepath.Join(w.root, name)+`"}]}}`)
}

func TestDesignStudioHintOnlyWithDesignAssetsAndWithoutThePlugin(t *testing.T) {
	for _, c := range []struct {
		name              string
		assets, installed bool
	}{
		{"assets, not installed", true, false},
		{"assets, installed", true, true},
		{"no assets, not installed", false, false},
		{"no assets, installed", false, true},
	} {
		var w world
		if c.assets {
			w = withDesign(t)
		} else {
			w = moved(t, opts{})
		}
		if c.installed {
			w.register(t, "design-studio")
		} else {
			w.register(t, "idea-loop")
		}
		r := w.run(w.code, "home", "map", "--hook").ok(t)
		if !c.assets || c.installed {
			if r.out != w.plainMap() {
				t.Errorf("%s: %q", c.name, r.out)
			}
			continue
		}
		extra, found := strings.CutPrefix(r.out, w.plainMap())
		if !found || !strings.HasPrefix(extra, designHint) || strings.Index(extra, "\n") != len(extra)-1 {
			t.Errorf("%s: %q", c.name, r.out)
		}
		for _, command := range []string{
			"claude plugin marketplace update harold-skills && claude plugin install design-studio@harold-skills",
			"agy plugin install https://github.com/guohaonan-shy/harold-skills/tree/release/design-studio",
			"codex plugin marketplace upgrade harold-skills && codex plugin add design-studio@harold-skills",
		} {
			if !strings.Contains(extra, "`"+command+"`") {
				t.Errorf("no %q in %q", command, extra)
			}
		}
	}
}

func TestDesignStudioHintIsNotCutOffWithALongMap(t *testing.T) {
	w := withDesign(t)
	w.register(t, "idea-loop")
	write(t, w.home, "projects/example-app/AGENTS.md", strings.Repeat("字", 2500))
	r := w.run(w.code, "home", "map").ok(t)
	if !strings.Contains(r.out, home.TruncatedNotice+"\n"+designHint) {
		t.Fatal(r.out)
	}
}

func TestDesignStudioInstalledInAnyOfTheThreeHostsSilencesTheHint(t *testing.T) {
	for name, install := range map[string]func(world){
		"claude":       func(w world) { w.register(t, "design-studio") },
		"antigravity":  func(w world) { write(t, w.root, ".gemini/config/plugins/design-studio/plugin.json", "{}") },
		"codex cache":  func(w world) { write(t, w.root, ".codex/plugins/cache/any/design-studio/0.0.1/plugin.json", "{}") },
		"codex agents": func(w world) { write(t, w.root, ".agents/plugins/design-studio/plugin.json", "{}") },
	} {
		w := withDesign(t)
		w.register(t, "idea-loop")
		if r := w.run(w.code, "home", "map").ok(t); !strings.Contains(r.out, designHint) {
			t.Errorf("%s, before: %q", name, r.out)
		}
		install(w)
		if r := w.run(w.code, "home", "map").ok(t); r.out != w.plainMap() {
			t.Errorf("%s, after: %q", name, r.out)
		}
	}
}

func TestDesignStudioHintOnAMachineWithoutClaudeCode(t *testing.T) {
	for _, place := range []string{
		".gemini/config/plugins/idea-loop/plugin.json",
		".codex/plugins/cache/any/idea-loop/1/plugin.json",
		".agents/plugins/idea-loop/plugin.json",
	} {
		w := withDesign(t)
		write(t, w.root, place, "{}")
		if r := w.run(w.code, "home", "map").ok(t); !strings.Contains(r.out, designHint) {
			t.Errorf("%s: %q", place, r.out)
		}
	}
}

func TestNoDesignStudioHintWhenItCannotBeTold(t *testing.T) {
	for name, breakIt := range map[string]func(world){
		"no host at all":           func(world) {},
		"registry is not JSON":     func(w world) { write(t, w.root, claudeRegistry, "{not json") },
		"registry has no plugins":  func(w world) { write(t, w.root, claudeRegistry, "{}") },
		"registry is a wrong type": func(w world) { write(t, w.root, claudeRegistry, `{"plugins":[]}`) },
		"registry cannot be read": func(w world) {
			if err := os.MkdirAll(filepath.Join(w.root, filepath.FromSlash(claudeRegistry)), 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"antigravity's directory cannot be read": func(w world) {
			w.register(t, "idea-loop")
			write(t, w.root, ".gemini/config/plugins", "x")
		},
		"codex's directory cannot be read": func(w world) {
			w.register(t, "idea-loop")
			write(t, w.root, ".codex/plugins/cache", "x")
		},
	} {
		w := withDesign(t)
		breakIt(w)
		if r := w.run(w.code, "home", "map", "--hook").ok(t); r.out != w.plainMap() {
			t.Errorf("%s: %q", name, r.out)
		}
	}
}
