package eval

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

// Route runner defaults and limits.
const (
	RouteMaxTurns      = 6
	RouteTimeoutSec    = 180
	RouteCostPerCase   = 0.6
	DefaultRouteBudget = 25.0
	DefaultRouteOut    = "/tmp/idea-loop-route"
)

// ModelEnvVars are the environment variables that decide the model or alias target for a session.
var ModelEnvVars = []string{
	"ANTHROPIC_MODEL",
	"ANTHROPIC_DEFAULT_OPUS_MODEL",
	"ANTHROPIC_DEFAULT_SONNET_MODEL",
	"ANTHROPIC_DEFAULT_HAIKU_MODEL",
}

var (
	// RouteNameRe matches valid route case directory names: lowercase letters, digits, up to 7 hyphens.
	RouteNameRe        = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+){0,7}$`)
	routeSlashPromptRe = regexp.MustCompile(`^\s*/\S`)
	frontmatterRe      = regexp.MustCompile(`^---\r?\n([\s\S]*?)\r?\n---`)
	disableModelInvRe  = regexp.MustCompile(`(?m)^disable-model-invocation:\s*true\s*$`)
	frontmatterNameRe  = regexp.MustCompile(`(?m)^name:\s*(.+?)\s*$`)
	descLineRe         = regexp.MustCompile(`^description:`)
	nonSpaceStartRe    = regexp.MustCompile(`^\S`)
	multiSpaceRe       = regexp.MustCompile(`\s+`)

	routeAllowedFields = []string{
		"repo", "commit", "home_commit", "prompt", "expect_skills", "expect_references",
		"forbid_skills", "source", "synthetic_basis", "known_fail", "max_turns",
	}
	routeAllowedFieldSet = func() map[string]bool {
		m := make(map[string]bool, len(routeAllowedFields))
		for _, f := range routeAllowedFields {
			m[f] = true
		}
		return m
	}()
)

// RouteCase is one route case loaded from `<cases-root>/cases/<name>/case.json`.
type RouteCase struct {
	Name             string         `json:"name"`
	Repo             string         `json:"repo,omitempty"`
	Commit           string         `json:"commit"`
	HomeCommit       string         `json:"home_commit,omitempty"`
	Prompt           string         `json:"prompt"`
	ExpectSkills     []string       `json:"expect_skills"`
	ExpectReferences []string       `json:"expect_references,omitempty"`
	ForbidSkills     []string       `json:"forbid_skills,omitempty"`
	Source           string         `json:"source,omitempty"`
	SyntheticBasis   string         `json:"synthetic_basis,omitempty"`
	KnownFail        *int           `json:"known_fail,omitempty"`
	MaxTurns         *int           `json:"max_turns,omitempty"`
	Raw              map[string]any `json:"-"`
}

// RouteCaseEntry is the result of reading one case directory under `cases/`.
type RouteCaseEntry struct {
	Name     string
	Case     *RouteCase
	Problems []CaseProblem
}

func isSafeInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
			return 0, false
		}
		if n < -9007199254740991 || n > 9007199254740991 {
			return 0, false
		}
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	default:
		return 0, false
	}
}

func validateStringList(v any, field string, minLen int) string {
	arr, ok := v.([]any)
	if !ok {
		// Also accept []string when called from Go structs.
		if ss, ok2 := v.([]string); ok2 {
			arr = make([]any, len(ss))
			for i, s := range ss {
				arr[i] = s
			}
			ok = true
		}
	}
	suffix := ""
	if minLen > 0 {
		suffix = "，至少一项"
	}
	if !ok || len(arr) < minLen {
		return fmt.Sprintf("%s 要写成字符串列表%s", field, suffix)
	}
	seen := make(map[string]bool, len(arr))
	for _, item := range arr {
		s, ok := isFilled(item)
		if !ok {
			return fmt.Sprintf("%s 要写成字符串列表%s", field, suffix)
		}
		if seen[s] {
			return fmt.Sprintf("%s 里有重复的项", field)
		}
		seen[s] = true
	}
	return ""
}

func stringSliceFromAny(v any) []string {
	switch a := v.(type) {
	case []string:
		return append([]string(nil), a...)
	case []any:
		out := make([]string, 0, len(a))
		for _, item := range a {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

// ValidateRouteCaseRaw validates a decoded JSON value representing a route case.json.
func ValidateRouteCaseRaw(raw any) []CaseProblem {
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return []CaseProblem{{Field: "case", Message: "case.json 不是一个对象"}}
	}
	var problems []CaseProblem
	need := func(field, message string) {
		problems = append(problems, CaseProblem{Field: field, Message: message})
	}

	var unknownKeys []string
	for k := range m {
		if k != "name" && !routeAllowedFieldSet[k] {
			unknownKeys = append(unknownKeys, k)
		}
	}
	sort.Strings(unknownKeys)
	for _, k := range unknownKeys {
		need(k, fmt.Sprintf("没有 %s 这个字段（可以写的：%s）", k, strings.Join(routeAllowedFields, "、")))
	}

	if v, exists := m["repo"]; exists {
		if _, ok := isFilled(v); !ok {
			need("repo", "repo 要写 home 项目清单里的项目名；省略就是本仓库")
		}
	}

	if s, ok := isFilled(m["commit"]); !ok {
		need("commit", "缺提交号：这句话说出口时项目的状态")
	} else if !CommitRe.MatchString(strings.TrimSpace(s)) {
		need("commit", fmt.Sprintf("提交号 %q 不是 7–40 位十六进制的提交 id", s))
	}

	if v, exists := m["home_commit"]; exists {
		s, ok := isFilled(v)
		if !ok || !CommitRe.MatchString(strings.TrimSpace(s)) {
			need("home_commit", fmt.Sprintf("home_commit %s 不是 7–40 位十六进制的提交 id（它是 home 仓库里的提交；用不到就别写这个字段）", jsonRepr(v)))
		}
	}

	if s, ok := isFilled(m["prompt"]); !ok {
		need("prompt", "缺 prompt：人的原话")
	} else {
		if hit := RevealingWordsIn(s); len(hit) > 0 {
			var quoted strings.Builder
			for _, w := range hit {
				quoted.WriteString("「")
				quoted.WriteString(w)
				quoted.WriteString("」")
			}
			need("prompt", fmt.Sprintf("prompt 里出现了会让被测的 agent 看出自己在被测的词（%s）：写成人当时说的话，别的说明不要加", quoted.String()))
		}
		if routeSlashPromptRe.MatchString(s) {
			need("prompt", "prompt 以斜杠命令开头：斜杠命令不走路由（harness 直接加载那个 skill），路由用例测的是一句自然的话")
		}
	}

	expectProb := validateStringList(m["expect_skills"], "expect_skills", 1)
	if expectProb != "" {
		need("expect_skills", expectProb+"：这句话必须加载哪些 skill")
	}

	if v, exists := m["expect_references"]; exists {
		if p := validateStringList(v, "expect_references", 1); p != "" {
			need("expect_references", p+"（写相对插件根的路径；用不到就别写这个字段）")
		} else {
			for _, r := range stringSliceFromAny(v) {
				if strings.HasPrefix(r, "/") || strings.Contains(r, "..") {
					need("expect_references", "expect_references 写相对插件根的路径（不以 / 开头，不含 ..）")
					break
				}
			}
		}
	}

	if v, exists := m["forbid_skills"]; exists {
		if p := validateStringList(v, "forbid_skills", 1); p != "" {
			need("forbid_skills", p+"（用不到就别写这个字段）")
		} else if expectProb == "" {
			expSet := map[string]bool{}
			for _, s := range stringSliceFromAny(m["expect_skills"]) {
				expSet[s] = true
			}
			for _, s := range stringSliceFromAny(v) {
				if expSet[s] {
					need("forbid_skills", "forbid_skills 里的 skill 同时在 expect_skills 里：一个 skill 不能既必须又不许加载")
					break
				}
			}
		}
	}

	_, hasSource := isFilled(m["source"])
	_, hasBasis := isFilled(m["synthetic_basis"])
	switch {
	case hasSource && hasBasis:
		need("synthetic_basis", "source 和 synthetic_basis 冲突：只填一个。原话出自哪个会话哪天填 source；没有真实原话填 synthetic_basis")
	case !hasSource && !hasBasis:
		need("source", "缺原话的来源，二选一：source（出自哪个会话、哪天）或 synthetic_basis（没有真实原话：从哪个 description 的哪个触发词写的）")
	}

	if v, exists := m["known_fail"]; exists {
		n, ok := isSafeInt(v)
		if !ok || n <= 0 {
			need("known_fail", "known_fail 要写 issue 号（正整数）；没有已知不过的问题就别写这个字段")
		}
	}

	if v, exists := m["max_turns"]; exists {
		n, ok := isSafeInt(v)
		if !ok || n < 1 || n > RouteMaxTurns {
			need("max_turns", fmt.Sprintf("max_turns 要写 1 到 %d 的整数（默认 %d，只能更小）", RouteMaxTurns, RouteMaxTurns))
		}
	}

	return problems
}

func routeCaseFromRaw(name string, m map[string]any) *RouteCase {
	rawCopy := make(map[string]any, len(m)+1)
	rawCopy["name"] = name
	for k, v := range m {
		rawCopy[k] = v
	}
	c := &RouteCase{
		Name: name,
		Raw:  rawCopy,
	}
	strField := func(k string) string {
		s, _ := m[k].(string)
		return s
	}
	c.Repo = strField("repo")
	c.Commit = strField("commit")
	c.HomeCommit = strField("home_commit")
	c.Prompt = strField("prompt")
	c.ExpectSkills = stringSliceFromAny(m["expect_skills"])
	c.ExpectReferences = stringSliceFromAny(m["expect_references"])
	c.ForbidSkills = stringSliceFromAny(m["forbid_skills"])
	c.Source = strField("source")
	c.SyntheticBasis = strField("synthetic_basis")
	if v, exists := m["known_fail"]; exists {
		if n, ok := isSafeInt(v); ok {
			c.KnownFail = &n
		}
	}
	if v, exists := m["max_turns"]; exists {
		if n, ok := isSafeInt(v); ok {
			c.MaxTurns = &n
		}
	}
	return c
}

// ReadRouteCases reads every directory under `<root>/cases`, validates it, and returns entries sorted by name.
func ReadRouteCases(root string) []RouteCaseEntry {
	dir := filepath.Join(root, "cases")
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return []RouteCaseEntry{}
	}
	out := make([]RouteCaseEntry, 0, len(dirEntries))
	for _, e := range dirEntries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		var problems []CaseProblem
		var rc *RouteCase
		if !RouteNameRe.MatchString(name) {
			problems = append(problems, CaseProblem{Field: "name", Message: "用例目录名要是小写字母、数字加连字符"})
		}
		file := filepath.Join(dir, name, "case.json")
		b, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			problems = append(problems, CaseProblem{Field: "case.json", Message: "缺 case.json"})
		} else if err != nil {
			problems = append(problems, CaseProblem{Field: "case.json", Message: fmt.Sprintf("case.json 读取失败：%v", err)})
		} else {
			var parsed any
			if err := json.Unmarshal(b, &parsed); err != nil {
				problems = append(problems, CaseProblem{Field: "case.json", Message: fmt.Sprintf("case.json 不是合法 JSON：%v", err)})
			} else {
				problems = append(problems, ValidateRouteCaseRaw(parsed)...)
				if m, ok := parsed.(map[string]any); ok && m != nil {
					rc = routeCaseFromRaw(name, m)
				}
			}
		}
		out = append(out, RouteCaseEntry{Name: name, Case: rc, Problems: problems})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// RouteProblems flattens all format problems across read route case entries.
func RouteProblems(entries []RouteCaseEntry) []CaseProblem {
	out := []CaseProblem{}
	for _, e := range entries {
		for _, p := range e.Problems {
			out = append(out, CaseProblem{Case: e.Name, Field: p.Field, Message: p.Message})
		}
	}
	return out
}

// ---------- judging ----------

// LoadOrder resolves bare skill names against available skills, keeping order and repeats.
func LoadOrder(names, available []string) []string {
	availSet := make(map[string]bool, len(available))
	for _, a := range available {
		availSet[a] = true
	}
	out := make([]string, len(names))
	for i, n := range names {
		if availSet[n] || strings.Contains(n, ":") {
			out[i] = n
			continue
		}
		suffix := ":" + n
		var hits []string
		for _, a := range available {
			if strings.HasSuffix(a, suffix) {
				hits = append(hits, a)
			}
		}
		if len(hits) == 1 {
			out[i] = hits[0]
		} else {
			out[i] = n
		}
	}
	return out
}

// LoadedSkills resolves bare skill names against available skills, returning sorted unique names.
func LoadedSkills(names, available []string) []string {
	resolved := LoadOrder(names, available)
	seen := make(map[string]bool, len(resolved))
	out := make([]string, 0, len(resolved))
	for _, s := range resolved {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// RouteVerdict is the judgment of one route attempt against its case.
type RouteVerdict struct {
	Pass              bool
	MissingSkills     []string
	ExtraSkills       []string
	MissingReferences []string
	Loaded            []string
	Order             []string // nil when order was not provided
	ExpectedLoaded    bool
}

// JudgeRoute judges a session's loaded skills, load order (pass nil when unavailable), and plugin file reads.
func JudgeRoute(c RouteCase, loaded []string, order []string, pluginFiles map[string]int) RouteVerdict {
	has := make(map[string]bool, len(loaded))
	for _, s := range loaded {
		has[s] = true
	}
	expectSet := make(map[string]bool, len(c.ExpectSkills))
	missingSkills := []string{}
	for _, s := range c.ExpectSkills {
		expectSet[s] = true
		if !has[s] {
			missingSkills = append(missingSkills, s)
		}
	}
	firstExpected := -1
	if order != nil {
		for i, s := range order {
			if expectSet[s] {
				firstExpected = i
				break
			}
		}
	}
	before := map[string]bool{}
	if order != nil {
		limit := len(order)
		if firstExpected >= 0 {
			limit = firstExpected
		}
		for _, s := range order[:limit] {
			before[s] = true
		}
	} else {
		for _, s := range loaded {
			before[s] = true
		}
	}
	extraSkills := []string{}
	for _, s := range c.ForbidSkills {
		if before[s] {
			extraSkills = append(extraSkills, s)
		}
	}
	missingReferences := []string{}
	for _, r := range c.ExpectReferences {
		if pluginFiles[r] <= 0 {
			missingReferences = append(missingReferences, r)
		}
	}
	loadedCopy := append([]string{}, loaded...)
	var orderCopy []string
	if order != nil {
		orderCopy = append([]string{}, order...)
	}
	return RouteVerdict{
		Pass:              len(missingSkills) == 0 && len(extraSkills) == 0 && len(missingReferences) == 0,
		MissingSkills:     missingSkills,
		ExtraSkills:       extraSkills,
		MissingReferences: missingReferences,
		Loaded:            loadedCopy,
		Order:             orderCopy,
		ExpectedLoaded:    firstExpected >= 0,
	}
}

// UnknownSkills returns case skill names (expect_skills + forbid_skills, deduplicated) absent from available.
func UnknownSkills(c RouteCase, available []string) []string {
	avail := make(map[string]bool, len(available))
	for _, a := range available {
		avail[a] = true
	}
	seen := map[string]bool{}
	out := []string{}
	for _, list := range [][]string{c.ExpectSkills, c.ForbidSkills} {
		for _, s := range list {
			if !seen[s] {
				seen[s] = true
				if !avail[s] {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// FailureLines builds the human-readable failure diagnostic lines for a route verdict.
func FailureLines(c RouteCase, j RouteVerdict) []string {
	prompt := strings.TrimSpace(multiSpaceRe.ReplaceAllString(c.Prompt, " "))
	lines := []string{"原话：" + prompt}
	if len(j.MissingSkills) > 0 {
		lines = append(lines, fmt.Sprintf("缺了：%s（该加载，没加载）", strings.Join(j.MissingSkills, "、")))
	}
	if len(j.ExtraSkills) > 0 {
		when := ""
		if j.ExpectedLoaded {
			when = "在期望的 skill 之前"
		}
		lines = append(lines, fmt.Sprintf("多了：%s（不该加载，%s加载了）", strings.Join(j.ExtraSkills, "、"), when))
	}
	if len(j.MissingReferences) > 0 {
		lines = append(lines, fmt.Sprintf("缺读：%s（该读到，没读到）", strings.Join(j.MissingReferences, "、")))
	}
	loadedText := "（没有加载任何 skill）"
	if len(j.Loaded) > 0 {
		loadedText = strings.Join(j.Loaded, "、")
	}
	lines = append(lines, "实际加载了："+loadedText)
	if len(j.Order) > 0 {
		lines = append(lines, "加载的先后："+strings.Join(j.Order, " → "))
	}
	return lines
}

// ---------- which skills have a case ----------

func frontmatterNameOf(skillMd string) string {
	m := frontmatterRe.FindStringSubmatch(skillMd)
	if m == nil {
		return ""
	}
	nm := frontmatterNameRe.FindStringSubmatch(m[1])
	if nm == nil {
		return ""
	}
	s := strings.TrimSpace(nm[1])
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		s = s[1 : len(s)-1]
	}
	return s
}

// PluginSkills returns sorted unique `<plugin>:<name>` skills for every SKILL.md under `<pluginRoot>/skills/`.
// Supports both categorized (`skills/<category>/<skill>/SKILL.md`) and flat (`skills/<skill>/SKILL.md`) layouts.
func PluginSkills(pluginRoot string) []string {
	plugin := pluginNameOf(pluginRoot, "")
	skillsDir := filepath.Join(pluginRoot, "skills")
	seen := map[string]bool{}
	var out []string
	_ = filepath.WalkDir(skillsDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "SKILL.md" {
			return nil
		}
		b, readErr := os.ReadFile(p)
		if readErr != nil {
			return nil
		}
		name := frontmatterNameOf(string(b))
		if name == "" {
			name = filepath.Base(filepath.Dir(p))
		}
		if name == "" {
			return nil
		}
		full := name
		if plugin != "" {
			full = plugin + ":" + name
		}
		if !seen[full] {
			seen[full] = true
			out = append(out, full)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// ModelInvocableSkills returns sorted `<plugin>:<name>` skills under `<pluginRoot>/skills/<category>/<skill>/SKILL.md`
// whose frontmatter does not set `disable-model-invocation: true`.
func ModelInvocableSkills(pluginRoot string) []string {
	plugin := pluginNameOf(pluginRoot, "")
	skillsDir := filepath.Join(pluginRoot, "skills")
	cats, err := os.ReadDir(skillsDir)
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, cat := range cats {
		if !cat.IsDir() {
			continue
		}
		sks, err := os.ReadDir(filepath.Join(skillsDir, cat.Name()))
		if err != nil {
			continue
		}
		for _, sk := range sks {
			if !sk.IsDir() {
				continue
			}
			file := filepath.Join(skillsDir, cat.Name(), sk.Name(), "SKILL.md")
			b, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			text := string(b)
			front := ""
			if m := frontmatterRe.FindStringSubmatch(text); m != nil {
				front = m[1]
			}
			if disableModelInvRe.MatchString(front) {
				continue
			}
			name := frontmatterNameOf(text)
			if name == "" {
				name = sk.Name()
			}
			out = append(out, plugin+":"+name)
		}
	}
	sort.Strings(out)
	return out
}

// UncoveredSkills returns skills not expected by any non-nil case in cases.
func UncoveredSkills(skills []string, cases []*RouteCase) []string {
	covered := map[string]bool{}
	for _, c := range cases {
		if c == nil {
			continue
		}
		for _, s := range c.ExpectSkills {
			covered[s] = true
		}
	}
	out := []string{}
	for _, s := range skills {
		if !covered[s] {
			out = append(out, s)
		}
	}
	return out
}

// IsShallowRepo reports whether the git repository at dir is a shallow clone.
func IsShallowRepo(dir string) bool {
	b, err := gitCmd(dir, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(b)) == "true"
}

// MissingLocalCommits returns diagnostics for non-nil cases without an external repo whose commit is not a valid commit object in repo.
func MissingLocalCommits(repo string, cases []*RouteCase) []string {
	var missing []string
	for _, c := range cases {
		if c == nil || c.Repo != "" {
			continue
		}
		commit := strings.TrimSpace(c.Commit)
		if commit == "" {
			continue
		}
		cmd := exec.Command("git", "cat-file", "-e", commit+"^{commit}")
		cmd.Dir = repo
		if err := cmd.Run(); err != nil {
			missing = append(missing, fmt.Sprintf("%s: %s 里没有提交 %s", c.Name, repo, commit))
		}
	}
	return missing
}

// ---------- which cases a diff selects ----------

// DescriptionOf returns the frontmatter `description` text (single-line, folded, or literal) with whitespace squeezed.
func DescriptionOf(skillMd string) string {
	m := frontmatterRe.FindStringSubmatch(skillMd)
	if m == nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(m[1], "\r\n", "\n"), "\n")
	at := -1
	for i, l := range lines {
		if descLineRe.MatchString(l) {
			at = i
			break
		}
	}
	if at < 0 {
		return ""
	}
	body := []string{strings.TrimPrefix(lines[at], "description:")}
	for _, l := range lines[at+1:] {
		if nonSpaceStartRe.MatchString(l) {
			break
		}
		body = append(body, l)
	}
	return strings.TrimSpace(multiSpaceRe.ReplaceAllString(strings.Join(body, " "), " "))
}

// SkillFileChange is one changed file relative to the plugin root.
type SkillFileChange struct {
	Status string // A | M | D
	Path   string
}

// SkillChangeResult is the effect of a git diff under `skills/` on route selection.
type SkillChangeResult struct {
	All     bool
	Reason  string
	Touched []string // insertion-ordered unique `<plugin>:<name>`
}

// ChangeOfSkills analyzes file changes under `skills/` against base and work trees.
func ChangeOfSkills(changes []SkillFileChange, read func(relPath, side string) (string, bool), plugin string) SkillChangeResult {
	var out SkillChangeResult
	touchedSeen := map[string]bool{}

	skillDirOf := func(relPath string) string {
		parts := strings.Split(relPath, "/")
		for n := len(parts) - 1; n >= 2; n-- {
			dir := strings.Join(parts[:n], "/")
			_, okWork := read(dir+"/SKILL.md", "work")
			_, okBase := read(dir+"/SKILL.md", "base")
			if okWork || okBase {
				return dir
			}
		}
		return ""
	}

	for _, ch := range changes {
		if !strings.HasPrefix(ch.Path, "skills/") {
			continue
		}
		dir := skillDirOf(ch.Path)
		if dir == "" {
			continue
		}
		skillMd := dir + "/SKILL.md"
		work, hasWork := read(skillMd, "work")
		base, hasBase := read(skillMd, "base")
		src := base
		if hasWork {
			src = work
		}
		nm := frontmatterNameOf(src)
		if nm == "" {
			nm = path.Base(dir)
		}
		name := plugin + ":" + nm
		if ch.Path == skillMd {
			if !hasWork || !hasBase || ch.Status == "A" || ch.Status == "D" {
				out.All = true
				if out.Reason == "" {
					if !hasWork {
						out.Reason = name + " 被删了"
					} else {
						out.Reason = name + " 新加了"
					}
				}
				continue
			}
			if DescriptionOf(work) != DescriptionOf(base) {
				out.All = true
				if out.Reason == "" {
					out.Reason = name + " 的 description 变了"
				}
				continue
			}
		}
		if !touchedSeen[name] {
			touchedSeen[name] = true
			out.Touched = append(out.Touched, name)
		}
	}
	return out
}

// SelectedRouteCases is the result of SelectByChange.
type SelectedRouteCases struct {
	Cases []RouteCase
	Why   string
}

// SelectByChange picks which route cases to run for a skill change and changed case names.
func SelectByChange(cases []RouteCase, change SkillChangeResult, changedCases []string) SelectedRouteCases {
	if change.All {
		return SelectedRouteCases{Cases: append([]RouteCase{}, cases...), Why: "跑整套：" + change.Reason}
	}
	touchedSet := make(map[string]bool, len(change.Touched))
	for _, s := range change.Touched {
		touchedSet[s] = true
	}
	ownSet := make(map[string]bool, len(changedCases))
	for _, n := range changedCases {
		ownSet[n] = true
	}

	var bySkillCount int
	var byCaseNames []string
	picked := []RouteCase{}
	for _, c := range cases {
		inSkill := false
		for _, s := range c.ExpectSkills {
			if touchedSet[s] {
				inSkill = true
				break
			}
		}
		inCase := ownSet[c.Name]
		if inSkill {
			bySkillCount++
		}
		if inCase {
			byCaseNames = append(byCaseNames, c.Name)
		}
		if inSkill || inCase {
			picked = append(picked, c)
		}
	}
	var whyParts []string
	if bySkillCount > 0 {
		whyParts = append(whyParts, fmt.Sprintf("期望含 %s 的用例", strings.Join(change.Touched, "、")))
	}
	if len(byCaseNames) > 0 {
		whyParts = append(whyParts, fmt.Sprintf("新增或改动的用例 %s", strings.Join(byCaseNames, "、")))
	}
	why := ""
	if len(picked) > 0 {
		why = "只跑" + strings.Join(whyParts, "，加上")
	}
	return SelectedRouteCases{Cases: picked, Why: why}
}

func splitNulNonEmpty(b []byte) []string {
	var out []string
	for _, p := range strings.Split(string(b), "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ChangedCaseNames returns sorted directory names of cases added or changed under `<casesRel>/cases/` since `merge-base <base> HEAD`.
func ChangedCaseNames(repo, casesRel, base string) ([]string, error) {
	if casesRel == "" || strings.HasPrefix(casesRel, "..") {
		return []string{}, nil
	}
	dir := strings.TrimRight(casesRel, "/") + "/cases/"
	mbBytes, err := gitCmd(repo, "merge-base", base, "HEAD")
	if err != nil {
		return nil, err
	}
	mb := strings.TrimSpace(string(mbBytes))
	diffBytes, err := gitCmd(repo, "diff", "--name-status", "--no-renames", "-z", mb, "--", dir)
	if err != nil {
		return nil, err
	}
	untrackedBytes, err := gitCmd(repo, "ls-files", "--others", "--exclude-standard", "-z", "--", dir)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var paths []string
	tokens := splitNulNonEmpty(diffBytes)
	for i := 0; i+1 < len(tokens); i += 2 {
		paths = append(paths, tokens[i+1])
	}
	paths = append(paths, splitNulNonEmpty(untrackedBytes)...)
	out := []string{}
	for _, p := range paths {
		rest := strings.TrimPrefix(p, dir)
		if rest == p {
			continue
		}
		name := strings.SplitN(rest, "/", 2)[0]
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// DiffOfSkills returns changed files under `<pluginRel>/skills` since `merge-base <base> HEAD` and a reader for base/work sides.
func DiffOfSkills(repo, pluginRel, base string) ([]SkillFileChange, func(relPath, side string) (string, bool), error) {
	prefix := ""
	if pluginRel != "" {
		prefix = strings.TrimRight(pluginRel, "/") + "/"
	}
	mbBytes, err := gitCmd(repo, "merge-base", base, "HEAD")
	if err != nil {
		return nil, nil, err
	}
	mb := strings.TrimSpace(string(mbBytes))
	diffBytes, err := gitCmd(repo, "diff", "--name-status", "--no-renames", "-z", mb, "--", prefix+"skills")
	if err != nil {
		return nil, nil, err
	}
	untrackedBytes, err := gitCmd(repo, "ls-files", "--others", "--exclude-standard", "-z", "--", prefix+"skills")
	if err != nil {
		return nil, nil, err
	}
	var changes []SkillFileChange
	tokens := splitNulNonEmpty(diffBytes)
	for i := 0; i+1 < len(tokens); i += 2 {
		st := tokens[i]
		if st == "T" || st == "U" {
			st = "M"
		}
		changes = append(changes, SkillFileChange{
			Status: st,
			Path:   strings.TrimPrefix(tokens[i+1], prefix),
		})
	}
	for _, p := range splitNulNonEmpty(untrackedBytes) {
		changes = append(changes, SkillFileChange{
			Status: "A",
			Path:   strings.TrimPrefix(p, prefix),
		})
	}
	read := func(relPath, side string) (string, bool) {
		if side == "work" {
			f := filepath.Join(repo, filepath.FromSlash(prefix+relPath))
			b, err := os.ReadFile(f)
			if err != nil {
				return "", false
			}
			return string(b), true
		}
		cmd := exec.Command("git", "show", mb+":"+prefix+relPath)
		cmd.Dir = repo
		b, err := cmd.Output()
		if err != nil {
			return "", false
		}
		return string(b), true
	}
	return changes, read, nil
}

// ---------- environment & init event ----------

// CloneFor finds the local git clone for a route case and verifies `c.Commit` exists in it.
func CloneFor(c RouteCase, repo, homeDir string, env []string) (dir string, problem string) {
	dir = repo
	if c.Repo != "" {
		list := filepath.Join(homeDir, "AGENTS.md")
		b, err := os.ReadFile(list)
		if err != nil {
			return "", fmt.Sprintf("%s: 找不到 home 的项目清单（%s），没法知道项目 %s 的 clone 在哪", c.Name, list, c.Repo)
		}
		var found *home.Entry
		for _, e := range home.ParseProjects(string(b)) {
			if e.Name == c.Repo {
				ec := e
				found = &ec
				break
			}
		}
		if found == nil {
			return "", fmt.Sprintf("%s: home 的项目清单里没有项目 %s（%s）", c.Name, c.Repo, list)
		}
		dir = expandTilde(found.Path, env)
		if !fileExists(dir) {
			return "", fmt.Sprintf("%s: 项目 %s 的本机 clone %s 不存在", c.Name, c.Repo, dir)
		}
	}
	cmd := exec.Command("git", "cat-file", "-e", c.Commit+"^{commit}")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		return "", fmt.Sprintf("%s: %s 里没有提交 %s（本机 clone 没拉到这个提交）", c.Name, dir, c.Commit)
	}
	return dir, ""
}

func expandTilde(p string, env []string) string {
	if p == "~" {
		return home.UserHome(envFuncOf(env))
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home.UserHome(envFuncOf(env)), p[2:])
	}
	return p
}

// RoutePlugin records one plugin from the session init event.
type RoutePlugin struct {
	Name    string `json:"name"`
	Source  string `json:"source,omitempty"`
	Version string `json:"version,omitempty"`
}

// StreamInit holds the skill and plugin lists from a stream-json `init` event.
type StreamInit struct {
	Skills  []string
	Plugins []RoutePlugin
}

// InitOf reads the first 4 MB of streamPath and extracts the `system`/`init` event's skills and plugins.
// Returns nil when no init event is present.
func InitOf(streamPath string) *StreamInit {
	f, err := os.Open(streamPath)
	if err != nil {
		return nil
	}
	defer f.Close()
	buf := make([]byte, 4<<20)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil
	}
	for _, line := range strings.Split(string(buf[:n]), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var ev struct {
			Type    string   `json:"type"`
			Subtype string   `json:"subtype"`
			Skills  []string `json:"skills"`
			Plugins []struct {
				Name    string `json:"name"`
				Source  string `json:"source"`
				Version string `json:"version"`
			} `json:"plugins"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		if ev.Type == "system" && ev.Subtype == "init" {
			skills := ev.Skills
			if skills == nil {
				skills = []string{}
			}
			plugins := make([]RoutePlugin, len(ev.Plugins))
			for i, p := range ev.Plugins {
				plugins[i] = RoutePlugin{Name: p.Name, Source: p.Source, Version: p.Version}
			}
			return &StreamInit{Skills: skills, Plugins: plugins}
		}
		if agyEv := claudestream.ParseAgyEvent(line); agyEv != nil && agyEv.Event == "init" {
			return &StreamInit{Skills: []string{}, Plugins: []RoutePlugin{}}
		}
		if codexEv := claudestream.ParseCodexEvent(line); codexEv != nil && codexEv.Type == "thread.started" {
			return &StreamInit{Skills: []string{}, Plugins: []RoutePlugin{}}
		}
	}
	return nil
}

