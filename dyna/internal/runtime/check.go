package runtime

// The capability template (the 「能力模板」 section of capabilities.md) and `runtime check`: a runtime description is
// checked against it. The template is the plugin's data, like the capability list; nothing about it is written in
// code except how it is read.
//
// Template: under `## 能力模板`, one `### <capability>` per capability; under it one list line per item, starting
// with the item's name in bold (`- **开一个 issue 会话**：传入：…；拿回：…；做不到时：…`).
// Description: under each capability's `## <capability>` section, every template item has a bold name of the same
// text, and after it (on its line, or the lines under it) either how it is done here or 「没有」.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/console"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

// TemplateTitle is the section of capabilities.md that holds the template.
const TemplateTitle = "能力模板"

// TemplateItem is one thing a workflow asks of a capability.
type TemplateItem struct {
	Name string
	// Line is the template's whole line for the item: what goes in, what comes back, what to do when it cannot be done.
	Line string
}

var (
	boldSpan     = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	templateItem = regexp.MustCompile(`^\s*[-*]\s+\*\*([^*\n]+)\*\*`)
	itemStart    = regexp.MustCompile(`^\s*(?:[-*]\s+|\d+\.\s+)?\*\*`)
	headingStart = regexp.MustCompile(`^#{1,6}\s`)
)

var headingLine = regexp.MustCompile(`^(#{1,6})[ \t]+(.*?)[ \t]*$`)

type heading struct {
	line, level int
	title       string
}

// headingsOf are the headings of a text, a line in a code fence never one.
func headingsOf(lines []string) []heading {
	var out []heading
	fenced := false
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if m := headingLine.FindStringSubmatch(line); m != nil {
			out = append(out, heading{line: i, level: len(m[1]), title: m[2]})
		}
	}
	return out
}

// nameOf is the item name a bold text gives: the text before a colon (「分组：没有」 is the item 分组, answered no).
func nameOf(bold string) (name, tail string) {
	name = strings.TrimSpace(bold)
	for _, colon := range []string{"：", ":"} {
		if i := strings.Index(name, colon); i >= 0 {
			return strings.TrimSpace(name[:i]), strings.TrimSpace(name[i+len(colon):])
		}
	}
	return name, ""
}

// isColon is whether s is nothing but one colon (and spaces).
func isColon(s string) bool {
	s = strings.TrimSpace(s)
	return s == "：" || s == ":"
}

// hasText is whether there is anything but punctuation and whitespace.
func hasText(s string) bool {
	return strings.Trim(s, " \t\r\n：:，,。.、；;（）()*·-—") != ""
}

// withoutSection is text without the `## <title>` section (its subsections included), the blank lines that
// followed it, and nothing else changed; text without that section comes back as it was.
func withoutSection(text, title string) string {
	lines := strings.Split(text, "\n")
	var out []string
	skip, fenced := false, false
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(line, "## ") {
			skip = strings.TrimSpace(line[3:]) == title
		}
		if !skip {
			out = append(out, line)
		}
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
}

// Template is the items of each capability, in the order the template lists them.
func (p Plugin) Template() (map[string][]TemplateItem, error) {
	text, err := p.read(DataDir, CapabilitiesFile)
	if err != nil {
		return nil, err
	}
	caps, err := p.Capabilities()
	if err != nil {
		return nil, err
	}
	section, ok := sectionOf(text, TemplateTitle)
	if !ok {
		return nil, nexterr.Plain("%s/%s 里没有「%s」一节", DataDir, CapabilitiesFile, TemplateTitle)
	}
	out := map[string][]TemplateItem{}
	cur, fenced := "", false
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		}
		if fenced {
			continue
		}
		if strings.HasPrefix(line, "### ") {
			cur = strings.TrimSpace(line[4:])
			if _, dup := out[cur]; !dup {
				out[cur] = nil
			}
			continue
		}
		if m := templateItem.FindStringSubmatch(line); m != nil && cur != "" {
			name, _ := nameOf(m[1])
			out[cur] = append(out[cur], TemplateItem{Name: name, Line: strings.TrimSpace(line)})
		}
	}
	for _, c := range caps {
		if _, ok := out[c]; !ok {
			return nil, nexterr.Plain("%s/%s 的「%s」里没有「%s」这个能力的 ### 小节", DataDir, CapabilitiesFile, TemplateTitle, c)
		}
	}
	return out, nil
}

