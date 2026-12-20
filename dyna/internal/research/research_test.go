package research_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/research"
)

type memKeyring struct {
	data map[string]string
}

func newMemKeyring() *memKeyring {
	return &memKeyring{data: map[string]string{}}
}

func (m *memKeyring) Get(service, account string) (string, error) {
	v, ok := m.data[service+"\x00"+account]
	if !ok {
		return "", research.ErrSecretNotFound
	}
	return v, nil
}

func (m *memKeyring) Set(service, account, secret string) error {
	m.data[service+"\x00"+account] = secret
	return nil
}

type runResult struct {
	out  string
	err  string
	code int
}

func runCLI(mutate func(*app.IO), args ...string) runResult {
	var out, errb bytes.Buffer
	io := app.IO{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errb,
		Env:    func(string) string { return "" },
		Research: research.Deps{
			Keyring: newMemKeyring(),
			Sleep:   func(time.Duration) {},
		},
	}
	if mutate != nil {
		mutate(&io)
	}
	code := app.Run(args, io)
	return runResult{out: out.String(), err: errb.String(), code: code}
}

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoginAndBalanceAuthPrecedence(t *testing.T) {
	kr := newMemKeyring()

	// Missing both env and keyring fails with setup hint.
	r := runCLI(func(io *app.IO) {
		io.Research.Keyring = kr
	}, "research", "balance")
	if r.code == 0 {
		t.Fatalf("expected non-zero exit when API key is missing, got out=%q", r.out)
	}
	for _, want := range []string{"dyna research login", "MONID_API_KEY"} {
		if !strings.Contains(r.err, want) {
			t.Errorf("missing-key stderr %q should mention %q", r.err, want)
		}
	}

	// Passing API key as positional CLI argument is rejected.
	r = runCLI(func(io *app.IO) {
		io.Research.Keyring = kr
	}, "research", "login", "monid_live_plaintext")
	if r.code == 0 {
		t.Fatalf("expected login with positional arg to fail, got out=%q", r.out)
	}

	// Login via stdin stores secret without echoing it.
	keychainSecret := "monid_live_keychain_secret"
	r = runCLI(func(io *app.IO) {
		io.Stdin = strings.NewReader(keychainSecret + "\n")
		io.Research.Keyring = kr
	}, "research", "login")
	if r.code != 0 {
		t.Fatalf("login via stdin failed: code=%d err=%q", r.code, r.err)
	}
	if strings.Contains(r.out, keychainSecret) || strings.Contains(r.err, keychainSecret) {
		t.Fatalf("login must not echo key: out=%q err=%q", r.out, r.err)
	}
	stored, err := kr.Get(research.KeychainService, research.KeychainAccount)
	if err != nil || stored != keychainSecret {
		t.Fatalf("keyring stored (%q, %v), want (%q, nil)", stored, err, keychainSecret)
	}

	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != "/v1/wallet/balance" {
			http.Error(w, "unexpected route", http.StatusNotFound)
			return
		}
		gotAuth = req.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"balance":0,"held":0}`))
	}))
	defer srv.Close()

	// Keyring key is used when MONID_API_KEY is unset.
	r = runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{"MONID_API_BASE_URL": srv.URL})
		io.Research.Keyring = kr
		io.Research.HTTPClient = srv.Client()
	}, "research", "balance")
	if r.code != 0 {
		t.Fatalf("balance via keyring failed: code=%d err=%q", r.code, r.err)
	}
	if gotAuth != "Bearer "+keychainSecret {
		t.Fatalf("Authorization = %q, want Bearer %s", gotAuth, keychainSecret)
	}
	var bal map[string]any
	if err := json.Unmarshal([]byte(r.out), &bal); err != nil {
		t.Fatalf("balance stdout not valid JSON: %v (%q)", err, r.out)
	}
	if bal["balance"] != float64(0) || bal["held"] != float64(0) {
		t.Fatalf("unexpected balance payload: %v", bal)
	}

	// MONID_API_KEY takes precedence over keyring.
	envSecret := "monid_live_env_override"
	r = runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      envSecret,
			"MONID_API_BASE_URL": srv.URL,
		})
		io.Research.Keyring = kr
		io.Research.HTTPClient = srv.Client()
	}, "research", "balance")
	if r.code != 0 {
		t.Fatalf("balance via env failed: code=%d err=%q", r.code, r.err)
	}
	if gotAuth != "Bearer "+envSecret {
		t.Fatalf("Authorization = %q, want Bearer %s", gotAuth, envSecret)
	}
}

func TestDiscoverAndInspect(t *testing.T) {
	var discoverBodies []map[string]any
	var inspectBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1/discover/endpoints":
			var body map[string]any
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			discoverBodies = append(discoverBodies, body)
			_, _ = w.Write([]byte(`{"items":[{"provider":"sft","endpoint":"/free/reddit/search","tags":["free"],"price":{"type":"FIXED","amount":{"value":0,"currency":"USD"}}}]}`))
		case "/v1/inspect":
			if err := json.NewDecoder(req.Body).Decode(&inspectBody); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"provider":"sft","endpoint":"/free/reddit/search","tags":["free"],"price":{"type":"FIXED","amount":{"value":0,"currency":"USD"}},"inputSchema":{"type":"object","properties":{"query":{"type":"string"}}}}`))
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	baseEnv := envMap(map[string]string{
		"MONID_API_KEY":      "monid_test_key",
		"MONID_API_BASE_URL": srv.URL,
	})

	r := runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "discover", "reddit search")
	if r.code != 0 {
		t.Fatalf("discover default failed: code=%d err=%q", r.code, r.err)
	}
	if len(discoverBodies) != 1 {
		t.Fatalf("expected 1 discover call, got %d", len(discoverBodies))
	}
	if discoverBodies[0]["q"] != "reddit search" {
		t.Fatalf("discover q = %v, want reddit search", discoverBodies[0]["q"])
	}
	tags, ok := discoverBodies[0]["tags"].([]any)
	if !ok || len(tags) != 1 || tags[0] != "free" {
		t.Fatalf("discover default must filter by tags=[free], got %#v", discoverBodies[0]["tags"])
	}

	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "discover", "--all", "--limit", "10", "twitter search")
	if r.code != 0 {
		t.Fatalf("discover --all failed: code=%d err=%q", r.code, r.err)
	}
	if len(discoverBodies) != 2 {
		t.Fatalf("expected 2 discover calls, got %d", len(discoverBodies))
	}
	if _, hasTags := discoverBodies[1]["tags"]; hasTags {
		t.Fatalf("discover --all must omit tags filter, got %#v", discoverBodies[1]["tags"])
	}
	if discoverBodies[1]["limit"] != float64(10) {
		t.Fatalf("discover --limit = %v, want 10", discoverBodies[1]["limit"])
	}

	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "inspect", "sft", "/free/reddit/search")
	if r.code != 0 {
		t.Fatalf("inspect failed: code=%d err=%q", r.code, r.err)
	}
	if inspectBody["provider"] != "sft" || inspectBody["endpoint"] != "/free/reddit/search" {
		t.Fatalf("inspect body = %#v", inspectBody)
	}
	for _, want := range []string{`"inputSchema"`, `"tags":["free"]`, `"price"`} {
		if !strings.Contains(r.out, want) {
			t.Errorf("inspect output %q should contain %s", r.out, want)
		}
	}
}

