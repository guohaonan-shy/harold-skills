package designmd

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

var (
	requiredSections = []string{
		"审美标杆",
		"全局视觉原则",
		"Never",
		"代码与资产真值指针",
	}

	legacyTokenKeys = map[string]bool{
		"colors":     true,
		"typography": true,
		"rounded":    true,
		"spacing":    true,
		"components": true,
	}

	legacySectionTitles = map[string]bool{
		"Overview":                 true,
		"Colors":                   true,
		"Typography":               true,
		"Layout":                   true,
		"Elevation & Depth":        true,
		"Shapes":                   true,
		"Motion":                   true,
		"Voice & Content Strategy": true,
		"Components":               true,
		"Do's and Don'ts":          true,
		"Taste":                    true,
		"Responsive Behavior":      true,
		"Known Gaps":               true,
	}

	frontmatterBlockRe = regexp.MustCompile(`^---\n((?s:.*?))\n---[ \t]*(?:\n|$)`)
	topLevelKeyRe      = regexp.MustCompile(`^([A-Za-z0-9_-]+)[ \t]*:`)
	fenceRe            = regexp.MustCompile("^\\s*(`{3,}|~{3,})")
	h2Re               = regexp.MustCompile(`^##[ \t]+(.+?)[ \t]*$`)
	mdLinkTargetRe     = regexp.MustCompile(`\]\([^)]*\)`)
	rawURLRe           = regexp.MustCompile(`https?://\S+`)
	filePointerRe      = regexp.MustCompile(`@[A-Za-z0-9_./~-]+`)
	pxRemRe            = regexp.MustCompile(`(?i)\d+(?:\.\d+)?(?:px|rem)`)
	listItemRe         = regexp.MustCompile(`^[ \t]*(?:[-*+]|\d+[.)])[ \t]+`)
	dateISORe          = regexp.MustCompile(`(?:^|[^0-9A-Za-z_])(20\d{2}[-/.]\d{1,2}(?:[-/.]\d{1,2})?)(?:$|[^0-9A-Za-z_])`)
	dateCNRe           = regexp.MustCompile(`20\d{2}\s*年\s*\d{1,2}\s*月(?:\s*\d{1,2}\s*[日号])?`)
	namedExceptionRe   = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_])named\s+exception(?:$|[^A-Za-z0-9_])`)
)

type fmKey struct {
	name string
	line int
}

type heading struct {
	title string
	line  int
}

type document struct {
	fmKeys        []fmKey
	body          string
	bodyStartLine int
	bodyLines     []string
}

func parseDocument(content string) document {
	text := strings.ReplaceAll(content, "\r\n", "\n")
	loc := frontmatterBlockRe.FindStringSubmatchIndex(text)
	if loc == nil {
		return document{
			body:          text,
			bodyStartLine: 1,
			bodyLines:     strings.Split(text, "\n"),
		}
	}
	fmText := text[loc[2]:loc[3]]
	body := text[loc[1]:]
	startLine := strings.Count(text[:loc[1]], "\n") + 1
	return document{
		fmKeys:        extractFMKeys(fmText),
		body:          body,
		bodyStartLine: startLine,
		bodyLines:     strings.Split(body, "\n"),
	}
}

func extractFMKeys(fmText string) []fmKey {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(fmText), &doc); err == nil && doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root := doc.Content[0]
		if root.Kind == yaml.MappingNode {
			keys := make([]fmKey, 0, len(root.Content)/2)
			for i := 0; i+1 < len(root.Content); i += 2 {
				k := root.Content[i]
				keys = append(keys, fmKey{name: k.Value, line: k.Line + 1})
			}
			return keys
		}
	}
	var keys []fmKey
	for i, line := range strings.Split(fmText, "\n") {
		if m := topLevelKeyRe.FindStringSubmatch(line); m != nil {
			keys = append(keys, fmKey{name: m[1], line: i + 2})
		}
	}
	return keys
}

func scanBodyHeadings(lines []string, startLine int) []heading {
	var out []heading
	forEachBodyLine(lines, startLine, func(lineNum int, line string) {
		if m := h2Re.FindStringSubmatch(line); m != nil {
			out = append(out, heading{title: strings.TrimSpace(m[1]), line: lineNum})
		}
	})
	return out
}

func forEachBodyLine(lines []string, startLine int, fn func(lineNum int, line string)) {
	var fenceChar byte
	var fenceLen int
	for i, line := range lines {
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			marker := m[1]
			if fenceLen == 0 {
				fenceChar = marker[0]
				fenceLen = len(marker)
				continue
			}
			if marker[0] == fenceChar && len(marker) >= fenceLen {
				fenceChar = 0
				fenceLen = 0
				continue
			}
		}
		if fenceLen > 0 {
			continue
		}
		fn(startLine+i, line)
	}
}

// Lint checks DESIGN.md content against the minimal harness rules.
func Lint(content string) Report {
	doc := parseDocument(content)
	headings := scanBodyHeadings(doc.bodyLines, doc.bodyStartLine)
	if isLegacyFormat(doc, headings) {
		return buildReport([]Finding{{
			Severity: "warning",
			Rule:     "legacy-format",
			Line:     1,
			Message:  "检测到未迁移的旧版 DESIGN.md；请调用 design-studio:design-modeling 走「迁移」瘦身为 4 节极简规范",
		}})
	}
	findings := []Finding{}

	add := func(severity, rule string, line int, msg string) {
		findings = append(findings, Finding{
			Severity: severity,
			Rule:     rule,
			Line:     line,
			Message:  msg,
		})
	}

	bodyChars := utf8.RuneCountInString(strings.TrimSpace(doc.body))
	if bodyChars > MaxBodyChars {
		add("error", "max-length", doc.bodyStartLine, fmt.Sprintf("正文共 %d 字，超过上限 %d 字", bodyChars, MaxBodyChars))
	}

	sectionLines := map[string][]int{}
	for _, h := range headings {
		sectionLines[h.title] = append(sectionLines[h.title], h.line)
	}
	for _, req := range requiredSections {
		lines := sectionLines[req]
		if len(lines) == 0 {
			add("error", "required-sections", doc.bodyStartLine, fmt.Sprintf("缺少必备节：## %s", req))
			continue
		}
		for _, dupLine := range lines[1:] {
			add("error", "required-sections", dupLine, fmt.Sprintf("必备节重复出现：## %s", req))
		}
	}

	for _, k := range doc.fmKeys {
		if legacyTokenKeys[k.name] {
			add("error", "no-token-mirror", k.line, fmt.Sprintf("禁止在 frontmatter 中镜像 token 键 %q，数值应回归代码真值指针", k.name))
		}
	}

	checkRawValues(doc.bodyLines, doc.bodyStartLine, add)
	checkDateOrPagePrecedent(doc.bodyLines, doc.bodyStartLine, add)

	return buildReport(findings)
}

func isLegacyFormat(doc document, headings []heading) bool {
	requiredSet := map[string]bool{}
	for _, r := range requiredSections {
		requiredSet[r] = true
	}
	legacySeen := map[string]bool{}
	for _, h := range headings {
		if requiredSet[h.title] {
			return false
		}
		if legacySectionTitles[h.title] {
			legacySeen[h.title] = true
		}
	}
	for _, k := range doc.fmKeys {
		if legacyTokenKeys[k.name] {
			return true
		}
	}
	return len(legacySeen) >= 2
}

func buildReport(findings []Finding) Report {
	if findings == nil {
		findings = []Finding{}
	}
	var sum Summary
	for _, f := range findings {
		switch f.Severity {
		case "error":
			sum.Errors++
		case "warning":
			sum.Warnings++
		}
	}
	return Report{Findings: findings, Summary: sum}
}

func stripLinksAndURLs(line string) string {
	s := mdLinkTargetRe.ReplaceAllString(line, "]()")
	return rawURLRe.ReplaceAllString(s, " ")
}

func checkRawValues(lines []string, startLine int, add func(severity, rule string, line int, msg string)) {
	type blockKind int
	const (
		blockNone blockKind = iota
		blockTable
		blockList
	)
	var curKind blockKind
	var curStart, curCount int
	flushBlock := func() {
		if curKind != blockNone && curCount >= 3 {
			kindName := "Markdown 表格"
			if curKind == blockList {
				kindName = "连续列表块"
			}
			add("error", "no-raw-values", curStart, fmt.Sprintf("%s内出现 %d 处带 px/rem 单位的裸数值（上限 2 处），请改用代码真值指针", kindName, curCount))
		}
		curKind = blockNone
		curStart = 0
		curCount = 0
	}

	var fenceChar byte
	var fenceLen int
	for i, line := range lines {
		lineNum := startLine + i
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			marker := m[1]
			if fenceLen == 0 {
				flushBlock()
				fenceChar = marker[0]
				fenceLen = len(marker)
				continue
			}
			if marker[0] == fenceChar && len(marker) >= fenceLen {
				fenceChar = 0
				fenceLen = 0
				continue
			}
		}
		cleaned := stripLinksAndURLs(line)
		if hex, ok := findBareHex(cleaned); ok {
			add("error", "no-raw-values", lineNum, fmt.Sprintf("正文禁止出现裸 hex 色号 %s，请改用代码真值指针", hex))
		}
		if fenceLen > 0 {
			continue
		}

		trimmed := strings.TrimSpace(line)
		switch {
		case listItemRe.MatchString(line):
			if curKind != blockList {
				flushBlock()
				curKind = blockList
				curStart = lineNum
			}
			curCount += countPxRem(line)
		case isTableLine(trimmed):
			if curKind != blockTable {
				flushBlock()
				curKind = blockTable
				curStart = lineNum
			}
			curCount += countPxRem(line)
		case curKind == blockList && trimmed != "" && !strings.HasPrefix(trimmed, "#") && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")):
			curCount += countPxRem(line)
		default:
			flushBlock()
		}
	}
	flushBlock()
}

func isTableLine(trimmed string) bool {
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return false
	}
	if strings.HasPrefix(trimmed, "|") || strings.Count(trimmed, "|") >= 2 {
		return true
	}
	idx := strings.IndexByte(trimmed, '|')
	return idx > 0 && idx < len(trimmed)-1
}

func findBareHex(s string) (string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] != '#' {
			continue
		}
		if i > 0 && isHexPrevDisallowed(s[i-1]) {
			continue
		}
		j := i + 1
		for j < len(s) && isHexDigit(s[j]) {
			j++
		}
		n := j - (i + 1)
		if n != 3 && n != 6 && n != 8 {
			continue
		}
		if j < len(s) && isWordChar(s[j]) {
			continue
		}
		digits := s[i+1 : j]
		if n == 3 && !hasHexAlpha(digits) {
			continue
		}
		return s[i:j], true
	}
	return "", false
}

func isHexPrevDisallowed(b byte) bool {
	return isWordChar(b) || b == '/' || b == '#'
}

func isWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func hasHexAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if (s[i] >= 'a' && s[i] <= 'f') || (s[i] >= 'A' && s[i] <= 'F') {
			return true
		}
	}
	return false
}

func countPxRem(line string) int {
	if strings.Contains(line, "主端视口") {
		return 0
	}
	cleaned := stripLinksAndURLs(line)
	cleaned = filePointerRe.ReplaceAllString(cleaned, " ")
	matches := pxRemRe.FindAllStringIndex(cleaned, -1)
	count := 0
	for _, m := range matches {
		if m[0] > 0 && isWordChar(cleaned[m[0]-1]) {
			continue
		}
		if m[1] < len(cleaned) && isWordChar(cleaned[m[1]]) {
			continue
		}
		count++
	}
	return count
}

func checkDateOrPagePrecedent(lines []string, startLine int, add func(severity, rule string, line int, msg string)) {
	forEachBodyLine(lines, startLine, func(lineNum int, line string) {
		cleaned := stripLinksAndURLs(line)
		if m := dateISORe.FindStringSubmatch(cleaned); m != nil {
			add("error", "no-date-or-page-precedent", lineNum, fmt.Sprintf("正文禁止出现带日期先例 %q", m[1]))
			return
		}
		if m := dateCNRe.FindString(cleaned); m != "" {
			add("error", "no-date-or-page-precedent", lineNum, fmt.Sprintf("正文禁止出现带日期先例 %q", m))
			return
		}
		if namedExceptionRe.MatchString(cleaned) || strings.Contains(cleaned, "某月某页") {
			add("error", "no-date-or-page-precedent", lineNum, "正文禁止出现页面特例堆叠标记，单页例外应留设计档案")
		}
	})
}

type findingKey struct {
	severity string
	rule     string
	message  string
}

// Diff compares lint results of before and after DESIGN.md content and marks any added error as a regression.
func Diff(beforeContent, afterContent string) DiffReport {
	before := Lint(beforeContent)
	after := Lint(afterContent)

	beforeCount := map[findingKey]int{}
	for _, f := range before.Findings {
		beforeCount[findingKey{f.Severity, f.Rule, f.Message}]++
	}
	added := []Finding{}
	for _, f := range after.Findings {
		k := findingKey{f.Severity, f.Rule, f.Message}
		if beforeCount[k] > 0 {
			beforeCount[k]--
			continue
		}
		added = append(added, f)
	}

	afterCount := map[findingKey]int{}
	for _, f := range after.Findings {
		afterCount[findingKey{f.Severity, f.Rule, f.Message}]++
	}
	resolved := []Finding{}
	for _, f := range before.Findings {
		k := findingKey{f.Severity, f.Rule, f.Message}
		if afterCount[k] > 0 {
			afterCount[k]--
			continue
		}
		resolved = append(resolved, f)
	}

	regression := false
	for _, f := range added {
		if f.Severity == "error" {
			regression = true
			break
		}
	}

	return DiffReport{
		Regression: regression,
		Before:     before.Summary,
		After:      after.Summary,
		Findings: DiffFindings{
			Added:    added,
			Resolved: resolved,
		},
	}
}