// itemAnswer is what a description says about one item: Found when its bold name is there, Written when something
// follows it (how it is done, or 「没有」).
type itemAnswer struct{ Found, Written bool }

// itemsOf is every bold name in a section, wherever on a line it stands: a name that stands again keeps the
// better answer. A name written with a colon inside the bold (**分组：没有**) is answered by what follows the colon.
func itemsOf(section string) map[string]itemAnswer {
	lines := strings.Split(section, "\n")
	out := map[string]itemAnswer{}
	fenced := make([]bool, len(lines))
	in := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			in = !in
			fenced[i] = true
			continue
		}
		fenced[i] = in
	}
	for i, line := range lines {
		if fenced[i] {
			continue
		}
		spans := boldSpan.FindAllStringSubmatchIndex(line, -1)
		skipNext := false
		for k, m := range spans {
			if skipNext {
				skipNext = false
				continue
			}
			name, tail := nameOf(line[m[2]:m[3]])
			if name == "" {
				continue
			}
			end := len(line)
			if k+1 < len(spans) {
				end = spans[k+1][0]
			}
			written := hasText(tail) || hasText(line[m[1]:end])
			// a bold text right after the name and its colon (**创建**：**没有**) is the answer, not another name
			if k+1 < len(spans) && isColon(line[m[1]:end]) {
				written, skipNext = true, true
			}
			if !written && k == len(spans)-1 {
				for j := i + 1; j < len(lines); j++ {
					if fenced[j] || headingStart.MatchString(lines[j]) || itemStart.MatchString(lines[j]) {
						break
					}
					if hasText(lines[j]) {
						written = true
						break
					}
				}
			}
			a := out[name]
			out[name] = itemAnswer{Found: true, Written: a.Written || written}
		}
	}
	return out
}

// onlyNo is whether a section is, as a whole, 「没有」: its first line (headings not counted) starts with 没有 and
// the 没有 stops there, so 「没有专门的工具，……」 is not.
func onlyNo(section string) bool {
	for _, line := range strings.Split(section, "\n") {
		if headingStart.MatchString(line) || strings.TrimSpace(line) == "" {
			continue
		}
		s := strings.TrimSpace(strings.ReplaceAll(line, "**", ""))
		rest, ok := strings.CutPrefix(s, "没有")
		if !ok {
			return false
		}
		if rest == "" {
			return true
		}
		r := []rune(rest)[0]
		return strings.ContainsRune("。：:，,；;、（(.", r)
	}
	return false
}

// SessionCapability is the capability whose how-to is `dyna session`, wherever dyna drives the console.
const SessionCapability = "会话管理"

// SubagentCapability is the capability whose casting table (when present) must cover every role under agents/.
const SubagentCapability = "子代理"

// Agents are the role names defined as *.md files directly under <plugin>/agents/, sorted.
// A missing agents/ directory returns nil without error.
func (p Plugin) Agents() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(p.Root, "agents"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, nexterr.Plain("读不到插件 agents/ 目录：%v", err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		out = append(out, strings.TrimSuffix(e.Name(), ".md"))
	}
	sort.Strings(out)
	return out, nil
}

var tableSepCell = regexp.MustCompile(`^:?-{3,}:?$`)

func isTableSeparator(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "|") {
		return false
	}
	cells := strings.Split(strings.Trim(t, "|"), "|")
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if !tableSepCell.MatchString(strings.TrimSpace(c)) {
			return false
		}
	}
	return true
}

