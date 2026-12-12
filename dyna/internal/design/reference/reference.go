// Package reference is `dyna design reference`: upstream's measure.mjs (vendored in package upstream) behind one
// command per subcommand it takes. Each writes the script to a temporary directory and runs it with node, the
// arguments, output and exit code passed through untouched; the only things added are a Node 18+ check before the
// run, the Chrome `dyna` finds as CHROME_PATH when none is set, and `check` turning away a design canvas (its gate
// is for a taste card; a design canvas has `dyna design lint`).
package reference

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/lint"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/upstream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/ui"
)

// EnvChrome is the variable measure.mjs reads for the browser to drive.
const EnvChrome = "CHROME_PATH"

// script is measure.mjs's path in the vendored directory, and its name in the temporary one.
const script = "measure.mjs"

// minNode is the oldest Node measure.mjs runs on (its first line: "Node 18+").
const minNode = 18

// Deps is what the command reaches outside the process for.
type Deps struct {
	// Env reads environment variables; nil means the process's. PATH is where node is looked for.
	Env home.Env
}

func (d Deps) env() home.Env {
	if d.Env == nil {
		return home.OSEnv
	}
	return d.Env
}

// sub is one subcommand measure.mjs takes, as its usage comment writes it.
type sub struct {
	name, args, short string
	flags             func(c *cobra.Command)
}

var subs = []sub{
	{"site", "<网址> <目录>", "量一个网站：桌面与手机分屏截图、悬停前后、样式摘要（digest.json / digest.md：字阶、颜色占比、圆角、阴影）", nil},
	{"image", "<图片> <目录>", "量一张图：颜色及各自占比，和一张带像素网格的 grid.png 用来读尺寸", nil},
	{"grid", "<图片> <输出.png>", "给图加上带标注的像素网格", nil},
	{"crop", "<图片> <x,y,w,h> <输出.png>", "把一块区域放大（默认 4 倍），网格按原图像素", func(c *cobra.Command) {
		c.Flags().Int("zoom", 4, "放大倍数")
	}},
	{"pick", "<图片> <x,y>...", "取若干点的精确颜色", nil},
	{"check", "<品味卡.html> [目录]", "品味卡的关卡：先列要修的问题，再把每一块单独截出来；设计画布（有带 data-state 的块）不收，退出 1，改跑 dyna design lint", nil},
	{"shot", "<网址或文件> <输出.png>", "给一个网址或本地文件截图（文件可带 ?query）", func(c *cobra.Command) {
		c.Flags().Int("w", 1440, "视口宽")
		c.Flags().Int("h", 900, "视口高")
		c.Flags().Bool("full", false, "截整页")
	}},
}

// Command is the `reference` group: one command per measure.mjs subcommand.
func Command(d Deps) *cobra.Command {
	g := registry.Group("reference", "量外部参考（上游 measure.mjs，要 Node 18+ 和 Chrome）：site 网站、image 图片、grid 网格、crop 放大、pick 取色、check 品味卡关卡、shot 截图")
	for _, s := range subs {
		g.AddCommand(subCommand(d, s))
	}
	return g
}

func subCommand(d Deps, s sub) *cobra.Command {
	c := &cobra.Command{
		Use:   s.name + " " + s.args,
		Short: s.short,
		Args:  cobra.ArbitraryArgs,
		// the arguments go to measure.mjs as they are, flags included; the flags below are declared so the
		// registry lists them
		DisableFlagParsing: true,
		SilenceUsage:       true,
		SilenceErrors:      true,
	}
	if s.flags != nil {
		s.flags(c)
	}
	registry.Mark(c, registry.CallerSession, "dyna design reference "+s.name+" "+s.args)
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if s.name == "check" && len(args) > 0 {
			if err := refuseDesignCanvas(args[0]); err != nil {
				return err
			}
		}
		return d.measure(cmd, append([]string{s.name}, args...))
	}
	return c
}