// ---------- result description ----------

// RouteAttemptRecord is one session attempt stored in the route cache JSON.
type RouteAttemptRecord struct {
	Status            string         `json:"status"`
	Reason            string         `json:"reason,omitempty"`
	Stopped           *string        `json:"stopped"`
	Cost              float64        `json:"cost"`
	WallS             float64        `json:"wall_s"`
	Plugins           *[]RoutePlugin `json:"plugins,omitempty"`
	UnknownNames      *[]string      `json:"unknown_names,omitempty"`
	Loaded            *[]string      `json:"loaded,omitempty"`
	LoadOrder         *[]string      `json:"load_order,omitempty"`
	MissingSkills     *[]string      `json:"missing_skills,omitempty"`
	ExtraSkills       *[]string      `json:"extra_skills,omitempty"`
	MissingReferences *[]string      `json:"missing_references,omitempty"`
	Trace             *trace.Session `json:"trace,omitempty"`
	RunDir            string         `json:"run_dir"`
}

// RouteCaseResult is the stored outcome of one route case.
type RouteCaseResult struct {
	Case      string               `json:"case"`
	Outcome   string               `json:"outcome"`
	OK        bool                 `json:"ok"`
	KnownFail *int                 `json:"known_fail"`
	Rerun     bool                 `json:"rerun"`
	Cost      float64              `json:"cost"`
	Plugins   []RoutePlugin        `json:"plugins"`
	Attempts  []RouteAttemptRecord `json:"attempts"`
	Lines     []string             `json:"lines"`
}

