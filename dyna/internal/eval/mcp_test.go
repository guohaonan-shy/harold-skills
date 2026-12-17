package eval

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

func TestLoadEvalMCPConfigHandlesExplicitDefaultMissingAndMalformed(t *testing.T) {
	homeDir := t.TempDir()

	cfg, err := LoadEvalMCPConfig("", homeDir)
	if err != nil {
		t.Fatalf("missing default should succeed: %v", err)
	}
	if len(cfg.Servers) != 0 {
		t.Fatalf("expected empty servers, got %+v", cfg.Servers)
	}

	if _, err := LoadEvalMCPConfig(filepath.Join(homeDir, "nope.json"), homeDir); err == nil {
		t.Fatalf("expected error for missing explicit config")
	}

	badJSON := filepath.Join(homeDir, "bad.json")
	_ = os.WriteFile(badJSON, []byte(`{"mcpServers":`), 0o644)
	if _, err := LoadEvalMCPConfig(badJSON, homeDir); err == nil {
		t.Fatalf("expected error for malformed JSON")
	}

	noKey := filepath.Join(homeDir, "nokey.json")
	_ = os.WriteFile(noKey, []byte(`{"other":{}}`), 0o644)
	if _, err := LoadEvalMCPConfig(noKey, homeDir); err == nil {
		t.Fatalf("expected error when mcpServers is missing")
	}

	defPath := DefaultEvalMCPConfigPath(homeDir)
	_ = os.MkdirAll(filepath.Dir(defPath), 0o755)
	_ = os.WriteFile(defPath, []byte(`{"mcpServers":{"posthog":{"command":"npx","args":["posthog"]},"extra":{"command":"echo"}}}`), 0o644)
	cfg, err = LoadEvalMCPConfig("", homeDir)
	if err != nil {
		t.Fatalf("valid default failed: %v", err)
	}
	if _, ok := cfg.Servers["posthog"]; !ok {
		t.Fatalf("expected posthog in default config, got %+v", cfg.Servers)
	}
	if cfg.Source != defPath {
		t.Errorf("source = %q, want %q", cfg.Source, defPath)
	}

	_ = os.WriteFile(defPath, []byte(`not json`), 0o644)
	if _, err := LoadEvalMCPConfig("", homeDir); err == nil {
		t.Fatalf("expected error for corrupted default config")
	}
}

func TestWriteCaseMCPConfigExtractsOnlyRequestedExactKeys(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "eval-mcp.json")
	_ = os.WriteFile(cfgPath, []byte(`{
		"mcpServers": {
			"posthog": {"command": "npx", "args": ["-y", "posthog-mcp"]},
			"extra-srv": {"command": "echo", "args": ["nope"]}
		}
	}`), 0o644)
	cfg, err := LoadEvalMCPConfig(cfgPath, dir)
	if err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(dir, "subset.json")
	outPath, err := WriteCaseMCPConfig(cfg, []string{"posthog", "other"}, dest)
	if err != nil {
		t.Fatal(err)
	}
	if outPath != dest {
		t.Fatalf("outPath = %q, want %q", outPath, dest)
	}
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.MCPServers) != 1 || parsed.MCPServers["posthog"] == nil {
		t.Fatalf("expected only posthog, got %+v", parsed.MCPServers)
	}

	nonePath := filepath.Join(dir, "none.json")
	outPath, err = WriteCaseMCPConfig(cfg, []string{"unmatched"}, nonePath)
	if err != nil || outPath != "" {
		t.Fatalf("expected empty path when no overlap, got %q, %v", outPath, err)
	}
	if _, err := os.Stat(nonePath); !os.IsNotExist(err) {
		t.Fatalf("expected no file written when no overlap")
	}
}

