package eval

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

// Constants shared across replay, route, and ablate runners.
const (
	HomeEnv         = "IDEA_LOOP_HOME"
	RulesFile       = home.RulesFile
	RulesMemoryFile = ".claude/CLAUDE.md"
	noPushURL       = "file:///nonexistent/no-push"
)

// RuleSections are the three sections of the fixed text, in order.
var RuleSections = home.RuleSections

// BrowserMCPServer is the headless isolated playwright server config injected when `browser: true`.
var BrowserMCPServer = map[string]any{
	"command": "npx",
	"args":    []string{"-y", "@playwright/mcp", "--headless", "--isolated"},
}

var (
	plainNameRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	testWordRe    = regexp.MustCompile(`(?i)retro|replay|before|after`)
	h2HeadingRe   = regexp.MustCompile(`^##\s+(.*?)\s*$`)
	fencePrefixRe = regexp.MustCompile(`^\s*(?:` + "```" + `|~~~)`)
)

// IsGithubTokenVar reports whether an env variable name holds a GitHub token
// (split on `_`, case-insensitive: has a GH or GITHUB part and a TOKEN or PAT part).
func IsGithubTokenVar(name string) bool {
	parts := strings.Split(strings.ToUpper(name), "_")
	hasGH, hasTok := false, false
	for _, p := range parts {
		if p == "GH" || p == "GITHUB" {
			hasGH = true
		}
		if p == "TOKEN" || p == "PAT" {
			hasTok = true
		}
	}
	return hasGH && hasTok
}

func setEnvVar(env []string, key, val string) []string {
	out := make([]string, 0, len(env)+1)
	replaced := false
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			if !replaced {
				out = append(out, prefix+val)
				replaced = true
			}
			continue
		}
		out = append(out, kv)
	}
	if !replaced {
		out = append(out, prefix+val)
	}
	return out
}

func envLookup(env []string, key string) (string, bool) {
	prefix := key + "="
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], prefix); ok {
			return v, true
		}
	}
	return "", false
}

func envFuncOf(env []string) home.Env {
	return func(k string) string {
		v, _ := envLookup(env, k)
		return v
	}
}

var isTestRuntime = testing.Testing

var replayChildEnvAllowedExact = map[string]bool{
	"PATH": true, "HOME": true, "USER": true, "LOGNAME": true, "SHELL": true,
	"TERM": true, "COLORTERM": true, "TMPDIR": true, "TEMP": true, "TMP": true,
	"LANG": true, "LANGUAGE": true, "TZ": true,
	"XDG_CONFIG_HOME": true, "XDG_DATA_HOME": true, "XDG_CACHE_HOME": true,
	"XDG_STATE_HOME": true, "XDG_RUNTIME_DIR": true,
	"DISPLAY": true, "TERM_PROGRAM": true, "TERM_PROGRAM_VERSION": true,
	"HTTP_PROXY": true, "HTTPS_PROXY": true, "NO_PROXY": true, "ALL_PROXY": true,
	"http_proxy": true, "https_proxy": true, "no_proxy": true, "all_proxy": true,
	"SSL_CERT_FILE": true, "SSL_CERT_DIR": true,
	"NODE_EXTRA_CA_CERTS": true, "NODE_USE_SYSTEM_CA": true,
	"REQUESTS_CA_BUNDLE": true, "CURL_CA_BUNDLE": true, "GIT_SSL_CAINFO": true,
	"GOPATH": true, "GOROOT": true, "GOMODCACHE": true, "GOCACHE": true,
	"GOTOOLCHAIN": true, "CGO_ENABLED": true,
	"NODE_PATH": true, "NODE_OPTIONS": true, "NVM_DIR": true, "VOLTA_HOME": true, "FNM_DIR": true,
	"PLAYWRIGHT_BROWSERS_PATH": true, "PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD": true,
	"GIT_EXEC_PATH":   true,
	"HOMEBREW_PREFIX": true, "HOMEBREW_CELLAR": true, "HOMEBREW_REPOSITORY": true,
	"ORCA_APP_VERSION": true, "ANTIGRAVITY_APP_DATA_DIR": true,
}

var replayChildEnvAllowedPrefixes = []string{
	"LC_",
	"CLAUDE_",
	"ANTHROPIC_",
	"IDEA_LOOP_",
	"RETRO_",
}

func allowReplayChildEnvKey(key string, allowFake bool) bool {
	if IsGithubTokenVar(key) || key == "GH_CONFIG_DIR" {
		return false
	}
	if replayChildEnvAllowedExact[key] {
		return true
	}
	for _, prefix := range replayChildEnvAllowedPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	if allowFake && strings.HasPrefix(key, "FAKE_") {
		return true
	}
	return false
}