// RouteCacheFile is the JSON file written to `<repo>/.tmp/route/<fingerprint>.json`.
type RouteCacheFile struct {
	Fingerprint string                     `json:"fingerprint"`
	Harness     string                     `json:"harness,omitempty"`
	Head        *string                    `json:"head"`
	Model       *string                    `json:"model"`
	RanAt       string                     `json:"ranAt"`
	Spent       float64                    `json:"spent"`
	Budget      float64                    `json:"budget"`
	Plugins     []RoutePlugin              `json:"plugins"`
	Results     map[string]RouteCaseResult `json:"results"`
}

type routeAttemptInternal struct {
	Status  string
	Reason  string
	Stopped *string
	Cost    float64
	WallS   float64
	Init    *StreamInit
	Unknown []string
	Trace   *trace.Session
	Judged  *RouteVerdict
	RunDir  string
}

func (a routeAttemptInternal) toRecord() RouteAttemptRecord {
	rec := RouteAttemptRecord{
		Status:  a.Status,
		Reason:  a.Reason,
		Stopped: a.Stopped,
		Cost:    a.Cost,
		WallS:   a.WallS,
		Trace:   a.Trace,
		RunDir:  a.RunDir,
	}
	if a.Init != nil {
		p := append([]RoutePlugin{}, a.Init.Plugins...)
		rec.Plugins = &p
	}
	if a.Status == "ok" {
		u := append([]string{}, a.Unknown...)
		rec.UnknownNames = &u
	}
	if a.Judged != nil {
		l := append([]string{}, a.Judged.Loaded...)
		rec.Loaded = &l
		if a.Judged.Order != nil {
			o := append([]string{}, a.Judged.Order...)
			rec.LoadOrder = &o
		}
		ms := append([]string{}, a.Judged.MissingSkills...)
		rec.MissingSkills = &ms
		es := append([]string{}, a.Judged.ExtraSkills...)
		rec.ExtraSkills = &es
		mr := append([]string{}, a.Judged.MissingReferences...)
		rec.MissingReferences = &mr
	}
	return rec
}

