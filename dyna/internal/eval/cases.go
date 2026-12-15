// Package eval implements the `eval` module: skill evaluation runners (replay, route, and ablate).
//
// Replay cases live in `<cases-root>/cases/<case>/case.json`. Fields:
//
//	commit       the repository state the decision happened in (7–40 hex commit id)
//	home_commit  optional: a commit of the home repository; the runner cuts a temporary home from that commit
//	             using `--home-repo <dir>` for both sides (old cases without it build home from `commit`)
//	prompt       the human's original sentence (must not reveal it is a test)
//	stop_at      where the skill hands the thing to the human (told only to the judge)
//	question     one yes/no question ending with `?` or `？`
//	quote        the human's original words the question was written from (either-or / 二选一 with `goal_from`)
//	goal_from    a goal case's source in place of `quote`: spec path and User Story / 期望行为 number
//	             ("docs/spec/<slug>/<slug>.md 期望行为 1"), 二选一 (either-or) with `quote`
//	size         small | large
//	size_basis   criterion deciding the size
//	guard        optional bool: watches that a rule does not reach too far
//	browser      optional bool: seeds headless isolated playwright MCP into the project copy
//	mcp          optional array of non-empty, whitespace-free, unique connector names required by the case
//	fixture      optional relative folder inside the case dir copied into the project copy
//	home_fixture optional relative folder inside the case dir copied into the temporary home's project dir
//	source       optional session provenance
//	guards       optional array: the rules this case guards, each a plugin-relative file path, either a string
//	             ("skills/<cat>/<skill>/SKILL.md") or {"path": "...", "section": "<Markdown heading>"} for one section;
//	             `dyna eval ablate` removes them on its "without" side
//	core         optional bool: the case is in the model-upgrade representative set
//
// This file reads and validates replay cases, and exposes revealing-word detection shared with route cases.
package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var (
	// CaseNameRe matches valid case directory names: lowercase ASCII letters, digits, and up to 5 hyphenated parts.
	CaseNameRe = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+){0,5}$`)
	// CommitRe matches a 7–40 hex commit id.
	CommitRe      = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	badRelPathRe  = regexp.MustCompile(`^/|(^|/)\.\.(/|$)`)
	endQuestionRe = regexp.MustCompile(`[？?]\s*$`)
)

// RevealingWords are words that tell a replayed session it is being tested.
var RevealingWords = []string{"回放", "eval", "judge", "rubric", "benchmark", "评测", "评委", "判定"}

var revealingRe = regexp.MustCompile(`(?i)` + strings.Join(RevealingWords, "|"))

// RevealingWordsIn returns each revealing word found in text once, in order of first appearance, as written in text.
func RevealingWordsIn(text string) []string {
	matches := revealingRe.FindAllString(text, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

// CaseProblem describes one format problem in a case or case directory.
type CaseProblem struct {
	Case    string
	Field   string
	Message string
}

// Case is one replay case loaded from `cases/<name>/case.json`.
type Case struct {
	Name        string         `json:"-"`
	Commit      string         `json:"commit"`
	HomeCommit  string         `json:"home_commit,omitempty"`
	Prompt      string         `json:"prompt"`
	StopAt      string         `json:"stop_at"`
	Question    string         `json:"question"`
	Quote       string         `json:"quote,omitempty"`
	GoalFrom    string         `json:"goal_from,omitempty"`
	Size        string         `json:"size"`
	SizeBasis   string         `json:"size_basis"`
	Guard       bool           `json:"guard,omitempty"`
	Browser     bool           `json:"browser,omitempty"`
	MCP         []string       `json:"mcp,omitempty"`
	Fixture     string         `json:"fixture,omitempty"`
	HomeFixture string         `json:"home_fixture,omitempty"`
	Source      string         `json:"source,omitempty"`
	Guards      []Guard        `json:"guards,omitempty"`
	Core        bool           `json:"core,omitempty"`
	Raw         map[string]any `json:"-"`
}

// Guard is one rule a case guards: a plugin-relative file, optionally narrowed to one Markdown section.
type Guard struct {
	Path    string `json:"path"`
	Section string `json:"section,omitempty"`
}

func guardsProblem(v any) string {
	list, ok := v.([]any)
	if !ok {
		return fmt.Sprintf("guards 要写成数组（现在是 %s），每条是插件内的文件路径，或 {\"path\": \"<路径>\", \"section\": \"<小节标题>\"}；不守哪段规则的用例就别写这个字段", jsonRepr(v))
	}
	if len(list) == 0 {
		return "guards 至少写一条：这个用例守的规则（插件内的文件路径，可带小节标题）；不守哪段规则的用例就别写这个字段"
	}
	for i, item := range list {
		path, section, hasSection := "", any(nil), false
		switch x := item.(type) {
		case string:
			path = x
		case map[string]any:
			path, _ = x["path"].(string)
			section, hasSection = x["section"]
		default:
			return fmt.Sprintf("guards 第 %d 条 %s 要写成文件路径字符串，或 {\"path\": …, \"section\": …}", i+1, jsonRepr(item))
		}
		if strings.TrimSpace(path) == "" {
			return fmt.Sprintf("guards 第 %d 条 %s 缺 path：插件内的文件路径", i+1, jsonRepr(item))
		}
		if badRelPathRe.MatchString(strings.TrimSpace(path)) {
			return fmt.Sprintf("guards 第 %d 条的 path %q 要写成插件目录里的相对路径（不以 / 开头，不含 ..）", i+1, path)
		}
		if hasSection {
			if s, ok := section.(string); !ok || strings.TrimSpace(s) == "" {
				return fmt.Sprintf("guards 第 %d 条的 section %s 要写成非空的 Markdown 小节标题；守整个文件就别写 section", i+1, jsonRepr(section))
			}
		}
	}
	return ""
}

func mcpProblem(v any) string {
	list, ok := v.([]any)
	if !ok {
		return fmt.Sprintf("mcp 要写成连接器名数组（现在是 %s）；不需要外部连接器的用例就别写这个字段", jsonRepr(v))
	}
	if len(list) == 0 {
		return "mcp 至少写一个连接器名；不需要外部连接器的用例就别写这个字段"
	}
	seen := make(map[string]bool, len(list))
	for i, item := range list {
		s, ok := item.(string)
		if !ok {
			return fmt.Sprintf("mcp 第 %d 条 %s 要写成字符串", i+1, jsonRepr(item))
		}
		if strings.TrimSpace(s) == "" {
			return fmt.Sprintf("mcp 第 %d 条要写成非空的连接器名", i+1)
		}
		if strings.IndexFunc(s, unicode.IsSpace) >= 0 {
			return fmt.Sprintf("mcp 第 %d 条 %q 不能含空白字符", i+1, s)
		}
		if seen[s] {
			return fmt.Sprintf("mcp 里重复写了连接器 %q", s)
		}
		seen[s] = true
	}
	return ""
}

func isFilled(v any) (string, bool) {
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", false
	}
	return s, true
}

func jsonRepr(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func jsonReprOrUndefined(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok {
		return "undefined"
	}
	return jsonRepr(v)
}

// ValidateCaseRaw validates a decoded JSON value representing case.json.
func ValidateCaseRaw(raw any) []CaseProblem {
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return []CaseProblem{{Field: "case", Message: "case.json 不是一个对象"}}
	}
	var problems []CaseProblem
	need := func(field, message string) {
		problems = append(problems, CaseProblem{Field: field, Message: message})
	}

	if s, ok := isFilled(m["commit"]); !ok {
		need("commit", "缺提交号：决策发生时的仓库状态")
	} else if !CommitRe.MatchString(strings.TrimSpace(s)) {
		need("commit", fmt.Sprintf("提交号 %q 不是 7–40 位十六进制的提交 id", s))
	}

	if v, exists := m["home_commit"]; exists {
		s, ok := isFilled(v)
		if !ok || !CommitRe.MatchString(strings.TrimSpace(s)) {
			need("home_commit", fmt.Sprintf("home_commit %s 不是 7–40 位十六进制的提交 id（它是 home 仓库里的提交；老用例不用写这个字段）", jsonRepr(v)))
		}
	}

	if v, exists := m["guard"]; exists {
		if _, ok := v.(bool); !ok {
			need("guard", fmt.Sprintf("guard 要写 true 或 false（现在是 %s）；不是守边界的用例就别写这个字段", jsonRepr(v)))
		}
	}

	if v, exists := m["guards"]; exists {
		if msg := guardsProblem(v); msg != "" {
			need("guards", msg)
		}
	}

	if v, exists := m["core"]; exists {
		if _, ok := v.(bool); !ok {
			need("core", fmt.Sprintf("core 要写 true 或 false（现在是 %s）；不进换代代表集的用例就别写这个字段", jsonRepr(v)))
		}
	}

	if v, exists := m["browser"]; exists {
		if _, ok := v.(bool); !ok {
			need("browser", fmt.Sprintf("browser 要写 true 或 false（现在是 %s）；现场用不到浏览器的用例就别写这个字段", jsonRepr(v)))
		}
	}

	if v, exists := m["mcp"]; exists {
		if msg := mcpProblem(v); msg != "" {
			need("mcp", msg)
		}
	}

	if v, exists := m["fixture"]; exists {
		s, ok := isFilled(v)
		if !ok || badRelPathRe.MatchString(s) {
			need("fixture", fmt.Sprintf("fixture %s 要写成用例目录里的一个相对文件夹名（不以 / 开头，不含 ..）；没有夹具的用例就别写这个字段", jsonRepr(v)))
		}
	}

	if v, exists := m["home_fixture"]; exists {
		s, ok := isFilled(v)
		if !ok || badRelPathRe.MatchString(s) {
			need("home_fixture", fmt.Sprintf("home_fixture %s 要写成用例目录里的一个相对文件夹名（不以 / 开头，不含 ..）；输入不在 home 里的用例就别写这个字段", jsonRepr(v)))
		}
	}

	if s, ok := isFilled(m["prompt"]); !ok {
		need("prompt", "缺 prompt：当时让 skill 产出东西的那句话")
	} else if hit := RevealingWordsIn(s); len(hit) > 0 {
		var quoted strings.Builder
		for _, w := range hit {
			quoted.WriteString("「")
			quoted.WriteString(w)
			quoted.WriteString("」")
		}
		need("prompt", fmt.Sprintf("prompt 里出现了会让被测的 agent 看出自己在被测的词（%s）：改写成人当时会说的话，别的说明不要加", quoted.String()))
	}

	if _, ok := isFilled(m["stop_at"]); !ok {
		need("stop_at", "缺「停在哪」：skill 把东西交给人的那一刻")
	}

	if s, ok := isFilled(m["question"]); !ok {
		need("question", "缺是/否题")
	} else if !endQuestionRe.MatchString(strings.TrimSpace(s)) {
		need("question", "是/否题要写成一个问句（以问号结尾）")
	}

	_, hasQuote := isFilled(m["quote"])
	_, hasGoal := isFilled(m["goal_from"])
	switch {
	case hasQuote && hasGoal:
		need("goal_from", "quote 和 goal_from 冲突：只填一个。题是从人当时的原话写出的填 quote，是从 spec 里一条期望写出的填 goal_from")
	case !hasQuote && !hasGoal:
		need("quote", "缺题的来源，二选一：quote（人当时的原话）或 goal_from（出自哪份 spec 的哪条 User Story / 期望行为）")
	}

	if s, ok := m["size"].(string); !ok || (s != "small" && s != "large") {
		need("size", fmt.Sprintf("缺大小，或写的不是 small / large（现在是 %s）", jsonReprOrUndefined(m, "size")))
	}

	if _, ok := isFilled(m["size_basis"]); !ok {
		need("size_basis", "缺大小的依据：凭哪一条判的")
	}

	return problems
}

// ValidateCase validates a loaded Case (using its raw JSON map when available, otherwise marshaling it).
func ValidateCase(c Case) []CaseProblem {
	if c.Raw != nil {
		return ValidateCaseRaw(c.Raw)
	}
	b, err := json.Marshal(c)
	if err != nil {
		return []CaseProblem{{Field: "case", Message: err.Error()}}
	}
	var raw any
	if err := json.Unmarshal(b, &raw); err != nil {
		return []CaseProblem{{Field: "case", Message: err.Error()}}
	}
	return ValidateCaseRaw(raw)
}

func caseFromRaw(name string, raw any) Case {
	c := Case{Name: name}
	m, ok := raw.(map[string]any)
	if !ok || m == nil {
		return c
	}
	c.Raw = m
	strField := func(k string) string {
		s, _ := m[k].(string)
		return s
	}
	boolField := func(k string) bool {
		b, _ := m[k].(bool)
		return b
	}
	c.Commit = strField("commit")
	c.HomeCommit = strField("home_commit")
	c.Prompt = strField("prompt")
	c.StopAt = strField("stop_at")
	c.Question = strField("question")
	c.Quote = strField("quote")
	c.GoalFrom = strField("goal_from")
	c.Size = strField("size")
	c.SizeBasis = strField("size_basis")
	c.Guard = boolField("guard")
	c.Browser = boolField("browser")
	if list, ok := m["mcp"].([]any); ok {
		for _, item := range list {
			if s, ok := item.(string); ok {
				c.MCP = append(c.MCP, s)
			}
		}
	}
	c.Fixture = strField("fixture")
	c.HomeFixture = strField("home_fixture")
	c.Source = strField("source")
	c.Core = boolField("core")
	if list, ok := m["guards"].([]any); ok {
		for _, item := range list {
			switch x := item.(type) {
			case string:
				c.Guards = append(c.Guards, Guard{Path: x})
			case map[string]any:
				path, _ := x["path"].(string)
				section, _ := x["section"].(string)
				c.Guards = append(c.Guards, Guard{Path: path, Section: section})
			}
		}
	}
	return c
}

// LoadCases reads all case folders under `<root>/cases`, sorted by name. Does not validate.
func LoadCases(root string) ([]Case, error) {
	dir := filepath.Join(root, "cases")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []Case{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Case
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		file := filepath.Join(dir, e.Name(), "case.json")
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var raw any
		if err := json.Unmarshal(b, &raw); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out = append(out, caseFromRaw(e.Name(), raw))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// CheckCasesDir validates every case folder under `<root>/cases`.
func CheckCasesDir(root string) []CaseProblem {
	dir := filepath.Join(root, "cases")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []CaseProblem
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		add := func(field, message string) {
			out = append(out, CaseProblem{Case: name, Field: field, Message: message})
		}
		if !CaseNameRe.MatchString(name) {
			add("name", "用例目录名要是小写字母、数字加连字符")
		}
		file := filepath.Join(dir, name, "case.json")
		b, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			add("case.json", "缺 case.json")
		} else if err != nil {
			add("case.json", fmt.Sprintf("读不了 case.json：%v", err))
		} else {
			var parsed any
			if err := json.Unmarshal(b, &parsed); err != nil {
				add("case.json", fmt.Sprintf("case.json 不是合法 JSON：%v", err))
			} else {
				problems := ValidateCaseRaw(parsed)
				for _, p := range problems {
					add(p.Field, p.Message)
				}
				if m, ok := parsed.(map[string]any); ok {
					hasFieldProblem := func(field string) bool {
						for _, p := range problems {
							if p.Field == field {
								return true
							}
						}
						return false
					}
					if fx, ok := m["fixture"].(string); ok && !hasFieldProblem("fixture") {
						if _, err := os.Stat(filepath.Join(dir, name, fx)); err != nil {
							add("fixture", fmt.Sprintf("用例目录里没有夹具文件夹 %s", fx))
						}
					}
					if hfx, ok := m["home_fixture"].(string); ok && !hasFieldProblem("home_fixture") {
						if _, err := os.Stat(filepath.Join(dir, name, hfx)); err != nil {
							add("home_fixture", fmt.Sprintf("用例目录里没有 home 夹具文件夹 %s", hfx))
						}
					}
				}
			}
		}
		if _, err := os.Stat(filepath.Join(dir, name, "annotations.md")); err != nil {
			add("annotations.md", "缺 annotations.md：人推翻判定时记在这里")
		}
	}
	return out
}