// ReplayChildEnv filters env through an allowlist (system basics, toolchain/proxy/TLS,
// Claude/Anthropic auth, eval/runtime markers, and FAKE_* hooks under tests or custom
// test binaries), strips all GitHub token variables, and sets GH_CONFIG_DIR to ghConfigDir.
// The input slice is not mutated.
func ReplayChildEnv(env []string, ghConfigDir string) []string {
	claudeBin, _ := envLookup(env, "RETRO_CLAUDE_BIN")
	codexBin, _ := envLookup(env, "RETRO_CODEX_BIN")
	codexUnderTestBin, _ := envLookup(env, "RETRO_CODEX_UNDER_TEST_BIN")
	agyBin, _ := envLookup(env, "RETRO_AGY_BIN")
	allowFake := isTestRuntime() || strings.TrimSpace(claudeBin) != "" || strings.TrimSpace(codexBin) != "" || strings.TrimSpace(codexUnderTestBin) != "" || strings.TrimSpace(agyBin) != ""

	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if !allowReplayChildEnvKey(k, allowFake) {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "GH_CONFIG_DIR="+ghConfigDir)
	return out
}

// WithHome returns a copy of env with IDEA_LOOP_HOME set to homeDir.
func WithHome(env []string, homeDir string) []string {
	return setEnvVar(env, HomeEnv, homeDir)
}

// WithDyna returns a copy of env with IDEA_LOOP_DYNA_BIN set to bin, or env unchanged when bin is empty.
func WithDyna(env []string, bin string) []string {
	if bin == "" {
		return env
	}
	return setEnvVar(env, "IDEA_LOOP_DYNA_BIN", bin)
}

// HomeSourceOf determines where one side's temporary home comes from: "home-commit", "project-docs", or "empty".
func HomeSourceOf(c Case, side string, readsHome bool) string {
	if c.HomeCommit != "" {
		return "home-commit"
	}
	if side == "after" || readsHome {
		return "project-docs"
	}
	return "empty"
}

// HomeCopyEntries returns `docs` and existing bootstrap files from topLevel, in canonical order.
func HomeCopyEntries(topLevel []string) []string {
	have := make(map[string]bool, len(topLevel))
	for _, n := range topLevel {
		have[n] = true
	}
	candidates := append([]string{"docs"}, home.BootstrapFiles...)
	out := make([]string, 0, len(candidates))
	for _, n := range candidates {
		// idea-loop no longer reads SEO.md; the SEO skills that do live in seo-expert, which has no replay cases.
		if have[n] && n != "SEO.md" {
			out = append(out, n)
		}
	}
	return out
}

// HomeProjectName returns the lowercase project key home files a project under.
func HomeProjectName(name string) string {
	return strings.ToLower(name)
}

// HomeRemote returns trimmed origin when it normalizes as a git remote, else a synthetic non-matching remote.
func HomeRemote(origin, name string) string {
	if home.NormalizeRemote(origin) != "" {
		return strings.TrimSpace(origin)
	}
	return fmt.Sprintf("https://example.invalid/%s/%s.git", name, name)
}

// ProjectListLine formats one line of home's `## 项目` section.
func ProjectListLine(e home.Entry) string {
	return fmt.Sprintf("%s（项目）: %s. Clone from %s if missing.", e.Name, e.Path, e.Remote)
}

// HomeAgentsMd builds a minimal home AGENTS.md listing one project.
func HomeAgentsMd(e home.Entry) string {
	return strings.Join([]string{
		"# home", "", "## 设备地图", "",
		"回答关于项目的问题前，先在「项目」一节里找到项目，读它的项目地图，再去地图指的那几层。",
		"", "## 项目", "", ProjectListLine(e), "",
	}, "\n")
}

// RegisterProject updates an existing project line matching entry's remote (preserving its name and remote,
// updating only its path), or appends the entry at the end of the `## 项目` section.
func RegisterProject(agentsMd string, entry home.Entry) string {
	line := ProjectListLine(entry)
	want := home.NormalizeRemote(entry.Remote)
	lines := strings.Split(agentsMd, "\n")
	inSection := false
	lastInSection := -1
	for i := 0; i < len(lines); i++ {
		if m := h2HeadingRe.FindStringSubmatch(lines[i]); m != nil {
			inSection = m[1] == "项目"
			if inSection {
				lastInSection = i
			}
			continue
		}
		if !inSection {
			continue
		}
		if strings.TrimSpace(lines[i]) != "" {
			lastInSection = i
		}
		found := home.ParseProjects("## 项目\n" + lines[i])
		if len(found) > 0 && home.NormalizeRemote(found[0].Remote) == want {
			lines[i] = ProjectListLine(home.Entry{Name: found[0].Name, Path: entry.Path, Remote: found[0].Remote})
			return strings.Join(lines, "\n")
		}
	}
	if lastInSection < 0 {
		trimmed := strings.TrimRight(strings.Join(lines, "\n"), "\n")
		if trimmed != "" {
			trimmed += "\n"
		}
		return trimmed + "\n## 项目\n\n" + line + "\n"
	}
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:lastInSection+1]...)
	out = append(out, line)
	out = append(out, lines[lastInSection+1:]...)
	return strings.Join(out, "\n")
}