// DescribeRouteResult formats the human-readable terminal lines for one route case result.
func DescribeRouteResult(c RouteCase, record RouteCaseResult, attempts []routeAttemptInternal) []string {
	last := attempts[len(attempts)-1]
	switch record.Outcome {
	case "pass":
		if !record.Rerun {
			return []string{fmt.Sprintf("✓ %s：过", c.Name)}
		}
		firstFail := FailureLines(c, *attempts[0].Judged)
		detail := ""
		if len(firstFail) > 1 {
			detail = strings.Join(firstFail[1:], "；")
		}
		return []string{fmt.Sprintf("✓ %s：过（重跑过一次：第一次没对上——%s；第二次对了）", c.Name, detail)}
	case "no-result":
		return []string{fmt.Sprintf("✗ %s：没有产出：%s", c.Name, last.Reason)}
	case "format-error":
		return []string{fmt.Sprintf("✗ %s：用例格式错：%s 不在会话的 skill 列表里（init 事件里没有这个名字）；改成列表里有的名字，或者这个 skill 已经改名、删掉了", c.Name, strings.Join(last.Unknown, "、"))}
	default:
		head := fmt.Sprintf("✗ %s：不过", c.Name)
		if record.Rerun {
			head += "（重跑过一次）"
		}
		if record.KnownFail != nil {
			head += fmt.Sprintf("（已知不过 #%d，不挡）", *record.KnownFail)
		}
		lines := []string{head}
		for _, l := range FailureLines(c, *last.Judged) {
			lines = append(lines, "    "+l)
		}
		if record.Rerun {
			lines = append(lines, "    两次都不过")
		}
		return lines
	}
}

