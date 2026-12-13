package lint

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/intent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/jsx"
)

// reSpecCanvas matches a canvas HTML file inside a requirement's temporary directory:
// docs/design/tmp/<spec-slug>/canvas/<file>.html (not canvas/assets/ or legacy preview dirs).
var reSpecCanvas = jsx.Re(`(?:^|/)docs/design/tmp/[^/]+/canvas/[^/]+\.html?$`, "")

func intentPathForCanvas(file string) string {
	if file == "" {
		return ""
	}
	clean := filepath.Clean(file)
	if !reSpecCanvas.MatchString(filepath.ToSlash(clean)) {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Dir(clean)), "intent.md")
}

func knownRuleID(id string) bool {
	if _, ok := canvasRules[id]; ok {
		return true
	}
	for _, r := range rules {
		if r.id == id {
			return true
		}
	}
	return false
}

// allowedRulesForCanvas reads the same requirement's intent.md (if present) and returns every registered
// rule id allowed by a decision of the form "<block> | 放行 <rule-id> | 「quote」" with a non-empty quote.
func allowedRulesForCanvas(file string) map[string]bool {
	p := intentPathForCanvas(file)
	if p == "" {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	doc, _ := intent.Parse(string(raw))
	var allowed map[string]bool
	for _, d := range doc.Decisions {
		parts := strings.Split(d, "|")
		if len(parts) < 3 {
			continue
		}
		if strings.TrimSpace(parts[0]) == "" {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) != 2 || fields[0] != "放行" {
			continue
		}
		ruleID := fields[1]
		if !knownRuleID(ruleID) {
			continue
		}
		quote := strings.TrimSpace(strings.Join(parts[2:], "|"))
		quote = strings.TrimSpace(strings.Trim(quote, `「」『』""''“”‘’`))
		if quote == "" {
			continue
		}
		if allowed == nil {
			allowed = map[string]bool{}
		}
		allowed[ruleID] = true
	}
	return allowed
}

func filterAllowed(findings []Finding, allowed map[string]bool) []Finding {
	if len(allowed) == 0 || len(findings) == 0 {
		return findings
	}
	out := make([]Finding, 0, len(findings))
	for _, f := range findings {
		if allowed[f.ID] {
			continue
		}
		out = append(out, f)
	}
	return out
}