// ProjectMapMd builds `projects/<name>/AGENTS.md` for a project directory built from copied entries.
func ProjectMapMd(name, path string, copied []string) string {
	var layers []string
	var boot []string
	hasDocs := false
	for _, n := range copied {
		if n == "docs" {
			hasDocs = true
		} else {
			boot = append(boot, "`"+n+"`")
		}
	}
	if hasDocs {
		layers = append(layers, "- `docs/`：知识库（spec、工单、设计档案、决策记录）。")
	}
	if len(boot) > 0 {
		layers = append(layers, fmt.Sprintf("- 引导文件：%s。", strings.Join(boot, "、")))
	}
	if len(layers) == 0 {
		layers = []string{"- （还没有内容）"}
	}
	lines := []string{
		fmt.Sprintf("# %s 项目地图", name), "",
		fmt.Sprintf("项目。代码仓库：%s。", path), "",
		"## 几层", "",
	}
	lines = append(lines, layers...)
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

// SectionsOf extracts the named `## <name>` sections of agentsMd (outside fenced blocks), joined by a blank line.
func SectionsOf(agentsMd string, names []string) string {
	if names == nil {
		names = RuleSections
	}
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[n] = true
	}
	var out []string
	keep := false
	fenced := false
	var cur []string
	flush := func() {
		if keep && len(cur) > 0 {
			out = append(out, strings.TrimSpace(strings.Join(cur, "\n")))
		}
		cur = nil
	}
	for _, line := range strings.Split(agentsMd, "\n") {
		if fencePrefixRe.MatchString(line) {
			fenced = !fenced
		}
		if !fenced {
			if m := h2HeadingRe.FindStringSubmatch(line); m != nil {
				flush()
				keep = want[m[1]]
			}
		}
		cur = append(cur, line)
	}
	flush()
	return strings.Join(out, "\n\n")
}

// RulesMemoryMd appends sections to existing `.claude/CLAUDE.md` content.
func RulesMemoryMd(sections, existing string) string {
	head := strings.TrimRight(existing, " \t\r\n")
	body := strings.TrimRight(sections, " \t\r\n")
	if head != "" {
		return head + "\n\n" + body + "\n"
	}
	return body + "\n"
}

// PluginReadsHome reports whether the plugin's hooks/hooks.json runs `home map`.
func PluginReadsHome(pluginDir string) bool {
	if pluginDir == "" {
		return false
	}
	b, err := os.ReadFile(filepath.Join(pluginDir, "hooks", "hooks.json"))
	if err != nil {
		return false
	}
	return strings.Contains(string(b), "home map")
}

// IsPlainName reports whether n is safe as a work directory name (gives nothing away about being a test).
func IsPlainName(n string) bool {
	return plainNameRe.MatchString(n) && len(RevealingWordsIn(n)) == 0 && !testWordRe.MatchString(n)
}

// ProjectName returns the repository's own name (from origin, else basename), or "project" if it would reveal a test.
func ProjectName(repo string) string {
	var candidates []string
	if origin := OriginOf(repo); origin != "" {
		s := strings.TrimSuffix(strings.TrimRight(origin, "/"), ".git")
		idx := strings.LastIndexAny(s, "/:")
		if idx >= 0 {
			candidates = append(candidates, s[idx+1:])
		} else {
			candidates = append(candidates, s)
		}
	}
	candidates = append(candidates, filepath.Base(repo))
	for _, c := range candidates {
		if IsPlainName(c) {
			return c
		}
	}
	return "project"
}

// tmpTracker keeps track of `<tmp>/<random>` directories created by this process for cleanup on signal.
var tmpTracker = struct {
	mu   sync.Mutex
	dirs map[string]struct{}
}{dirs: map[string]struct{}{}}

// CleanTrackedTmp removes all tracked temporary parent directories.
func CleanTrackedTmp() {
	tmpTracker.mu.Lock()
	dirs := make([]string, 0, len(tmpTracker.dirs))
	for d := range tmpTracker.dirs {
		dirs = append(dirs, d)
	}
	tmpTracker.dirs = map[string]struct{}{}
	tmpTracker.mu.Unlock()
	for _, d := range dirs {
		_ = os.RemoveAll(d)
	}
}