func TestRunFreeGuardAndInputOutput(t *testing.T) {
	runCalled := 0
	var lastRunBody map[string]any
	inspectResponses := map[string]string{
		"tikhub:/paid/search":    `{"provider":"tikhub","endpoint":"/paid/search","tags":[],"price":{"type":"FIXED","amount":{"value":0.02,"currency":"USD"}}}`,
		"mystery:/unknown/price": `{"provider":"mystery","endpoint":"/unknown/price"}`,
		"sft:/free/reddit":       `{"provider":"sft","endpoint":"/free/reddit","tags":["free"],"price":{"type":"FIXED","amount":{"value":0,"currency":"USD"}}}`,
		"zero:/zero/price":       `{"provider":"zero","endpoint":"/zero/price","price":0}`,
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1/inspect":
			var body struct {
				Provider string `json:"provider"`
				Endpoint string `json:"endpoint"`
			}
			_ = json.NewDecoder(req.Body).Decode(&body)
			resp, ok := inspectResponses[body.Provider+":"+body.Endpoint]
			if !ok {
				http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(resp))
		case "/v1/run":
			runCalled++
			_ = json.NewDecoder(req.Body).Decode(&lastRunBody)
			_, _ = w.Write([]byte(`{"runId":"run_1","status":"COMPLETED","output":{"items":["ok"]}}`))
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	baseEnv := envMap(map[string]string{
		"MONID_API_KEY":      "monid_test_key",
		"MONID_API_BASE_URL": srv.URL,
	})

	// Paid endpoint is rejected without calling /v1/run.
	r := runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "run", "tikhub", "/paid/search", "-i", `{}`)
	if r.code == 0 {
		t.Fatalf("paid endpoint must be rejected, got out=%q", r.out)
	}
	if !strings.Contains(r.err, "免费") {
		t.Errorf("paid rejection stderr %q should mention 免费", r.err)
	}
	if runCalled != 0 {
		t.Fatalf("paid endpoint must not invoke /v1/run, got %d calls", runCalled)
	}

	// Missing price & tags fails closed without calling /v1/run.
	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "run", "mystery", "/unknown/price", "-i", `{}`)
	if r.code == 0 {
		t.Fatalf("endpoint without price/tags must fail closed, got out=%q", r.out)
	}
	if runCalled != 0 {
		t.Fatalf("fail-closed endpoint must not invoke /v1/run, got %d calls", runCalled)
	}

	// Free-tagged endpoint succeeds with inline -i JSON and returns compact JSON.
	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "run", "sft", "/free/reddit", "-i", `{"query":"golang"}`)
	if r.code != 0 {
		t.Fatalf("free endpoint failed: code=%d err=%q", r.code, r.err)
	}
	if runCalled != 1 {
		t.Fatalf("expected 1 /v1/run call, got %d", runCalled)
	}
	if lastRunBody["maxCost"] != float64(0) {
		t.Fatalf("expected maxCost=0 in /v1/run request, got %#v", lastRunBody["maxCost"])
	}
	if strings.Contains(strings.TrimSpace(r.out), "\n") {
		t.Fatalf("expected compact single-line JSON, got %q", r.out)
	}
	if !strings.Contains(r.out, `"items":["ok"]`) {
		t.Fatalf("unexpected run output: %q", r.out)
	}

	// Zero-price endpoint succeeds with -f input-file and -o output file.
	tmpDir := t.TempDir()
	inPath := filepath.Join(tmpDir, "input.json")
	outPath := filepath.Join(tmpDir, "nested", "result.json")
	if err := os.WriteFile(inPath, []byte(`{"query":"from-file"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "run", "zero", "/zero/price", "-f", inPath, "-o", outPath)
	if r.code != 0 {
		t.Fatalf("run with -f and -o failed: code=%d err=%q", r.code, r.err)
	}
	written, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("output file not written: %v", err)
	}
	if !strings.Contains(string(written), `"items":["ok"]`) {
		t.Fatalf("output file content unexpected: %q", string(written))
	}
	if strings.Contains(r.out, `"items":["ok"]`) {
		t.Fatalf("stdout with -o must only print summary, not full payload: %q", r.out)
	}
	var summary struct {
		Path  string `json:"path"`
		Bytes int    `json:"bytes"`
	}
	if err := json.Unmarshal([]byte(r.out), &summary); err != nil {
		t.Fatalf("stdout summary should be valid JSON: %v (%q)", err, r.out)
	}
	if summary.Path != outPath || summary.Bytes != len(written) {
		t.Fatalf("summary = %+v, want path=%q bytes=%d", summary, outPath, len(written))
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRetryTransientNetworkAnd5xx(t *testing.T) {
	// 502 -> 503 -> 200 succeeds after 2 retries with 1s, 3s backoff.
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		attempts++
		switch attempts {
		case 1:
			http.Error(w, `{"message":"bad gateway"}`, http.StatusBadGateway)
		case 2:
			http.Error(w, `{"message":"service unavailable"}`, http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"balance":0,"held":0}`))
		}
	}))
	defer srv.Close()

	var sleeps []time.Duration
	r := runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      "monid_test_key",
			"MONID_API_BASE_URL": srv.URL,
		})
		io.Research.HTTPClient = srv.Client()
		io.Research.Sleep = func(d time.Duration) { sleeps = append(sleeps, d) }
	}, "research", "balance")
	if r.code != 0 {
		t.Fatalf("expected success after 2 retries, got code=%d err=%q", r.code, r.err)
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
	wantSleeps := []time.Duration{1 * time.Second, 3 * time.Second}
	if !reflect.DeepEqual(sleeps, wantSleeps) {
		t.Fatalf("backoff sleeps = %v, want %v", sleeps, wantSleeps)
	}

	// Exhausting 2 retries on 504 stops at 3 attempts and fails.
	failAttempts := 0
	srv504 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		failAttempts++
		http.Error(w, `{"message":"gateway timeout"}`, http.StatusGatewayTimeout)
	}))
	defer srv504.Close()

	r = runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      "monid_test_key",
			"MONID_API_BASE_URL": srv504.URL,
		})
		io.Research.HTTPClient = srv504.Client()
	}, "research", "balance")
	if r.code == 0 {
		t.Fatalf("expected failure after exhausting 504 retries, got out=%q", r.out)
	}
	if failAttempts != 3 {
		t.Fatalf("504 attempts = %d, want 3 (1 initial + 2 retries)", failAttempts)
	}

	// Transient transport/TLS/timeout error retries and succeeds.
	netAttempts := 0
	netClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			netAttempts++
			if netAttempts == 1 {
				return nil, errors.New("net/http: TLS handshake timeout")
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"balance":0,"held":0}`)),
			}, nil
		}),
	}
	r = runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      "monid_test_key",
			"MONID_API_BASE_URL": "https://api.monid.example",
		})
		io.Research.HTTPClient = netClient
	}, "research", "balance")
	if r.code != 0 {
		t.Fatalf("expected retry success after TLS handshake timeout, got code=%d err=%q", r.code, r.err)
	}
	if netAttempts != 2 {
		t.Fatalf("netAttempts = %d, want 2", netAttempts)
	}
}

func TestNoRetryOn429And4xx(t *testing.T) {
	calls429 := 0
	srv429 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls429++
		w.Header().Set("Retry-After", "60")
		http.Error(w, `{"code":"RATE_LIMITED","message":"hourly free quota reached"}`, http.StatusTooManyRequests)
	}))
	defer srv429.Close()

	r := runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      "monid_test_key",
			"MONID_API_BASE_URL": srv429.URL,
		})
		io.Research.HTTPClient = srv429.Client()
	}, "research", "balance")
	if r.code == 0 {
		t.Fatalf("expected 429 to fail, got out=%q", r.out)
	}
	if calls429 != 1 {
		t.Fatalf("429 must not retry, got %d calls", calls429)
	}
	for _, want := range []string{"429", "限流"} {
		if !strings.Contains(r.err, want) {
			t.Errorf("429 stderr %q should mention %q", r.err, want)
		}
	}

	calls400 := 0
	srv400 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls400++
		http.Error(w, `{"code":"BAD_REQUEST","message":"invalid query"}`, http.StatusBadRequest)
	}))
	defer srv400.Close()

	r = runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      "monid_test_key",
			"MONID_API_BASE_URL": srv400.URL,
		})
		io.Research.HTTPClient = srv400.Client()
	}, "research", "discover", "bad")
	if r.code == 0 {
		t.Fatalf("expected 400 to fail, got out=%q", r.out)
	}
	if calls400 != 1 {
		t.Fatalf("400 must not retry, got %d calls", calls400)
	}
}

func TestAsync202Polling(t *testing.T) {
	pollCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1/inspect":
			_, _ = w.Write([]byte(`{"provider":"sft","endpoint":"/free/reddit/search","tags":["free"],"price":{"type":"FIXED","amount":{"value":0,"currency":"USD"}}}`))
		case "/v1/run":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"runId":"run_async_1","status":"READY"}`))
		case "/v1/runs/run_async_1":
			pollCalls++
			if pollCalls == 1 {
				_, _ = w.Write([]byte(`{"runId":"run_async_1","status":"RUNNING"}`))
				return
			}
			_, _ = w.Write([]byte(`{"runId":"run_async_1","status":"COMPLETED","output":{"posts":[1,2]}}`))
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	r := runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      "monid_test_key",
			"MONID_API_BASE_URL": srv.URL,
		})
		io.Research.HTTPClient = srv.Client()
	}, "research", "run", "sft", "/free/reddit/search", "-i", `{"query":"test"}`)
	if r.code != 0 {
		t.Fatalf("async 202 run failed: code=%d err=%q", r.code, r.err)
	}
	if pollCalls != 2 {
		t.Fatalf("pollCalls = %d, want 2", pollCalls)
	}
	if !strings.Contains(r.out, `"posts":[1,2]`) {
		t.Fatalf("unexpected async output: %q", r.out)
	}

	// Terminal FAILED status returns non-zero error.
	srvFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1/inspect":
			_, _ = w.Write([]byte(`{"provider":"sft","endpoint":"/free/reddit/search","tags":["free"]}`))
		case "/v1/run":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"runId":"run_fail_1","status":"READY"}`))
		case "/v1/runs/run_fail_1":
			_, _ = w.Write([]byte(`{"runId":"run_fail_1","status":"FAILED","reason":"upstream crashed"}`))
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srvFail.Close()

	r = runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      "monid_test_key",
			"MONID_API_BASE_URL": srvFail.URL,
		})
		io.Research.HTTPClient = srvFail.Client()
	}, "research", "run", "sft", "/free/reddit/search", "-i", `{}`)
	if r.code == 0 {
		t.Fatalf("expected FAILED async run to return non-zero, got out=%q", r.out)
	}
	if !strings.Contains(r.err, "FAILED") {
		t.Errorf("FAILED run stderr %q should mention FAILED", r.err)
	}
}