func TestParseClaudeMCPListParsesRealOutputAndRejectsUnparsable(t *testing.T) {
	sample := strings.Join([]string{
		"Checking MCP server health…",
		"",
		"claude.ai Linear: https://mcp.linear.app/mcp - ✔ Connected",
		"plugin:posthog:posthog: https://mcp.posthog.com/mcp (HTTP) - ! Needs authentication",
		"plugin:excalidrawer:excalidrawer: npx -y -p npm:excalidrawer@^0.6.1 -c excalidrawer-mcp - ✔ Connected",
		"harold-personal: node /Users/x/index.js - ✗ Failed to connect",
	}, "\n")

	servers, err := ParseClaudeMCPList(sample)
	if err != nil {
		t.Fatalf("ParseClaudeMCPList: %v", err)
	}
	if len(servers) != 4 {
		t.Fatalf("got %d servers: %+v", len(servers), servers)
	}
	gotNames := []string{servers[0].Name, servers[1].Name, servers[2].Name, servers[3].Name}
	wantNames := []string{"claude.ai Linear", "plugin:posthog:posthog", "plugin:excalidrawer:excalidrawer", "harold-personal"}
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Fatalf("names = %v, want %v", gotNames, wantNames)
	}
	if servers[0].Status != "connected" || servers[2].Status != "connected" {
		t.Errorf("expected connected status, got %q and %q", servers[0].Status, servers[2].Status)
	}
	if servers[1].Status != "Needs authentication" {
		t.Errorf("posthog status = %q", servers[1].Status)
	}
	if servers[3].Status != "Failed to connect" {
		t.Errorf("harold-personal status = %q", servers[3].Status)
	}

	if _, err := ParseClaudeMCPList("Checking MCP server health…\n\n"); err == nil {
		t.Fatalf("expected error when no service lines parsed")
	}
}

func TestPreflightMCPSkipsListWhenUnneededAndCachesOnceAcrossCases(t *testing.T) {
	homeDir := t.TempDir()

	listCalls := 0
	failList := func([]string) (string, error) {
		listCalls++
		return "", errors.New("should not be called")
	}
	if _, msg := PreflightMCP([]Case{{Name: "a"}}, "", homeDir, nil, failList); msg != "" {
		t.Fatalf("unexpected problem for case without mcp: %s", msg)
	}
	if listCalls != 0 {
		t.Fatalf("listMCP called %d times, want 0", listCalls)
	}

	cfgPath := filepath.Join(homeDir, "mcp.json")
	_ = os.WriteFile(cfgPath, []byte(`{"mcpServers":{"posthog":{"command":"echo"}}}`), 0o644)
	if _, msg := PreflightMCP([]Case{{Name: "a", MCP: []string{"posthog"}}}, cfgPath, homeDir, nil, failList); msg != "" {
		t.Fatalf("unexpected problem when covered by config: %s", msg)
	}
	if listCalls != 0 {
		t.Fatalf("listMCP called %d times, want 0", listCalls)
	}

	okList := func([]string) (string, error) {
		listCalls++
		return "plugin:excalidrawer:excalidrawer: npx -y x - ✔ Connected\nplugin:posthog:posthog: https://x - ! Needs authentication\n", nil
	}
	cases := []Case{
		{Name: "c1", MCP: []string{"posthog", "excalidrawer"}},
		{Name: "c2", MCP: []string{"excalidrawer"}},
	}
	if _, msg := PreflightMCP(cases, cfgPath, homeDir, nil, okList); msg != "" {
		t.Fatalf("expected preflight pass (posthog in config, excalidrawer connected in list), got: %s", msg)
	}
	if listCalls != 1 {
		t.Fatalf("listMCP called %d times, want 1", listCalls)
	}

	_, msg := PreflightMCP([]Case{{Name: "c1", MCP: []string{"posthog", "workspace-mcp"}}}, "", homeDir, nil, okList)
	if !strings.Contains(msg, "环境缺") || !strings.Contains(msg, "posthog") || !strings.Contains(msg, "workspace-mcp") {
		t.Fatalf("expected 环境缺 mentioning posthog and workspace-mcp, got: %s", msg)
	}

	errList := func([]string) (string, error) {
		return "auth daemon unreachable", errors.New("exit status 1")
	}
	_, msg = PreflightMCP([]Case{{Name: "c1", MCP: []string{"workspace-mcp"}}}, "", homeDir, nil, errList)
	if !strings.Contains(msg, "环境缺") || !strings.Contains(msg, "workspace-mcp") || !strings.Contains(msg, "auth daemon unreachable") {
		t.Fatalf("expected 环境缺 with failure summary, got: %s", msg)
	}
}

const fakeMCPClaudeScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const prompt = args[args.indexOf('-p') + 1];
const pd = args.includes('--plugin-dir') ? args[args.indexOf('--plugin-dir') + 1] : null;
const mcpIdx = args.indexOf('--mcp-config');
const mcpPath = mcpIdx >= 0 ? args[mcpIdx + 1] : null;
let mcpContent = null;
if (mcpPath && fs.existsSync(mcpPath)) {
  mcpContent = JSON.parse(fs.readFileSync(mcpPath, 'utf8'));
}
const hasBrowserMCP = fs.existsSync(path.join(process.cwd(), '.mcp.json'));
fs.appendFileSync(process.env.FAKE_MCP_LOG, JSON.stringify({
  kind: pd ? 'worker' : 'judge',
  mcpPath,
  mcpContent,
  hasBrowserMCP,
}) + '\n');

const emit = (o) => process.stdout.write(JSON.stringify({ session_id: 'mcp-sess', ...o }) + '\n');
if (pd) {
  const initServers = process.env.FAKE_INIT_SERVERS ? JSON.parse(process.env.FAKE_INIT_SERVERS) : [];
  emit({ type: 'system', subtype: 'init', mcp_servers: initServers });
  if (process.env.FAKE_HANG_AFTER_INIT === '1') {
    setInterval(() => {}, 1000);
    return;
  }
  const mark = fs.readFileSync(path.join(pd, 'MARK'), 'utf8');
  const m = /^reply: (.*)$/m.exec(mark);
  const text = m ? m[1] : 'FIXED';
  emit({ type: 'result', result: text, total_cost_usd: 0.1, num_turns: 1, duration_ms: 5, modelUsage: { fake: { outputTokens: 10 } } });
} else {
  const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
  const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
  const ans = (s) => (s.includes('FIXED') ? '是' : '否');
  emit({ type: 'result', result: JSON.stringify({ A: { answer: ans(a), cite: 'A' }, B: { answer: ans(b), cite: 'B' } }), total_cost_usd: 0.05, num_turns: 1, duration_ms: 5, modelUsage: { fake: { outputTokens: 10 } } });
}
`

type mcpCallRecord struct {
	Kind       string `json:"kind"`
	MCPPath    string `json:"mcpPath"`
	MCPContent *struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	} `json:"mcpContent"`
	HasBrowserMCP bool `json:"hasBrowserMCP"`
}

func readMCPCalls(t *testing.T, logPath string) []mcpCallRecord {
	t.Helper()
	b, err := os.ReadFile(logPath)
	if err != nil {
		return nil
	}
	var out []mcpCallRecord
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if line == "" {
			continue
		}
		var r mcpCallRecord
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("parse call log %q: %v", line, err)
		}
		out = append(out, r)
	}
	return out
}

func runEvalCmdInMem(d Deps, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	d.Stdout = &stdout
	d.Stderr = &stderr
	cmd := Command(d)
	cmd.SetArgs(args)
	err := cmd.Execute()
	if err == nil {
		return 0, stdout.String(), stderr.String()
	}
	var ex *nexterr.Exit
	if errors.As(err, &ex) {
		msg := ex.Msg
		if stderr.Len() > 0 {
			msg = stderr.String() + msg
		}
		return ex.Code, stdout.String(), msg
	}
	return 1, stdout.String(), stderr.String() + err.Error()
}

func setupMCPE2E(t *testing.T, caseExtra map[string]any, pluginFiles map[string]map[string]string) (e2eEnv, string, string) {
	t.Helper()
	env := setupE2E(t, e2eSetupOpts{
		before:      "reply: OLD\n",
		after:       "reply: FIXED\n",
		caseExtra:   caseExtra,
		pluginFiles: pluginFiles,
	})
	fakeBin := filepath.Join(env.root, "fake-mcp-claude")
	if err := os.WriteFile(fakeBin, []byte(fakeMCPClaudeScript), 0o755); err != nil {
		t.Fatal(err)
	}
	callLog := filepath.Join(env.root, "mcp-calls.jsonl")
	_ = os.WriteFile(callLog, nil, 0o644)
	fakeHome := filepath.Join(env.root, "user-home")
	_ = os.MkdirAll(fakeHome, 0o755)
	env.bin = fakeBin
	return env, callLog, fakeHome
}

func baseMCPEnvSlice(fakeBin, callLog, fakeHome, tmpDir string, extra ...string) []string {
	var out []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "RETRO_") || strings.HasPrefix(kv, "TMPDIR=") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"HOME="+fakeHome,
		"TMPDIR="+tmpDir,
		"RETRO_CLAUDE_BIN="+fakeBin,
		"RETRO_CODEX_BIN=",
		"FAKE_MCP_LOG="+callLog,
	)
	out = append(out, extra...)
	return out
}

func TestEvalMCPPreflightExits2BeforeStartingAnySession(t *testing.T) {
	pluginFiles := map[string]map[string]string{
		"before": {"skills/a/SKILL.md": "# rule\n"},
		"after":  {"skills/a/SKILL.md": "# rule\n"},
	}
	env, callLog, fakeHome := setupMCPE2E(t, map[string]any{
		"mcp": []any{"workspace-mcp"},
	}, pluginFiles)

	listCalls := 0
	deps := Deps{
		EnvRaw: baseMCPEnvSlice(env.bin, callLog, fakeHome, env.tmp),
		Cwd:    env.root,
		ListMCP: func([]string) (string, error) {
			listCalls++
			return "claude.ai Linear: https://mcp.linear.app/mcp - ✔ Connected\n", nil
		},
	}

	code, _, errMsg := runEvalCmdInMem(deps,
		"replay", "--case", "demo-case",
		"--repo", env.repo,
		"--before-plugin", filepath.Join(env.root, "before", "idea-loop"),
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-replay"),
	)
	if code != ExitBadArgs || !strings.Contains(errMsg, "环境缺") || !strings.Contains(errMsg, "workspace-mcp") {
		t.Fatalf("replay: code=%d err=%q", code, errMsg)
	}
	if calls := readMCPCalls(t, callLog); len(calls) != 0 {
		t.Fatalf("expected 0 claude calls on replay preflight failure, got %d", len(calls))
	}

	code, _, errMsg = runEvalCmdInMem(deps,
		"ablate", "skills/a/SKILL.md", "--case", "demo-case", "--runs", "1",
		"--repo", env.repo,
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-ablate"),
	)
	if code != ExitBadArgs || !strings.Contains(errMsg, "环境缺") || !strings.Contains(errMsg, "workspace-mcp") {
		t.Fatalf("ablate: code=%d err=%q", code, errMsg)
	}
	if calls := readMCPCalls(t, callLog); len(calls) != 0 {
		t.Fatalf("expected 0 claude calls on ablate preflight failure, got %d", len(calls))
	}
	if listCalls != 2 {
		t.Errorf("expected 1 list call per command (2 total), got %d", listCalls)
	}
}

func TestEvalMCPInjectsSubsetToWorkersOnlyAcrossReplayRunLargeAblateCoreAndDefaultPath(t *testing.T) {
	pluginFiles := map[string]map[string]string{
		"before": {"skills/a/SKILL.md": "# rule\n", ".claude-plugin/plugin.json": `{"version":"1.0.0"}`},
		"after":  {"skills/a/SKILL.md": "# rule\n", ".claude-plugin/plugin.json": `{"version":"1.0.0"}`},
	}
	env, callLog, fakeHome := setupMCPE2E(t, map[string]any{
		"mcp":     []any{"posthog"},
		"browser": true,
		"guards":  []any{"skills/a/SKILL.md"},
		"core":    true,
	}, pluginFiles)

	cfgJSON := `{"mcpServers":{"posthog":{"command":"npx","args":["posthog"]},"extra-srv":{"command":"echo"}}}`
	explicitCfg := filepath.Join(env.root, "custom-mcp.json")
	_ = os.WriteFile(explicitCfg, []byte(cfgJSON), 0o644)

	listCalls := 0
	failList := func([]string) (string, error) {
		listCalls++
		return "", errors.New("listMCP must not be called when config covers all required connectors")
	}
	initOK := `[{"name":"posthog","status":"connected"}]`
	baseEnv := baseMCPEnvSlice(env.bin, callLog, fakeHome, env.tmp, "FAKE_INIT_SERVERS="+initOK)

	assertCalls := func(t *testing.T, label string, wantWorkers int) {
		t.Helper()
		calls := readMCPCalls(t, callLog)
		workers, judges := 0, 0
		for _, c := range calls {
			if c.Kind == "worker" {
				workers++
				if c.MCPPath == "" || c.MCPContent == nil {
					t.Fatalf("%s: worker missing --mcp-config: %+v", label, c)
				}
				if len(c.MCPContent.MCPServers) != 1 || c.MCPContent.MCPServers["posthog"] == nil {
					t.Fatalf("%s: worker mcpServers = %+v, want only posthog", label, c.MCPContent.MCPServers)
				}
				if !c.HasBrowserMCP {
					t.Fatalf("%s: expected browser .mcp.json to coexist with --mcp-config", label)
				}
			} else {
				judges++
				if c.MCPPath != "" {
					t.Fatalf("%s: judge must not receive --mcp-config, got %q", label, c.MCPPath)
				}
			}
		}
		if workers != wantWorkers || judges == 0 {
			t.Fatalf("%s: workers=%d (want %d), judges=%d", label, workers, wantWorkers, judges)
		}
	}

	deps := Deps{EnvRaw: baseEnv, Cwd: env.root, ListMCP: failList}

	_ = os.WriteFile(callLog, nil, 0o644)
	code, _, errMsg := runEvalCmdInMem(deps,
		"replay", "--case", "demo-case",
		"--mcp-config", explicitCfg,
		"--repo", env.repo,
		"--before-plugin", filepath.Join(env.root, "before", "idea-loop"),
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-replay"),
	)
	if code != 0 {
		t.Fatalf("replay failed: code=%d err=%s", code, errMsg)
	}
	assertCalls(t, "replay", 2)

	defCfg := DefaultEvalMCPConfigPath(fakeHome)
	_ = os.MkdirAll(filepath.Dir(defCfg), 0o755)
	_ = os.WriteFile(defCfg, []byte(cfgJSON), 0o644)
	_ = os.WriteFile(callLog, nil, 0o644)
	code, _, errMsg = runEvalCmdInMem(deps,
		"replay", "--run-large", "--pr", "99", "--case", "demo-case",
		"--repo", env.repo,
		"--before-plugin", filepath.Join(env.root, "before", "idea-loop"),
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-large"),
	)
	if code != 0 {
		t.Fatalf("replay --run-large failed: code=%d err=%s", code, errMsg)
	}
	assertCalls(t, "replay --run-large (default config)", 2)

	_ = os.WriteFile(callLog, nil, 0o644)
	code, _, errMsg = runEvalCmdInMem(deps,
		"ablate", "skills/a/SKILL.md", "--case", "demo-case", "--runs", "1",
		"--mcp-config", explicitCfg,
		"--repo", env.repo,
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-ablate"),
	)
	if code != 0 {
		t.Fatalf("ablate failed: code=%d err=%s", code, errMsg)
	}
	assertCalls(t, "ablate", 2)

	_ = os.WriteFile(callLog, nil, 0o644)
	code, _, errMsg = runEvalCmdInMem(deps,
		"ablate", "--core", "--model", "fake-model", "--runs", "1",
		"--repo", env.repo,
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-core"),
	)
	if code != 0 {
		t.Fatalf("ablate --core failed: code=%d err=%s", code, errMsg)
	}
	assertCalls(t, "ablate --core", 2)

	if listCalls != 0 {
		t.Fatalf("expected 0 listMCP calls, got %d", listCalls)
	}
}

func TestEvalMCPInitFailureAbortsImmediatelyWithExit2AndNoJudge(t *testing.T) {
	pluginFiles := map[string]map[string]string{
		"before": {"skills/a/SKILL.md": "# rule\n", ".claude-plugin/plugin.json": `{"version":"1.0.0"}`},
		"after":  {"skills/a/SKILL.md": "# rule\n", ".claude-plugin/plugin.json": `{"version":"1.0.0"}`},
	}
	env, callLog, fakeHome := setupMCPE2E(t, map[string]any{
		"mcp":    []any{"posthog"},
		"guards": []any{"skills/a/SKILL.md"},
		"core":   true,
	}, pluginFiles)

	cfgPath := filepath.Join(env.root, "mcp.json")
	_ = os.WriteFile(cfgPath, []byte(`{"mcpServers":{"posthog":{"command":"echo"}}}`), 0o644)

	initBad := `[{"name":"plugin:posthog:posthog","status":"needs-auth"}]`
	deps := Deps{
		EnvRaw: baseMCPEnvSlice(env.bin, callLog, fakeHome, env.tmp,
			"FAKE_INIT_SERVERS="+initBad,
			"FAKE_HANG_AFTER_INIT=1",
		),
		Cwd: env.root,
	}

	checkAbort := func(label string, args ...string) {
		t.Helper()
		_ = os.WriteFile(callLog, nil, 0o644)
		start := time.Now()
		code, _, errMsg := runEvalCmdInMem(deps, args...)
		if elapsed := time.Since(start); elapsed > 10*time.Second {
			t.Fatalf("%s: took %v, expected immediate abort", label, elapsed)
		}
		if code != ExitBadArgs {
			t.Fatalf("%s: code=%d, want %d; err=%s", label, code, ExitBadArgs, errMsg)
		}
		if !strings.Contains(errMsg, "环境缺") || !strings.Contains(errMsg, "posthog") || !strings.Contains(errMsg, "needs-auth") {
			t.Fatalf("%s: unexpected err=%q", label, errMsg)
		}
		for _, c := range readMCPCalls(t, callLog) {
			if c.Kind == "judge" {
				t.Fatalf("%s: judge should not be started after init abort", label)
			}
		}
	}

	checkAbort("replay",
		"replay", "--case", "demo-case", "--mcp-config", cfgPath, "--timeout-min", "1",
		"--repo", env.repo,
		"--before-plugin", filepath.Join(env.root, "before", "idea-loop"),
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-r"),
	)
	checkAbort("replay --run-large",
		"replay", "--run-large", "--pr", "88", "--case", "demo-case", "--mcp-config", cfgPath, "--timeout-min", "1",
		"--repo", env.repo,
		"--before-plugin", filepath.Join(env.root, "before", "idea-loop"),
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-l"),
	)
	checkAbort("ablate",
		"ablate", "skills/a/SKILL.md", "--case", "demo-case", "--runs", "1", "--mcp-config", cfgPath, "--timeout-min", "1",
		"--repo", env.repo,
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-a"),
	)
	checkAbort("ablate --core",
		"ablate", "--core", "--model", "fake-model", "--runs", "1", "--mcp-config", cfgPath, "--timeout-min", "1",
		"--repo", env.repo,
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-c"),
	)
}

func TestEvalCaseWithoutMCPSkipsListAndRunsNormally(t *testing.T) {
	env, callLog, fakeHome := setupMCPE2E(t, nil, nil)

	listCalls := 0
	deps := Deps{
		EnvRaw: baseMCPEnvSlice(env.bin, callLog, fakeHome, env.tmp),
		Cwd:    env.root,
		ListMCP: func([]string) (string, error) {
			listCalls++
			return "", errors.New("must not be called for cases without mcp")
		},
	}

	code, _, errMsg := runEvalCmdInMem(deps,
		"replay", "--case", "demo-case",
		"--repo", env.repo,
		"--before-plugin", filepath.Join(env.root, "before", "idea-loop"),
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out-nomcp"),
	)
	if code != 0 {
		t.Fatalf("replay without mcp failed: code=%d err=%s", code, errMsg)
	}
	if listCalls != 0 {
		t.Fatalf("listMCP called %d times, want 0", listCalls)
	}
}