func untrackTmp(parent string) {
	tmpTracker.mu.Lock()
	delete(tmpTracker.dirs, parent)
	tmpTracker.mu.Unlock()
}

// WorkDirFor creates `<tmpBase>/<16-hex>/<name>` and tracks its random parent directory.
// When tmpBase is empty, os.TempDir() is used.
func WorkDirFor(tmpBase, name string) (string, error) {
	if tmpBase == "" {
		tmpBase = os.TempDir()
	}
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", err
	}
	parent := filepath.Join(tmpBase, hex.EncodeToString(rnd[:]))
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmpTracker.mu.Lock()
	tmpTracker.dirs[parent] = struct{}{}
	tmpTracker.mu.Unlock()
	return dir, nil
}

// RemoveWorkDir deletes the random parent of a directory created by WorkDirFor.
func RemoveWorkDir(dir string) {
	if dir == "" {
		return
	}
	parent := filepath.Dir(dir)
	untrackTmp(parent)
	_ = os.RemoveAll(parent)
}

// StagePlugin copies src into `<tmpBase>/<random>/<plain plugin dir name>`, without the plugin's top-level `evals/`:
// it holds the cases and their material, which a run must not be able to read. A deeper dir named `evals` (a skill's
// own) is copied.
func StagePlugin(tmpBase, src, afterPlugin string) (dir string, remove func(), err error) {
	own := filepath.Base(afterPlugin)
	if !IsPlainName(own) {
		own = "plugin"
	}
	dir, err = WorkDirFor(tmpBase, own)
	if err != nil {
		return "", nil, err
	}
	if err := copyDirSkipping(src, dir, filepath.Join(src, "evals")); err != nil {
		RemoveWorkDir(dir)
		return "", nil, err
	}
	return dir, func() { RemoveWorkDir(dir) }, nil
}

// CopyDir recursively copies src into dst (merging into dst if it exists), preserving permissions and symlinks.
func CopyDir(src, dst string) error {
	return copyDirSkipping(src, dst, "")
}

func copyDirSkipping(src, dst, skip string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if skip != "" && path == skip {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			_ = os.Remove(target)
			return os.Symlink(link, target)
		}
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}

