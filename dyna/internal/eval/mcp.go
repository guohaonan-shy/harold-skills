package eval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

// DefaultEvalMCPListTimeout is how long `claude mcp list` may run during preflight.
const DefaultEvalMCPListTimeout = 45 * time.Second

// EvalMCPConfig holds parsed mcpServers definitions loaded from `--mcp-config` or `~/.idea-loop/eval-mcp.json`.
type EvalMCPConfig struct {
	Source  string
	Servers map[string]json.RawMessage
}

// DefaultEvalMCPConfigPath returns `<userHome>/.idea-loop/eval-mcp.json`, or "" when userHome is empty.
func DefaultEvalMCPConfigPath(userHome string) string {
	if strings.TrimSpace(userHome) == "" {
		return ""
	}
	return filepath.Join(userHome, ".idea-loop", "eval-mcp.json")
}

// LoadEvalMCPConfig loads MCP server definitions from explicitPath when non-empty, otherwise from
// `~/.idea-loop/eval-mcp.json` if it exists. Missing default file yields an empty config; missing
// explicit file or malformed JSON/structure returns an error.
func LoadEvalMCPConfig(explicitPath, userHome string) (*EvalMCPConfig, error) {
	path := strings.TrimSpace(explicitPath)
	isExplicit := path != ""
	if !isExplicit {
		path = DefaultEvalMCPConfigPath(userHome)
		if path == "" {
			return &EvalMCPConfig{Servers: map[string]json.RawMessage{}}, nil
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if !isExplicit && errors.Is(err, os.ErrNotExist) {
			return &EvalMCPConfig{Servers: map[string]json.RawMessage{}}, nil
		}
		if isExplicit {
			return nil, fmt.Errorf("--mcp-config 读不了 %s：%v", path, err)
		}
		return nil, fmt.Errorf("默认评测连接器配置 %s 读不了：%v", path, err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(b, &root); err != nil || root == nil {
		return nil, fmt.Errorf("连接器配置 %s 不是合法的 JSON 对象：%v", path, err)
	}
	rawServers, ok := root["mcpServers"]
	if !ok {
		return nil, fmt.Errorf("连接器配置 %s 缺 mcpServers 对象", path)
	}
	var servers map[string]json.RawMessage
	if err := json.Unmarshal(rawServers, &servers); err != nil || servers == nil {
		return nil, fmt.Errorf("连接器配置 %s 的 mcpServers 必须是 JSON 对象", path)
	}
	return &EvalMCPConfig{Source: path, Servers: servers}, nil
}

// WriteCaseMCPConfig extracts only the exact keys in required that exist in cfg.Servers and writes
// them to destPath as `{"mcpServers": {...}}`. Returns "" without writing a file when none match.
func WriteCaseMCPConfig(cfg *EvalMCPConfig, required []string, destPath string) (string, error) {
	if cfg == nil || len(cfg.Servers) == 0 || len(required) == 0 {
		return "", nil
	}
	subset := make(map[string]json.RawMessage)
	for _, name := range required {
		if raw, ok := cfg.Servers[name]; ok {
			subset[name] = raw
		}
	}
	if len(subset) == 0 {
		return "", nil
	}
	payload := struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}{MCPServers: subset}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", err
	}
	b = append(b, '\n')
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(destPath, b, 0o600); err != nil {
		return "", err
	}
	return destPath, nil
}

// StrictMCPForCase reports whether the tested session should pass `--strict-mcp-config`:
// true when the case declares no connectors or every declared connector is covered by cfg,
// false when any declared connector relies on host-connected fallback.
func StrictMCPForCase(cfg *EvalMCPConfig, required []string) bool {
	if len(required) == 0 {
		return true
	}
	if cfg == nil || len(cfg.Servers) == 0 {
		return false
	}
	for _, name := range required {
		if _, ok := cfg.Servers[name]; !ok {
			return false
		}
	}
	return true
}

func extraMCPConfigsForCase(project string, browser, strict bool) []string {
	if !strict || !browser || strings.TrimSpace(project) == "" {
		return nil
	}
	return []string{filepath.Join(project, ".mcp.json")}
}

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

// ParseClaudeMCPList parses the text output of `claude mcp list` into server status records.
// Returns an error when no service lines can be parsed.
func ParseClaudeMCPList(output string) ([]claudestream.MCPServer, error) {
	cleaned := ansiEscapeRe.ReplaceAllString(output, "")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")

	var servers []claudestream.MCPServer
	for _, line := range strings.Split(cleaned, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		colonIdx := strings.Index(trimmed, ": ")
		if colonIdx <= 0 {
			continue
		}
		name := strings.TrimSpace(trimmed[:colonIdx])
		rest := trimmed[colonIdx+2:]
		dashIdx := strings.LastIndex(rest, " - ")
		if dashIdx < 0 {
			continue
		}
		statusPart := strings.TrimSpace(rest[dashIdx+3:])
		statusText := trimStatusPrefix(statusPart)
		if name == "" || statusText == "" {
			continue
		}
		if claudestream.IsMCPConnected(statusText) {
			statusText = "connected"
		}
		servers = append(servers, claudestream.MCPServer{Name: name, Status: statusText})
	}
	if len(servers) == 0 {
		return nil, fmt.Errorf("无法从 claude mcp list 输出解析出任何服务行")
	}
	return servers, nil
}

func trimStatusPrefix(s string) string {
	s = strings.TrimSpace(s)
	return strings.TrimSpace(strings.TrimLeftFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsSymbol(r) || unicode.IsPunct(r)
	}))
}