// refuseDesignCanvas turns away a page with design blocks (a <template> with data-state). A file it cannot read
// goes on to measure.mjs, which says so itself.
func refuseDesignCanvas(file string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	blocks := lint.DesignBlocks(string(raw))
	if len(blocks) == 0 {
		return nil
	}
	return &nexterr.Exit{Code: 1, Msg: fmt.Sprintf("design reference check: %s 是设计画布（有带 data-state 的块：%s），check 只给品味卡用。设计画布改跑 dyna design lint %s",
		file, strings.Join(blocks, "、"), file)}
}

// measure runs measure.mjs with args, passing its output and exit code through.
func (d Deps) measure(cmd *cobra.Command, args []string) error {
	env := d.env()
	node, err := findNode(env("PATH"))
	if err != nil {
		return &nexterr.Exit{Code: 1, Msg: "design reference: " + err.Error()}
	}
	tmp, err := os.MkdirTemp("", "dyna-reference-")
	if err != nil {
		return &nexterr.Exit{Code: 1, Msg: "design reference: " + err.Error()}
	}
	defer os.RemoveAll(tmp)
	src, err := upstream.Read(script)
	if err != nil {
		return &nexterr.Exit{Code: 1, Msg: "design reference: " + err.Error()}
	}
	path := filepath.Join(tmp, script)
	if err := os.WriteFile(path, src, 0o644); err != nil {
		return &nexterr.Exit{Code: 1, Msg: "design reference: " + err.Error()}
	}

	child := exec.Command(node, append([]string{path}, args...)...)
	child.Stdin, child.Stdout, child.Stderr = cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr()
	child.Env = childEnv(env)
	err = child.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		code := ee.ExitCode()
		if code <= 0 {
			code = 1 // killed by a signal
		}
		return &nexterr.Exit{Code: code}
	}
	if err != nil {
		return &nexterr.Exit{Code: 1, Msg: "design reference: " + err.Error()}
	}
	return nil
}

// childEnv is the process's environment with PATH as env reads it, and CHROME_PATH as set or else the Chrome dyna
// finds (left unset when it finds none: measure.mjs then looks on its own and says what to install).
func childEnv(env home.Env) []string {
	set := map[string]string{"PATH": env("PATH"), EnvChrome: env(EnvChrome)}
	if set[EnvChrome] == "" {
		if p, err := ui.FindChrome(env); err == nil {
			set[EnvChrome] = p
		}
	}
	var out []string
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); !hasKey(set, k) {
			out = append(out, kv)
		}
	}
	for k, v := range set {
		if v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func hasKey(m map[string]string, k string) bool { _, ok := m[k]; return ok }

var nodeVersion = regexp.MustCompile(`^v(\d+)\.`)

// findNode is the node on pathList when it is Node 18 or newer.
func findNode(pathList string) (string, error) {
	const install = "装 Node 18 或更新（https://nodejs.org，或 brew install node）再跑"
	node := lookIn(pathList, "node")
	if node == "" {
		return "", fmt.Errorf("PATH 里没有 node：%s", install)
	}
	// generous: only a node that hangs should hit it, and the first run of a new binary can be slow (a scan on macOS)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	raw, err := exec.CommandContext(ctx, node, "--version").Output()
	v := strings.TrimSpace(string(raw))
	m := nodeVersion.FindStringSubmatch(v)
	if err != nil || m == nil {
		return "", fmt.Errorf("%s 说不出自己的版本（%q）：%s", node, v, install)
	}
	if major, _ := strconv.Atoi(m[1]); major < minNode {
		return "", fmt.Errorf("%s 是 %s，measure.mjs 要 Node 18+：%s", node, v, install)
	}
	return node, nil
}

// lookIn is the first executable called name in the directories of pathList, "" when there is none.
func lookIn(pathList, name string) string {
	names := []string{name}
	if runtime.GOOS == "windows" {
		names = []string{name + ".exe", name + ".cmd"}
	}
	for _, dir := range filepath.SplitList(pathList) {
		if dir == "" {
			continue
		}
		for _, n := range names {
			p := filepath.Join(dir, n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && (runtime.GOOS == "windows" || st.Mode()&0o111 != 0) {
				return p
			}
		}
	}
	return ""
}
