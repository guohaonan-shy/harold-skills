package home

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// FeedbackMemoryItem describes one unhandled feedback memory entry.
type FeedbackMemoryItem struct {
	Path    string `json:"path"`
	RelPath string `json:"relPath"`
	Project string `json:"project"`
	Name    string `json:"name,omitempty"`
	Summary string `json:"summary"`
}

// FeedbackMemoryReport is the result of ListFeedbackMemories.
type FeedbackMemoryReport struct {
	Home  string               `json:"home"`
	Count int                  `json:"count"`
	Items []FeedbackMemoryItem `json:"items"`
}

type memoryFrontmatter struct {
	Type        string
	Name        string
	Description string
	Summary     string
}

// ListFeedbackMemories scans <home>/memory/ and <home>/projects/*/memory/ recursively for
// feedback memories (both top-level `type: feedback` and nested `metadata.type: feedback`),
// skipping graduated/ subdirectories, MEMORY.md indexes, and entries already marked with
// `机械化：` or `不可机械化：` at the end of their body.
func ListFeedbackMemories(homeDir string) (FeedbackMemoryReport, error) {
	rep := FeedbackMemoryReport{
		Home:  homeDir,
		Items: []FeedbackMemoryItem{},
	}

	type scanArea struct {
		dir     string
		project string
	}
	var areas []scanArea
	rootMem := filepath.Join(homeDir, "memory")
	if isDir(rootMem) {
		areas = append(areas, scanArea{dir: rootMem, project: "global"})
	}
	if projDirs, err := filepath.Glob(filepath.Join(homeDir, "projects", "*", "memory")); err == nil {
		sort.Strings(projDirs)
		for _, pd := range projDirs {
			if isDir(pd) {
				projName := filepath.Base(filepath.Dir(pd))
				areas = append(areas, scanArea{dir: pd, project: projName})
			}
		}
	}

	for _, area := range areas {
		err := filepath.WalkDir(area.dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if p != area.dir && (d.Name() == "graduated" || strings.HasPrefix(d.Name(), ".")) {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Name() == "MEMORY.md" || !strings.HasSuffix(d.Name(), ".md") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			fm, body := parseMemoryFile(string(b))
			if !strings.EqualFold(strings.TrimSpace(fm.Type), "feedback") {
				return nil
			}
			if hasMechanizationMarker(body) {
				return nil
			}
			rel, err := filepath.Rel(homeDir, p)
			if err != nil {
				rel = p
			}
			rep.Items = append(rep.Items, FeedbackMemoryItem{
				Path:    p,
				RelPath: filepath.ToSlash(rel),
				Project: area.project,
				Name:    fm.Name,
				Summary: pickMemorySummary(fm, body),
			})
			return nil
		})
		if err != nil {
			return rep, err
		}
	}

	sort.Slice(rep.Items, func(i, j int) bool { return rep.Items[i].RelPath < rep.Items[j].RelPath })
	rep.Count = len(rep.Items)
	return rep, nil
}

func parseMemoryFile(raw string) (memoryFrontmatter, string) {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return memoryFrontmatter{}, text
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return memoryFrontmatter{}, text
	}
	fmText := strings.Join(lines[1:end], "\n")
	body := strings.Join(lines[end+1:], "\n")

	var doc map[string]any
	if err := yaml.Unmarshal([]byte(fmText), &doc); err == nil && doc != nil {
		fm := memoryFrontmatter{
			Type:        stringVal(doc["type"]),
			Name:        stringVal(doc["name"]),
			Description: stringVal(doc["description"]),
			Summary:     stringVal(doc["summary"]),
		}
		if fm.Type == "" {
			if meta, ok := doc["metadata"].(map[string]any); ok {
				fm.Type = stringVal(meta["type"])
				if fm.Name == "" {
					fm.Name = stringVal(meta["name"])
				}
				if fm.Description == "" {
					fm.Description = stringVal(meta["description"])
				}
				if fm.Summary == "" {
					fm.Summary = stringVal(meta["summary"])
				}
			}
		}
		return fm, body
	}

	return parseMemoryFrontmatterFallback(fmText), body
}

func stringVal(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func parseMemoryFrontmatterFallback(fmText string) memoryFrontmatter {
	var fm memoryFrontmatter
	inMetadata := false
	for _, line := range strings.Split(fmText, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		if !indented {
			inMetadata = trimmed == "metadata:"
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = unquote(v)
		switch k {
		case "type":
			if !indented || inMetadata {
				if fm.Type == "" {
					fm.Type = v
				}
			}
		case "name":
			if fm.Name == "" {
				fm.Name = v
			}
		case "description":
			if fm.Description == "" {
				fm.Description = v
			}
		case "summary":
			if fm.Summary == "" {
				fm.Summary = v
			}
		}
	}
	return fm
}

func hasMechanizationMarker(body string) bool {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	checked := 0
	for i := len(lines) - 1; i >= 0 && checked < 8; i-- {
		s := strings.TrimSpace(lines[i])
		if s == "" {
			continue
		}
		checked++
		s = strings.TrimLeft(s, "-*> \t")
		s = strings.TrimPrefix(s, "**")
		s = strings.TrimPrefix(s, "__")
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "机械化：") ||
			strings.HasPrefix(s, "机械化:") ||
			strings.HasPrefix(s, "不可机械化：") ||
			strings.HasPrefix(s, "不可机械化:") {
			return true
		}
	}
	return false
}

func pickMemorySummary(fm memoryFrontmatter, body string) string {
	for _, cand := range []string{fm.Description, fm.Summary, fm.Name} {
		if s := strings.TrimSpace(cand); s != "" {
			return s
		}
	}
	for _, line := range strings.Split(body, "\n") {
		s := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#-*>\t "))
		if s != "" {
			if r := []rune(s); len(r) > 120 {
				return string(r[:120]) + "…"
			}
			return s
		}
	}
	return ""
}