func castingTableRoles(section string) (roles map[string]bool, hasTable bool) {
	lines := strings.Split(section, "\n")
	fenced := make([]bool, len(lines))
	in := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			in = !in
			fenced[i] = true
			continue
		}
		fenced[i] = in
	}
	roles = map[string]bool{}
	for i := 0; i < len(lines)-1; i++ {
		if fenced[i] || fenced[i+1] {
			continue
		}
		head := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(head, "|") || !isTableSeparator(lines[i+1]) {
			continue
		}
		hcells := strings.Split(strings.Trim(head, "|"), "|")
		if len(hcells) == 0 || !strings.Contains(hcells[0], "角色") {
			continue
		}
		hasTable = true
		for j := i + 2; j < len(lines); j++ {
			if fenced[j] {
				break
			}
			row := strings.TrimSpace(lines[j])
			if !strings.HasPrefix(row, "|") {
				break
			}
			cells := strings.Split(strings.Trim(row, "|"), "|")
			if len(cells) == 0 {
				continue
			}
			first := strings.TrimSpace(cells[0])
			spans := codeSpan.FindAllStringSubmatch(first, -1)
			if len(spans) > 0 {
				for _, m := range spans {
					name := strings.TrimSpace(m[1])
					name = strings.TrimPrefix(name, "idea-loop:")
					if name != "" {
						roles[name] = true
					}
				}
				continue
			}
			for _, part := range strings.FieldsFunc(first, func(r rune) bool { return r == '/' || r == '、' }) {
				name := strings.TrimSpace(part)
				name = strings.TrimPrefix(name, "idea-loop:")
				if name != "" {
					roles[name] = true
				}
			}
		}
	}
	return roles, hasTable
}

var codeSpan = regexp.MustCompile("`([^`\n]+)`")