func copyFile(src, dst string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func gitCmd(cwd string, args ...string) ([]byte, error) {
	full := append([]string{"-c", "user.name=retro", "-c", "user.email=retro@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = cwd
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s failed: %s", strings.Join(args, " "), strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// ExtractArchive unpacks `git archive <treeish>` from repo into a fresh dest directory.
func ExtractArchive(repo, treeish, dest string) error {
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	tarBytes, err := gitCmd(repo, "archive", treeish)
	if err != nil {
		return err
	}
	return untar(dest, tarBytes)
}

func untar(dest string, data []byte) error {
	cmd := exec.Command("tar", "-x", "-C", dest)
	cmd.Dir = dest
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("tar -x -C %s failed: %s", dest, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// PrepareProject unpacks commit from repo into dest, runs beforeCommit (if non-nil), and makes an initial git commit.
func PrepareProject(repo, commit, dest string, beforeCommit func(string) error) error {
	if err := ExtractArchive(repo, commit, dest); err != nil {
		return err
	}
	if beforeCommit != nil {
		if err := beforeCommit(dest); err != nil {
			return err
		}
	}
	if _, err := gitCmd(dest, "init", "-q"); err != nil {
		return err
	}
	if _, err := gitCmd(dest, "add", "-A"); err != nil {
		return err
	}
	if _, err := gitCmd(dest, "commit", "-q", "-m", "project at "+commit); err != nil {
		return err
	}
	return nil
}

// OriginOf returns the `origin` remote URL of repo, or "" when unset.
func OriginOf(repo string) string {
	cmd := exec.Command("git", "remote", "get-url", "origin")
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ConnectOrigin sets `origin` on project with a non-pushable push URL.
func ConnectOrigin(project, remote string) error {
	if _, err := gitCmd(project, "remote", "add", "origin", remote); err != nil {
		return err
	}
	_, err := gitCmd(project, "remote", "set-url", "--push", "origin", noPushURL)
	return err
}

func bareRepoURL(bareDir string) string {
	slashed := filepath.ToSlash(bareDir)
	if !strings.HasPrefix(slashed, "/") {
		return "file:///" + slashed
	}
	return "file://" + slashed
}

// ConnectFrozenOrigin creates a temporary bare repository containing only project's current HEAD
// commit (as `main`), points `origin` fetches at it via local `url.<bare>.insteadOf` while keeping
// `remote.origin.url` as remote and `pushurl` as noPushURL, and fetches `origin` once so
// `refs/remotes/origin/main` exists immediately. Callers that run older `dyna` binaries in the
// sandbox should also install InstallGitOriginShim so `git remote get-url origin` prints remote.
func ConnectFrozenOrigin(project, remote, tmpBase string) (bareDir string, remove func(), err error) {
	bareDir, err = WorkDirFor(tmpBase, "origin.git")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { RemoveWorkDir(bareDir) }
	if _, err := gitCmd(bareDir, "init", "-q", "--bare", "-b", "main"); err != nil {
		cleanup()
		return "", nil, err
	}
	if _, err := gitCmd(project, "push", "-q", "--no-verify", bareDir, "HEAD:refs/heads/main"); err != nil {
		cleanup()
		return "", nil, err
	}
	if err := ConnectOrigin(project, remote); err != nil {
		cleanup()
		return "", nil, err
	}
	bareURL := bareRepoURL(bareDir)
	if _, err := gitCmd(project, "config", "--local", "url."+bareURL+".insteadOf", remote); err != nil {
		cleanup()
		return "", nil, err
	}
	if _, err := gitCmd(project, "fetch", "-q", "origin"); err != nil {
		cleanup()
		return "", nil, err
	}
	return bareDir, cleanup, nil
}

// PreparedHome describes the temporary home built for one side of a run.
type PreparedHome struct {
	Dir    string
	Source string
	Base   string // commit SHA; "" for empty without rules
	Rules  string // extracted rule sections; "" when none
}

// PrepareHomeOptions configures PrepareHome.
type PrepareHomeOptions struct {
	Case      Case
	Side      string
	Repo      string
	HomeRepo  string
	CasesRoot string
	Project   string
	Name      string
	Plugin    string
	DynaBin   string
	Env       []string
	TmpBase   string
}

// PrepareHome builds a temporary home git repository for one side of a replay or route run.
func PrepareHome(o PrepareHomeOptions) (PreparedHome, error) {
	source := HomeSourceOf(o.Case, o.Side, PluginReadsHome(o.Plugin))
	dir, err := WorkDirFor(o.TmpBase, "home")
	if err != nil {
		return PreparedHome{}, err
	}
	withRules := o.Plugin != "" && fileExists(filepath.Join(o.Plugin, filepath.FromSlash(RulesFile)))
	if source == "empty" && !withRules {
		return PreparedHome{Dir: dir, Source: source}, nil
	}
	key := HomeProjectName(o.Name)
	entry := home.Entry{Name: key, Path: o.Project, Remote: HomeRemote(OriginOf(o.Repo), o.Name)}

	switch source {
	case "project-docs":
		if _, err := gitCmd(dir, "init", "-q", "-b", "main"); err != nil {
			return PreparedHome{}, err
		}
		lsOut, err := gitCmd(o.Repo, "ls-tree", "--name-only", o.Case.Commit)
		if err != nil {
			return PreparedHome{}, err
		}
		var topLevel []string
		for _, l := range strings.Split(string(lsOut), "\n") {
			if l != "" {
				topLevel = append(topLevel, l)
			}
		}
		copied := HomeCopyEntries(topLevel)
		projectDir := filepath.Join(dir, "projects", key)
		if err := os.MkdirAll(projectDir, 0o755); err != nil {
			return PreparedHome{}, err
		}
		if len(copied) > 0 {
			args := append([]string{"archive", o.Case.Commit, "--"}, copied...)
			tarBytes, err := gitCmd(o.Repo, args...)
			if err != nil {
				return PreparedHome{}, err
			}
			if err := untar(projectDir, tarBytes); err != nil {
				return PreparedHome{}, err
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(HomeAgentsMd(entry)), 0o644); err != nil {
			return PreparedHome{}, err
		}
		if err := os.WriteFile(filepath.Join(projectDir, "AGENTS.md"), []byte(ProjectMapMd(key, o.Project, copied)), 0o644); err != nil {
			return PreparedHome{}, err
		}
	case "home-commit":
		if o.HomeRepo == "" {
			return PreparedHome{}, fmt.Errorf("%s 带 home_commit，要用 --home-repo <dir> 说明 home 仓库在哪", o.Case.Name)
		}
		if err := ExtractArchive(o.HomeRepo, o.Case.HomeCommit, dir); err != nil {
			return PreparedHome{}, err
		}
		agentsPath := filepath.Join(dir, "AGENTS.md")
		existing := ""
		if b, err := os.ReadFile(agentsPath); err == nil {
			existing = string(b)
		}
		if err := os.WriteFile(agentsPath, []byte(RegisterProject(existing, entry)), 0o644); err != nil {
			return PreparedHome{}, err
		}
		if _, err := gitCmd(dir, "init", "-q", "-b", "main"); err != nil {
			return PreparedHome{}, err
		}
	default:
		if _, err := gitCmd(dir, "init", "-q", "-b", "main"); err != nil {
			return PreparedHome{}, err
		}
	}

	if source != "empty" {
		docsDir := filepath.Join(dir, "projects", key, "docs")
		if !fileExists(docsDir) {
			if err := os.MkdirAll(docsDir, 0o755); err != nil {
				return PreparedHome{}, err
			}
			if err := os.WriteFile(filepath.Join(docsDir, ".gitkeep"), nil, 0o644); err != nil {
				return PreparedHome{}, err
			}
		}
	}

	if o.Case.HomeFixture != "" && source != "empty" {
		projectDir := filepath.Join(dir, "projects", key)
		if err := os.MkdirAll(projectDir, 0o755); err != nil {
			return PreparedHome{}, err
		}
		if err := SeedFixture(projectDir, filepath.Join(o.CasesRoot, "cases", o.Case.Name, o.Case.HomeFixture)); err != nil {
			return PreparedHome{}, err
		}
	}

	rules, err := ApplyHomeRules(dir, o.Plugin, o.DynaBin, o.Env, o.TmpBase)
	if err != nil {
		return PreparedHome{}, err
	}
	if _, err := gitCmd(dir, "add", "-A"); err != nil {
		return PreparedHome{}, err
	}
	if _, err := gitCmd(dir, "commit", "-q", "-m", "home at the start of the run"); err != nil {
		return PreparedHome{}, err
	}
	baseOut, err := gitCmd(dir, "rev-parse", "HEAD")
	if err != nil {
		return PreparedHome{}, err
	}
	return PreparedHome{
		Dir:    dir,
		Source: source,
		Base:   strings.TrimSpace(string(baseOut)),
		Rules:  rules,
	}, nil
}

// ApplyHomeRules writes the plugin's fixed text (home-rules.md) into the temporary home's AGENTS.md.
// When dynaBin is specified, it invokes that binary (`home config apply --only rules`); otherwise it runs
// home.ApplyConfig directly in-process with a throwaway HOME.
func ApplyHomeRules(homeDir, pluginDir, dynaBin string, env []string, tmpBase string) (string, error) {
	if pluginDir == "" || !fileExists(filepath.Join(pluginDir, filepath.FromSlash(RulesFile))) {
		return "", nil
	}
	agentsPath := filepath.Join(homeDir, "AGENTS.md")
	if !fileExists(agentsPath) {
		if err := os.WriteFile(agentsPath, []byte("# home\n"), 0o644); err != nil {
			return "", err
		}
	}
	scratch, err := WorkDirFor(tmpBase, "config-home")
	if err != nil {
		return "", err
	}
	defer RemoveWorkDir(scratch)

	root := filepath.Join(scratch, "plugins", "cache", "replay", "idea-loop", "0")
	if err := os.MkdirAll(filepath.Join(root, ".claude-plugin"), 0o755); err != nil {
		return "", err
	}
	manifestSrc := filepath.Join(pluginDir, ".claude-plugin", "plugin.json")
	manifestBytes := []byte(`{"name":"idea-loop"}`)
	if b, err := os.ReadFile(manifestSrc); err == nil {
		manifestBytes = b
	}
	if err := os.WriteFile(filepath.Join(root, ".claude-plugin", "plugin.json"), manifestBytes, 0o644); err != nil {
		return "", err
	}
	rulesDst := filepath.Join(root, filepath.FromSlash(RulesFile))
	if err := copyFile(filepath.Join(pluginDir, filepath.FromSlash(RulesFile)), rulesDst, 0o644); err != nil {
		return "", err
	}

	baseEnv := env
	if baseEnv == nil {
		baseEnv = os.Environ()
	}
	runEnv := setEnvVar(setEnvVar(setEnvVar(baseEnv, "HOME", scratch), HomeEnv, homeDir), "IDEA_LOOP_PLUGIN_ROOT", root)

	if dynaBin != "" {
		cmd := exec.Command(dynaBin, "home", "config", "apply", "--only", "rules")
		cmd.Env = runEnv
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			detail := strings.TrimSpace(stderr.String())
			if detail == "" {
				detail = strings.TrimSpace(stdout.String())
			}
			if detail == "" {
				detail = err.Error()
			}
			return "", fmt.Errorf("把固定文案写进临时 home 失败（dyna home config apply --only rules，要 0.0.9 或更新的 dyna；--after-dyna 或 IDEA_LOOP_DYNA_BIN 指向本地编的那份）：%s", detail)
		}
	} else {
		if _, err := home.ApplyConfig(envFuncOf(runEnv), root, []string{"rules"}, time.Now()); err != nil {
			return "", fmt.Errorf("把固定文案写进临时 home 失败（dyna home config apply --only rules，要 0.0.9 或更新的 dyna；--after-dyna 或 IDEA_LOOP_DYNA_BIN 指向本地编的那份）：%v", err)
		}
	}

	b, err := os.ReadFile(agentsPath)
	if err != nil {
		return "", err
	}
	return SectionsOf(string(b), RuleSections), nil
}

// SeedRulesMemory appends rules into `<project>/.claude/CLAUDE.md` and commits it, returning HEAD SHA.
func SeedRulesMemory(project, rules string) (string, error) {
	if rules != "" {
		file := filepath.Join(project, filepath.FromSlash(RulesMemoryFile))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return "", err
		}
		existing := ""
		if b, err := os.ReadFile(file); err == nil {
			existing = string(b)
		}
		if err := os.WriteFile(file, []byte(RulesMemoryMd(rules, existing)), 0o644); err != nil {
			return "", err
		}
		if _, err := gitCmd(project, "add", "-A"); err != nil {
			return "", err
		}
		if _, err := gitCmd(project, "commit", "-q", "-m", "the fixed text, where the session reads it"); err != nil {
			return "", err
		}
	}
	out, err := gitCmd(project, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func readJSONObject(dir, rel string) (map[string]any, error) {
	file := filepath.Join(dir, rel)
	b, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	var parsed any
	if err := json.Unmarshal(b, &parsed); err != nil {
		return nil, fmt.Errorf("%s 不是合法 JSON，没法把浏览器写进去（用例带 browser: true）：%v", rel, err)
	}
	m, ok := parsed.(map[string]any)
	if !ok || m == nil {
		return nil, fmt.Errorf("%s 不是一个 JSON 对象，没法把浏览器写进去（用例带 browser: true）", rel)
	}
	return m, nil
}

// SeedBrowser merges a headless isolated playwright server into `.mcp.json` and
// `enableAllProjectMcpServers: true` into `.claude/settings.json`.
func SeedBrowser(project string) error {
	mcp, err := readJSONObject(project, ".mcp.json")
	if err != nil {
		return err
	}
	settings, err := readJSONObject(project, filepath.Join(".claude", "settings.json"))
	if err != nil {
		return err
	}
	servers, ok := mcp["mcpServers"].(map[string]any)
	if !ok || servers == nil {
		servers = map[string]any{}
	}
	servers["playwright"] = BrowserMCPServer
	mcp["mcpServers"] = servers
	if err := writeJSONFile(filepath.Join(project, ".mcp.json"), mcp); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(project, ".claude"), 0o755); err != nil {
		return err
	}
	settings["enableAllProjectMcpServers"] = true
	return writeJSONFile(filepath.Join(project, ".claude", "settings.json"), settings)
}

func writeJSONFile(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// SeedFixture copies a case's fixture folder into project at the same relative paths.
func SeedFixture(project, fixtureDir string) error {
	st, err := os.Stat(fixtureDir)
	if err != nil || !st.IsDir() {
		return fmt.Errorf("夹具文件夹不存在：%s", fixtureDir)
	}
	return CopyDir(fixtureDir, project)
}

// HomeProblem returns an error description when a case with home_commit lacks homeRepo or the commit, else "".
func HomeProblem(c Case, homeRepo string) string {
	if c.HomeCommit == "" {
		return ""
	}
	if homeRepo == "" {
		return fmt.Sprintf("%s: 带 home_commit，要用 --home-repo <dir> 说明 home 仓库在哪", c.Name)
	}
	cmd := exec.Command("git", "cat-file", "-e", c.HomeCommit+"^{commit}")
	cmd.Dir = homeRepo
	if err := cmd.Run(); err != nil {
		return fmt.Sprintf("%s: %s 里没有提交 %s（home_commit）", c.Name, homeRepo, c.HomeCommit)
	}
	return ""
}

// PluginRelDirOf returns the plugin's relative dir inside its git repository ("" at root),
// or its own basename when outside any git repository.
func PluginRelDirOf(pluginDir string) string {
	out, err := gitCmd(pluginDir, "rev-parse", "--show-prefix")
	if err != nil {
		return filepath.Base(pluginDir)
	}
	return strings.TrimRight(strings.TrimSpace(string(out)), "/")
}

func manifestNameOf(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, ".claude-plugin", "plugin.json"))
	if err != nil {
		return ""
	}
	var m struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(b, &m) != nil {
		return ""
	}
	return m.Name
}

func pluginNameOf(dir, fallback string) string {
	if name := manifestNameOf(dir); name != "" {
		return name
	}
	if fallback != "" {
		return fallback
	}
	return filepath.Base(dir)
}

func allFilesUnder(dir string) []string {
	if !fileExists(dir) {
		return nil
	}
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == dir {
			return nil
		}
		name := d.Name()
		if name == ".git" || name == ".DS_Store" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			if rel, err := filepath.Rel(dir, path); err == nil {
				out = append(out, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func nonDotFilesUnder(dir, prefix string) []string {
	if !fileExists(dir) {
		return nil
	}
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == dir {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			if rel, err := filepath.Rel(dir, path); err == nil {
				out = append(out, prefix+filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// PluginDiffOf returns sorted relative paths of every file that differs between beforeDir and afterDir,
// excluding top-level `evals/`.
func PluginDiffOf(beforeDir, afterDir string) []string {
	seen := map[string]bool{}
	for _, rel := range allFilesUnder(beforeDir) {
		seen[rel] = true
	}
	for _, rel := range allFilesUnder(afterDir) {
		seen[rel] = true
	}
	var out []string
	for rel := range seen {
		if strings.HasPrefix(rel, "evals/") {
			continue
		}
		bPath := filepath.Join(beforeDir, filepath.FromSlash(rel))
		aPath := filepath.Join(afterDir, filepath.FromSlash(rel))
		bBytes, bErr := os.ReadFile(bPath)
		aBytes, aErr := os.ReadFile(aPath)
		if bErr != nil || aErr != nil || !bytes.Equal(bBytes, aBytes) {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

// SwapPluginFiles replaces files listed in diff inside `<project>/<relDir>` with sidePlugin's version
// (or deletes them if absent in sidePlugin), only when `<project>/<relDir>` holds the same-named plugin.
func SwapPluginFiles(project, relDir, afterPlugin, sidePlugin string, diff []string) bool {
	here := filepath.Join(project, filepath.FromSlash(relDir))
	name := manifestNameOf(afterPlugin)
	if name == "" || manifestNameOf(here) != name {
		return false
	}
	for _, rel := range diff {
		from := filepath.Join(sidePlugin, filepath.FromSlash(rel))
		to := filepath.Join(here, filepath.FromSlash(rel))
		if info, err := os.Stat(from); err == nil && !info.IsDir() {
			_ = copyFile(from, to, info.Mode().Perm())
		} else {
			_ = os.Remove(to)
		}
	}
	return true
}

// ChangeSet describes files added or modified under skills/, agents/, and runtime/,
// plus the skills and agents they belong to.
type ChangeSet struct {
	Files  []string
	Skills []string
	Agents []string
}

// ChangeSetOf computes the ChangeSet between beforeDir and afterDir.
func ChangeSetOf(beforeDir, afterDir, pluginName string) ChangeSet {
	plugin := pluginNameOf(afterDir, pluginName)
	var files []string
	for _, top := range []string{"skills", "agents", "runtime"} {
		for _, rel := range nonDotFilesUnder(filepath.Join(afterDir, top), top+"/") {
			oldBytes, oldErr := os.ReadFile(filepath.Join(beforeDir, filepath.FromSlash(rel)))
			newBytes, newErr := os.ReadFile(filepath.Join(afterDir, filepath.FromSlash(rel)))
			if newErr != nil {
				continue
			}
			if oldErr != nil || !bytes.Equal(oldBytes, newBytes) {
				files = append(files, rel)
			}
		}
	}
	sort.Strings(files)

	skillSet := map[string]bool{}
	agentSet := map[string]bool{}
	for _, rel := range files {
		parts := strings.Split(rel, "/")
		if parts[0] == "agents" && len(parts) == 2 && strings.HasSuffix(parts[1], ".md") {
			agentSet[plugin+":"+strings.TrimSuffix(parts[1], ".md")] = true
		}
		if parts[0] != "skills" {
			continue
		}
		for n := len(parts) - 1; n >= 2; n-- {
			cand := filepath.Join(append([]string{afterDir}, append(parts[:n], "SKILL.md")...)...)
			if fileExists(cand) {
				skillSet[plugin+":"+parts[n-1]] = true
				break
			}
		}
	}
	skills := make([]string, 0, len(skillSet))
	for s := range skillSet {
		skills = append(skills, s)
	}
	sort.Strings(skills)
	agents := make([]string, 0, len(agentSet))
	for a := range agentSet {
		agents = append(agents, a)
	}
	sort.Strings(agents)
	return ChangeSet{Files: files, Skills: skills, Agents: agents}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