// ---------- caching & content fingerprint ----------

// RouteCachePath returns `<repo>/.tmp/route/<fingerprint>.json`.
func RouteCachePath(repo, fingerprint string) string {
	return filepath.Join(repo, ".tmp", "route", fingerprint+".json")
}

// IsRouteTestFile reports whether rel is a plugin test file (`*.test.mjs`) excluded from the content fingerprint.
func IsRouteTestFile(rel string) bool {
	return strings.HasSuffix(rel, ".test.mjs")
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func canonicalJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}

func routeCaseForHash(c RouteCase) map[string]any {
	if c.Raw != nil {
		return c.Raw
	}
	b, _ := json.Marshal(c)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// ContentFingerprint computes the 64-hex SHA-256 fingerprint of pluginDir files (working tree, excluding gitignored and
// `*.test.mjs`), selected cases, and model key. Returns error when pluginDir is not inside a git repository.
func ContentFingerprint(pluginDir string, cases []RouteCase, model string) (string, error) {
	return ContentFingerprintForHarness(pluginDir, cases, model, HarnessClaude)
}

// ContentFingerprintForHarness computes the 64-hex SHA-256 fingerprint including harness isolation when harness is non-default.
func ContentFingerprintForHarness(pluginDir string, cases []RouteCase, model, harness string) (string, error) {
	listedBytes, err := gitCmd(pluginDir, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return "", err
	}
	seen := map[string]bool{}
	var rels []string
	for _, rel := range splitNulNonEmpty(listedBytes) {
		if !seen[rel] && !IsRouteTestFile(rel) {
			seen[rel] = true
			rels = append(rels, rel)
		}
	}
	sort.Strings(rels)

	h := sha256.New()
	for _, rel := range rels {
		file := filepath.Join(pluginDir, filepath.FromSlash(rel))
		st, err := os.Lstat(file)
		if err != nil {
			continue // tracked, deleted in working tree
		}
		if st.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(file)
			if err != nil {
				continue
			}
			fmt.Fprintf(h, "L %s\x00%s\n", rel, link)
		} else if st.Mode().IsRegular() {
			b, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			fmt.Fprintf(h, "F %s\x00%s\n", rel, sha256Hex(b))
		}
	}
	h.Write([]byte("cases\n"))
	sortedCases := append([]RouteCase{}, cases...)
	sort.Slice(sortedCases, func(i, j int) bool { return sortedCases[i].Name < sortedCases[j].Name })
	for _, c := range sortedCases {
		fmt.Fprintf(h, "%s\x00%s\n", c.Name, canonicalJSON(routeCaseForHash(c)))
	}
	fmt.Fprintf(h, "model\x00%s\n", model)
	if harness != "" && harness != HarnessClaude {
		fmt.Fprintf(h, "harness\x00%s\n", harness)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ---------- model key ----------

// ManagedSettingsFile returns Claude Code's organisation settings path for the given platform ("darwin", "windows", else linux).
func ManagedSettingsFile(goos string) string {
	if goos == "" {
		goos = runtime.GOOS
	}
	switch goos {
	case "darwin":
		return "/Library/Application Support/ClaudeCode/managed-settings.json"
	case "windows", "win32":
		return `C:\Program Files\ClaudeCode\managed-settings.json`
	default:
		return "/etc/claude-code/managed-settings.json"
	}
}

func parseSettingsObject(b []byte) map[string]any {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return m
}

func readSettingsFile(file string) map[string]any {
	if file == "" {
		return nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return parseSettingsObject(b)
}

func projectSettingsAt(dir, commit string) map[string]any {
	if dir == "" || commit == "" {
		return nil
	}
	cmd := exec.Command("git", "show", commit+":.claude/settings.json")
	cmd.Dir = dir
	b, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseSettingsObject(b)
}

func modelEnvFromMap(m map[string]any) map[string]string {
	out := map[string]string{}
	if m == nil {
		return out
	}
	for _, k := range ModelEnvVars {
		if s, ok := m[k].(string); ok && s != "" {
			out[k] = s
		}
	}
	return out
}

func modelEnvFromSlice(env []string) map[string]string {
	out := map[string]string{}
	for _, k := range ModelEnvVars {
		if v, ok := envLookup(env, k); ok && v != "" {
			out[k] = v
		}
	}
	return out
}

// ModelKeyOptions configures ModelKey.
type ModelKeyOptions struct {
	Flag        string
	Env         []string
	Cases       []RouteCase
	CloneOf     func(name string) string
	ManagedFile string // empty uses ManagedSettingsFile("")
}

// ModelKey computes the canonical model fingerprint string, or "" when no model setting/flag/env is present anywhere.
func ModelKey(opts ModelKeyOptions) string {
	ef := envFuncOf(opts.Env)
	configDir := ef("CLAUDE_CONFIG_DIR")
	if configDir == "" {
		configDir = filepath.Join(home.UserHome(ef), ".claude")
	}
	user := readSettingsFile(filepath.Join(configDir, "settings.json"))
	managedFile := opts.ManagedFile
	if managedFile == "" {
		managedFile = ManagedSettingsFile("")
	}
	managed := readSettingsFile(managedFile)

	decided := opts.Flag != "" || ef("ANTHROPIC_MODEL") != ""
	perCase := map[string]any{}
	for _, c := range opts.Cases {
		cloneDir := ""
		if opts.CloneOf != nil {
			cloneDir = opts.CloneOf(c.Name)
		}
		project := projectSettingsAt(cloneDir, c.Commit)
		model := ""
		for _, layer := range []map[string]any{managed, project, user} {
			if layer == nil {
				continue
			}
			if s, ok := layer["model"].(string); ok && s != "" {
				model = s
				break
			}
		}
		settingsEnv := map[string]string{}
		for _, layer := range []map[string]any{user, project, managed} {
			if layer == nil {
				continue
			}
			if em, ok := layer["env"].(map[string]any); ok {
				for k, v := range modelEnvFromMap(em) {
					settingsEnv[k] = v
				}
			}
		}
		entry := map[string]any{}
		if !decided && model != "" {
			entry["model"] = model
		}
		if len(settingsEnv) > 0 {
			entry["env"] = settingsEnv
		}
		if len(entry) > 0 {
			perCase[c.Name] = entry
		}
	}

	processEnv := modelEnvFromSlice(opts.Env)
	if opts.Flag == "" && len(processEnv) == 0 && len(perCase) == 0 {
		return ""
	}
	var flagVal any
	if opts.Flag != "" {
		flagVal = opts.Flag
	}
	return canonicalJSON(map[string]any{
		"flag":  flagVal,
		"env":   processEnv,
		"cases": perCase,
	})
}

// ModelsRan collects the sorted unique non-empty models from cached attempts of the selected cases.
func ModelsRan(results map[string]RouteCaseResult, cases []RouteCase) []string {
	found := map[string]bool{}
	for _, c := range cases {
		res, ok := results[c.Name]
		if !ok {
			continue
		}
		for _, a := range res.Attempts {
			if a.Trace != nil && a.Trace.Model != "" {
				found[a.Trace.Model] = true
			}
		}
	}
	out := make([]string, 0, len(found))
	for m := range found {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

func headOf(repo string) *string {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = repo
	b, err := cmd.Output()
	if err != nil {
		return nil
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return nil
	}
	return &s
}

func readRouteCache(file, fingerprint string) *RouteCacheFile {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var stored RouteCacheFile
	if json.Unmarshal(b, &stored) != nil {
		return nil
	}
	if stored.Fingerprint != fingerprint {
		return nil
	}
	return &stored
}