// consoleCommands are the commands in a section's code (inline spans and fenced lines) that call the command line
// of a console dyna has an implementation for, each once, in order.
func consoleCommands(section string) []string {
	var code []string
	fenced := false
	for _, line := range strings.Split(section, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			code = append(code, strings.TrimSpace(line))
			continue
		}
		for _, m := range codeSpan.FindAllStringSubmatch(line, -1) {
			code = append(code, m[1])
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, c := range code {
		for _, cli := range console.CLIs {
			if consoleCall(cli).MatchString(c) && !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// consoleCall matches a call of cli: the program name as a word that starts a command (at the start, or after a
// shell separator), followed by a subcommand.
func consoleCall(cli string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[;&|(]\s*|\$\(\s*)` + regexp.QuoteMeta(cli) + `\s+[a-z]`)
}

// CheckDescription is what is wrong with one description, a line per problem, each naming its section (and item).
// label is how the description is called in the lines.
func CheckDescription(label, text string, caps []string, tmpl map[string][]TemplateItem, agents ...string) []string {
	var out []string
	add := func(format string, a ...any) { out = append(out, label+"："+fmt.Sprintf(format, a...)) }

	if _, ok := MarkerOf(text); !ok {
		add("开头没有标记行：第一个 ## 小节之前要有一行「标记：」，后面是用反引号包住的环境变量名，或写「没有」")
	}
	known := map[string]bool{}
	for _, c := range caps {
		known[c] = true
	}
	lines := strings.Split(text, "\n")
	for _, h := range headingsOf(lines) {
		if h.level == 2 && !known[h.title] {
			add("「%s」：节名不在能力清单里（能力清单：%s）", h.title, strings.Join(caps, " / "))
		}
	}
	for _, c := range caps {
		section, ok := sectionOf(text, c)
		if !ok {
			add("「%s」：缺这一节", c)
			continue
		}
		if c == SessionCapability {
			for _, cmd := range consoleCommands(section) {
				add("「%s」：写了控制台命令 `%s`，改成 `dyna session` 命令（这个控制台的命令只写在 dyna 的实现里）", c, cmd)
			}
		}
		if onlyNo(section) {
			continue
		}
		if c == SubagentCapability && len(agents) > 0 {
			if roles, hasTable := castingTableRoles(section); hasTable {
				for _, a := range agents {
					if !roles[a] {
						add("「%s」：角色选角表缺 `%s`（插件 `agents/` 下有这个角色）", c, a)
					}
				}
			}
		}
		answers := itemsOf(section)
		for _, it := range tmpl[c] {
			a := answers[it.Name]
			switch {
			case !a.Found:
				add("「%s」：缺项「%s」（没有加粗的项名 **%s**）", c, it.Name, it.Name)
			case !a.Written:
				add("「%s」：项「%s」既没写做法也没写「没有」", c, it.Name)
			}
		}
	}
	return out
}

// Checked is the result of `runtime check`: the descriptions that were looked at, what was wrong with them, and
// any non-fatal notices (such as an earlier place shadowing a plugin description).
type Checked struct {
	Labels   []string
	Problems []string
	Notices  []string
}

func shadowNotice(label, name string) string {
	if len(label) > 0 && label[len(label)-1] < 128 {
		return fmt.Sprintf("%s 的 %s.md 盖住了插件版", label, name)
	}
	return fmt.Sprintf("%s的 %s.md 盖住了插件版", label, name)
}

// Check checks the description in file; with no file, every description with a marker line found in the four
// places (the project, home, the user's root directory, the plugin), the ones a same-named file in an earlier
// place shadows included.
func Check(file string, env home.Env, cwd string) (Checked, error) {
	p, err := PluginFrom(env)
	if err != nil {
		return Checked{}, err
	}
	caps, err := p.Capabilities()
	if err != nil {
		return Checked{}, err
	}
	tmpl, err := p.Template()
	if err != nil {
		return Checked{}, err
	}
	agents, err := p.Agents()
	if err != nil {
		return Checked{}, err
	}
	knownDocs := Known(env, cwd)
	checkOne := func(label, name, path, raw string, extraDir string) []string {
		if BaseOf(raw) == "" {
			return CheckDescription(label, raw, caps, tmpl, agents...)
		}
		var problems []string
		if _, ok := MarkerOf(raw); !ok {
			problems = append(problems, label+"：开头没有标记行：第一个 ## 小节之前要有一行「标记：」，后面是用反引号包住的环境变量名，或写「没有」")
		}
		lookup := func(target string) (string, bool) {
			for _, d := range knownDocs {
				if d.Name == target {
					return d.Path, true
				}
			}
			if extraDir != "" {
				cand := filepath.Join(extraDir, target+".md")
				if st, err := os.Stat(cand); err == nil && !st.IsDir() {
					return cand, true
				}
			}
			return "", false
		}
		merged, err := ResolveText(name, path, lookup, func(p string) (string, error) {
			b, err := os.ReadFile(p)
			if err != nil {
				return "", nexterr.Plain("读不到 %s：%v", p, err)
			}
			return string(b), nil
		})
		if err != nil {
			problems = append(problems, label+"："+err.Error())
			return problems
		}
		return append(problems, CheckDescription(label, merged, caps, tmpl, agents...)...)
	}

	var res Checked
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return Checked{}, nexterr.Plain("读不到 %s：%v", file, err)
		}
		res.Labels = []string{file}
		name := strings.TrimSuffix(filepath.Base(file), ".md")
		res.Problems = checkOne(file, name, file, string(b), filepath.Dir(file))
		return res, nil
	}
	docs := Found(env, cwd)
	if len(docs) == 0 {
		return Checked{}, nexterr.Plain("项目、home、用户根目录、插件的 %s/ 里都没有带标记行的运行环境说明；%s", DataDir, SetupHint)
	}
	pluginNames := map[string]bool{}
	for _, d := range docs {
		if d.Place.Label == PluginPlaceLabel {
			pluginNames[d.Name] = true
		}
	}
	for _, d := range docs {
		if d.Place.Label != PluginPlaceLabel && pluginNames[d.Name] {
			res.Notices = append(res.Notices, shadowNotice(d.Place.Label, d.Name))
		}
		label := d.Name + "（" + d.Path + "）"
		b, err := os.ReadFile(d.Path)
		if err != nil {
			return Checked{}, nexterr.Plain("读不到 %s：%v", d.Path, err)
		}
		res.Labels = append(res.Labels, label)
		res.Problems = append(res.Problems, checkOne(label, d.Name, d.Path, string(b), filepath.Dir(d.Path))...)
	}
	return res, nil
}