func runClaudeMCPList(env []string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultEvalMCPListTimeout)
	defer cancel()
	bin := claudeBinFromEnv(env)
	cmd := exec.CommandContext(ctx, bin, "mcp", "list")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return string(out), fmt.Errorf("claude mcp list 超时（>%s）", DefaultEvalMCPListTimeout)
	}
	return string(out), err
}

func summarizeFailure(output string, err error) string {
	var parts []string
	if err != nil {
		parts = append(parts, err.Error())
	}
	trimmed := strings.TrimSpace(ansiEscapeRe.ReplaceAllString(output, ""))
	if trimmed != "" {
		if len(trimmed) > 300 {
			trimmed = trimmed[:300] + "…"
		}
		parts = append(parts, trimmed)
	}
	return strings.Join(parts, "；")
}

// PreflightMCP checks all connectors declared by cases before starting any session.
// Cases without `mcp` skip preflight with zero overhead.
func PreflightMCP(cases []Case, explicitConfigPath, userHome string, env []string, listMCP func([]string) (string, error)) (*EvalMCPConfig, string) {
	var required []string
	seen := map[string]bool{}
	for _, c := range cases {
		for _, name := range c.MCP {
			if !seen[name] {
				seen[name] = true
				required = append(required, name)
			}
		}
	}
	if len(required) == 0 {
		return nil, ""
	}
	cfg, err := LoadEvalMCPConfig(explicitConfigPath, userHome)
	if err != nil {
		return nil, err.Error()
	}
	var uncovered []string
	for _, name := range required {
		if _, ok := cfg.Servers[name]; !ok {
			uncovered = append(uncovered, name)
		}
	}
	if len(uncovered) == 0 {
		return cfg, ""
	}

	if listMCP == nil {
		listMCP = runClaudeMCPList
	}
	rawOut, listErr := listMCP(env)
	var servers []claudestream.MCPServer
	var parseErr error
	if listErr == nil {
		servers, parseErr = ParseClaudeMCPList(rawOut)
	}

	var missing []string
	var failureNote string
	if listErr != nil || parseErr != nil {
		for _, name := range uncovered {
			missing = append(missing, fmt.Sprintf("%s（未命中配置且无法核对本机连接器列表）", name))
		}
		errToReport := listErr
		if errToReport == nil {
			errToReport = parseErr
		}
		failureNote = fmt.Sprintf("；claude mcp list 失败：%s", summarizeFailure(rawOut, errToReport))
	} else {
		for _, name := range uncovered {
			connected := false
			matchedStatus := ""
			for _, srv := range servers {
				if !claudestream.MatchMCPServerName(name, srv.Name) {
					continue
				}
				if claudestream.IsMCPConnected(srv.Status) {
					connected = true
					break
				}
				if matchedStatus == "" || srv.Name == name {
					matchedStatus = srv.Status
				}
			}
			if !connected {
				if matchedStatus == "" {
					missing = append(missing, fmt.Sprintf("%s（未配置）", name))
				} else {
					missing = append(missing, fmt.Sprintf("%s（%s）", name, matchedStatus))
				}
			}
		}
	}

	if len(missing) > 0 {
		defPath := DefaultEvalMCPConfigPath(userHome)
		if defPath == "" {
			defPath = "~/.idea-loop/eval-mcp.json"
		}
		return nil, fmt.Sprintf("环境缺：以下连接器缺失或未连上：%s%s。请在 %s 配置 mcpServers、通过 --mcp-config <文件> 传入，或在 Claude Code 里完成认证后重跑",
			strings.Join(missing, "、"), failureNote, defPath)
	}
	return cfg, ""
}

// FormatInitMCPProblem formats an environment-missing message when system/init reports required MCP servers
// as missing or not connected.
func FormatInitMCPProblem(sideLabel string, problems []claudestream.MCPProblem, dir string) string {
	items := make([]string, len(problems))
	for i, p := range problems {
		if p.Actual != "" && p.Actual != p.Name {
			items[i] = fmt.Sprintf("%s（实际 %s：%s）", p.Name, p.Actual, p.Status)
		} else {
			items[i] = fmt.Sprintf("%s（%s）", p.Name, p.Status)
		}
	}
	return fmt.Sprintf("环境缺：%s会话启动时以下连接器未连上：%s；已中止会话（现场在 %s）。请检查连接器配置或重新认证后重跑",
		sideLabel, strings.Join(items, "、"), dir)
}

func (d Deps) userHomeDir(env []string) string {
	return home.UserHome(envFuncOf(env))
}

func (d Deps) preflightMCP(cases []Case, explicitConfigPath string) (*EvalMCPConfig, string) {
	env := d.envSlice()
	return PreflightMCP(cases, explicitConfigPath, d.userHomeDir(env), env, d.ListMCP)
}
