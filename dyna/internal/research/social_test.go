package research_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/research"
)

type recordedRun struct {
	Provider string         `json:"provider"`
	Endpoint string         `json:"endpoint"`
	MaxCost  *float64       `json:"maxCost"`
	Input    map[string]any `json:"input"`
}

func TestYouTubeSubcommandsAndTranscriptTrim(t *testing.T) {
	var calls []recordedRun
	transcriptResp := `{"runId":"run_yt_tr","provider":"sft","endpoint":"/free/youtube/transcript","status":"COMPLETED","output":{"videoId":"iR529CoRuZo","language":"en","text":"full transcript body","segments":[{"startMs":160,"durationMs":4880,"text":"full transcript body"}]}}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.URL.Path != "/v1/run" {
			http.Error(w, "unexpected route: "+req.URL.Path, http.StatusNotFound)
			return
		}
		var body recordedRun
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		calls = append(calls, body)
		w.Header().Set("Content-Type", "application/json")
		switch body.Endpoint {
		case "/free/youtube/transcript", "/free/youtube/comments", "/free/youtube/video":
			for _, forbidden := range []string{"url", "videoId", "lang"} {
				if _, has := body.Input[forbidden]; has {
					http.Error(w, `{"code":"INVALID_INPUT","message":"additionalProperties not allowed: `+forbidden+`"}`, http.StatusBadRequest)
					return
				}
			}
			if _, hasVideo := body.Input["video"]; !hasVideo {
				http.Error(w, `{"code":"INVALID_INPUT","message":"missing required property: video"}`, http.StatusBadRequest)
				return
			}
			if body.Endpoint == "/free/youtube/transcript" {
				_, _ = w.Write([]byte(transcriptResp))
				return
			}
			_, _ = w.Write([]byte(`{"runId":"run_yt","status":"COMPLETED","output":{"ok":true}}`))
		default:
			_, _ = w.Write([]byte(`{"runId":"run_yt","status":"COMPLETED","output":{"ok":true}}`))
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
	}, "research", "youtube", "search", "toefl 2026", "--limit", "5")
	if r.code != 0 {
		t.Fatalf("youtube search failed: code=%d err=%q", r.code, r.err)
	}
	last := calls[len(calls)-1]
	if last.Provider != "sft" || last.Endpoint != "/free/youtube/search" {
		t.Fatalf("youtube search target = (%s, %s)", last.Provider, last.Endpoint)
	}
	if last.MaxCost == nil || *last.MaxCost != 0 {
		t.Fatalf("youtube search maxCost = %v, want 0", last.MaxCost)
	}
	if last.Input["query"] != "toefl 2026" || last.Input["limit"] != float64(5) {
		t.Fatalf("youtube search input = %#v", last.Input)
	}

	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "youtube", "video", "iR529CoRuZo")
	if r.code != 0 {
		t.Fatalf("youtube video by id failed: code=%d err=%q", r.code, r.err)
	}
	last = calls[len(calls)-1]
	if last.Provider != "sft" || last.Endpoint != "/free/youtube/video" || last.Input["video"] != "iR529CoRuZo" || len(last.Input) != 1 {
		t.Fatalf("youtube video by id call = %+v", last)
	}

	ytURL := "https://www.youtube.com/watch?v=iR529CoRuZo"
	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "youtube", "video", ytURL)
	if r.code != 0 {
		t.Fatalf("youtube video by url failed: code=%d err=%q", r.code, r.err)
	}
	last = calls[len(calls)-1]
	if last.Provider != "sft" || last.Endpoint != "/free/youtube/video" || last.Input["video"] != ytURL || len(last.Input) != 1 {
		t.Fatalf("youtube video by url call = %+v", last)
	}

	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "youtube", "comments", ytURL, "--limit", "20")
	if r.code != 0 {
		t.Fatalf("youtube comments by url failed: code=%d err=%q", r.code, r.err)
	}
	last = calls[len(calls)-1]
	if last.Provider != "sft" || last.Endpoint != "/free/youtube/comments" || last.Input["video"] != ytURL || last.Input["limit"] != float64(20) || len(last.Input) != 2 {
		t.Fatalf("youtube comments by url call = %+v", last)
	}

	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "youtube", "comments", "iR529CoRuZo", "--limit", "20")
	if r.code != 0 {
		t.Fatalf("youtube comments by id failed: code=%d err=%q", r.code, r.err)
	}
	last = calls[len(calls)-1]
	if last.Provider != "sft" || last.Endpoint != "/free/youtube/comments" || last.Input["video"] != "iR529CoRuZo" || last.Input["limit"] != float64(20) || len(last.Input) != 2 {
		t.Fatalf("youtube comments by id call = %+v", last)
	}

	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "youtube", "transcript", "iR529CoRuZo", "--lang", "en")
	if r.code != 0 {
		t.Fatalf("youtube transcript by id failed: code=%d err=%q", r.code, r.err)
	}
	last = calls[len(calls)-1]
	if last.Provider != "sft" || last.Endpoint != "/free/youtube/transcript" || last.Input["video"] != "iR529CoRuZo" || last.Input["language"] != "en" || len(last.Input) != 2 {
		t.Fatalf("youtube transcript by id call = %+v", last)
	}

	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "youtube", "transcript", ytURL, "--lang", "en")
	if r.code != 0 {
		t.Fatalf("youtube transcript by url failed: code=%d err=%q", r.code, r.err)
	}
	last = calls[len(calls)-1]
	if last.Provider != "sft" || last.Endpoint != "/free/youtube/transcript" || last.Input["video"] != ytURL || last.Input["language"] != "en" || len(last.Input) != 2 {
		t.Fatalf("youtube transcript by url call = %+v", last)
	}
	var trimmed struct {
		RunID  string         `json:"runId"`
		Output map[string]any `json:"output"`
	}
	if err := json.Unmarshal([]byte(r.out), &trimmed); err != nil {
		t.Fatalf("invalid transcript JSON: %v (%q)", err, r.out)
	}
	if trimmed.RunID != "run_yt_tr" {
		t.Fatalf("runId = %q, want run_yt_tr", trimmed.RunID)
	}
	if _, hasSeg := trimmed.Output["segments"]; hasSeg {
		t.Fatalf("default transcript must omit segments, got %q", r.out)
	}
	if trimmed.Output["segmentsOmitted"] != true {
		t.Fatalf("default transcript must set segmentsOmitted=true, got %#v", trimmed.Output["segmentsOmitted"])
	}
	if trimmed.Output["text"] != "full transcript body" || trimmed.Output["videoId"] != "iR529CoRuZo" || trimmed.Output["language"] != "en" {
		t.Fatalf("default transcript must preserve text & metadata, got %#v", trimmed.Output)
	}

	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "youtube", "transcript", "iR529CoRuZo", "--with-segments")
	if r.code != 0 {
		t.Fatalf("youtube transcript --with-segments failed: code=%d err=%q", r.code, r.err)
	}
	var full struct {
		Output map[string]any `json:"output"`
	}
	if err := json.Unmarshal([]byte(r.out), &full); err != nil {
		t.Fatalf("invalid full transcript JSON: %v (%q)", err, r.out)
	}
	segs, ok := full.Output["segments"].([]any)
	if !ok || len(segs) != 1 {
		t.Fatalf("--with-segments must preserve segments array, got %#v", full.Output["segments"])
	}
	if _, hasOmitted := full.Output["segmentsOmitted"]; hasOmitted {
		t.Fatalf("--with-segments must not set segmentsOmitted, got %q", r.out)
	}

	transcriptResp = `{"runId":"run_yt_noseg","status":"COMPLETED","output":{"videoId":"iR529CoRuZo","text":"plain text only"}}`
	r = runCLI(func(io *app.IO) {
		io.Env = baseEnv
		io.Research.HTTPClient = srv.Client()
	}, "research", "youtube", "transcript", "iR529CoRuZo")
	if r.code != 0 {
		t.Fatalf("youtube transcript without segments failed: code=%d err=%q", r.code, r.err)
	}
	if strings.Contains(r.out, "segmentsOmitted") {
		t.Fatalf("pass-through without segments should not inject segmentsOmitted: %q", r.out)
	}
	if !strings.Contains(r.out, `"text":"plain text only"`) {
		t.Fatalf("pass-through lost text: %q", r.out)
	}
}

func TestRedditXAndTikTokSubcommands(t *testing.T) {
	var calls []recordedRun
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.URL.Path != "/v1/run" {
			http.Error(w, "unexpected route: "+req.URL.Path, http.StatusNotFound)
			return
		}
		var body recordedRun
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		calls = append(calls, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"runId":"run_social","status":"COMPLETED","output":{"ok":true}}`))
	}))
	defer srv.Close()

	baseEnv := envMap(map[string]string{
		"MONID_API_KEY":      "monid_test_key",
		"MONID_API_BASE_URL": srv.URL,
	})

	cases := []struct {
		name     string
		args     []string
		endpoint string
		wantIn   map[string]any
	}{
		{
			name:     "reddit search",
			args:     []string{"research", "reddit", "search", "lookaway", "--subreddit", "r/macapps", "--sort", "top", "--time", "month", "--limit", "15"},
			endpoint: "/free/reddit/search",
			wantIn:   map[string]any{"query": "lookaway", "subreddit": "macapps", "sort": "top", "time": "month", "limit": float64(15)},
		},
		{
			name:     "reddit comments by url",
			args:     []string{"research", "reddit", "comments", "https://www.reddit.com/r/macapps/comments/abc123/test/", "--sort", "top", "--limit", "25"},
			endpoint: "/free/reddit/comments",
			wantIn:   map[string]any{"url": "https://www.reddit.com/r/macapps/comments/abc123/test/", "sort": "top", "limit": float64(25)},
		},
		{
			name:     "reddit post by id",
			args:     []string{"research", "reddit", "post", "abc123"},
			endpoint: "/free/reddit/post",
			wantIn:   map[string]any{"postId": "abc123"},
		},
		{
			name:     "reddit subreddit",
			args:     []string{"research", "reddit", "subreddit", "/r/Productivity", "--sort", "hot", "--time", "week", "--limit", "10"},
			endpoint: "/free/reddit/subreddit-posts",
			wantIn:   map[string]any{"subreddit": "Productivity", "sort": "hot", "time": "week", "limit": float64(10)},
		},
		{
			name:     "x search",
			args:     []string{"research", "x", "search", "claude code", "--limit", "10"},
			endpoint: "/free/x/search",
			wantIn:   map[string]any{"query": "claude code", "limit": float64(10)},
		},
		{
			name:     "tiktok search",
			args:     []string{"research", "tiktok", "search", "toefl speaking", "--limit", "10"},
			endpoint: "/free/tiktok/search",
			wantIn:   map[string]any{"query": "toefl speaking", "limit": float64(10)},
		},
		{
			name:     "tiktok transcript by url",
			args:     []string{"research", "tiktok", "transcript", "https://www.tiktok.com/@user/video/7123456789"},
			endpoint: "/free/tiktok/transcript",
			wantIn:   map[string]any{"url": "https://www.tiktok.com/@user/video/7123456789"},
		},
		{
			name:     "tiktok comments by id",
			args:     []string{"research", "tiktok", "comments", "7123456789", "--limit", "20"},
			endpoint: "/free/tiktok/comments",
			wantIn:   map[string]any{"videoId": "7123456789", "limit": float64(20)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := len(calls)
			r := runCLI(func(io *app.IO) {
				io.Env = baseEnv
				io.Research.HTTPClient = srv.Client()
			}, tc.args...)
			if r.code != 0 {
				t.Fatalf("%s failed: code=%d err=%q", tc.name, r.code, r.err)
			}
			if len(calls) != before+1 {
				t.Fatalf("%s made %d calls, want 1", tc.name, len(calls)-before)
			}
			got := calls[len(calls)-1]
			if got.Provider != "sft" || got.Endpoint != tc.endpoint {
				t.Fatalf("target = (%s, %s), want (sft, %s)", got.Provider, got.Endpoint, tc.endpoint)
			}
			if got.MaxCost == nil || *got.MaxCost != 0 {
				t.Fatalf("maxCost = %v, want 0", got.MaxCost)
			}
			for k, want := range tc.wantIn {
				if got.Input[k] != want {
					t.Errorf("input[%q] = %#v, want %#v (full input=%#v)", k, got.Input[k], want, got.Input)
				}
			}
			if len(got.Input) != len(tc.wantIn) {
				t.Errorf("unexpected extra keys in input: got %#v, want %#v", got.Input, tc.wantIn)
			}
		})
	}
}

func TestSocialSubcommandsInheritRetryAsyncAndOutput(t *testing.T) {
	redditAttempts := 0
	srv503 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		redditAttempts++
		if redditAttempts == 1 {
			http.Error(w, `{"message":"temporary overload"}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"runId":"run_r1","status":"COMPLETED","output":{"posts":[{"id":"p1"}]}}`))
	}))
	defer srv503.Close()

	r := runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      "monid_test_key",
			"MONID_API_BASE_URL": srv503.URL,
		})
		io.Research.HTTPClient = srv503.Client()
	}, "research", "reddit", "search", "test")
	if r.code != 0 {
		t.Fatalf("reddit search retry failed: code=%d err=%q", r.code, r.err)
	}
	if redditAttempts != 2 {
		t.Fatalf("redditAttempts = %d, want 2", redditAttempts)
	}
	if !strings.Contains(r.out, `"id":"p1"`) {
		t.Fatalf("unexpected reddit search output: %q", r.out)
	}

	xAttempts := 0
	srv429 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		xAttempts++
		http.Error(w, `{"code":"RATE_LIMITED","message":"hourly limit"}`, http.StatusTooManyRequests)
	}))
	defer srv429.Close()

	r = runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      "monid_test_key",
			"MONID_API_BASE_URL": srv429.URL,
		})
		io.Research.HTTPClient = srv429.Client()
	}, "research", "x", "search", "test")
	if r.code == 0 {
		t.Fatalf("expected 429 on x search to fail, got out=%q", r.out)
	}
	if xAttempts != 1 {
		t.Fatalf("429 on x search must not retry, got %d attempts", xAttempts)
	}
	if !strings.Contains(r.err, "429") || !strings.Contains(r.err, "限流") {
		t.Fatalf("429 stderr %q should mention 429 and 限流", r.err)
	}

	pollCalls := 0
	srvAsync := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1/run":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"runId":"run_yt_async","status":"READY"}`))
		case "/v1/runs/run_yt_async":
			pollCalls++
			if pollCalls == 1 {
				_, _ = w.Write([]byte(`{"runId":"run_yt_async","status":"RUNNING"}`))
				return
			}
			_, _ = w.Write([]byte(`{"runId":"run_yt_async","status":"COMPLETED","output":{"videoId":"vid1","text":"hello world","segments":[{"startMs":0,"text":"hello"}]}}`))
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srvAsync.Close()

	outPath := filepath.Join(t.TempDir(), "transcript.json")
	r = runCLI(func(io *app.IO) {
		io.Env = envMap(map[string]string{
			"MONID_API_KEY":      "monid_test_key",
			"MONID_API_BASE_URL": srvAsync.URL,
		})
		io.Research.HTTPClient = srvAsync.Client()
	}, "research", "youtube", "transcript", "vid1", "-o", outPath)
	if r.code != 0 {
		t.Fatalf("async youtube transcript -o failed: code=%d err=%q", r.code, r.err)
	}
	if pollCalls != 2 {
		t.Fatalf("pollCalls = %d, want 2", pollCalls)
	}
	written, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("reading -o file failed: %v", err)
	}
	if strings.Contains(string(written), `"segments":`) {
		t.Fatalf("written transcript file must strip segments: %q", string(written))
	}
	if !strings.Contains(string(written), `"segmentsOmitted":true`) || !strings.Contains(string(written), `"text":"hello world"`) {
		t.Fatalf("written transcript file missing expected fields: %q", string(written))
	}
	var summary struct {
		Path  string `json:"path"`
		Bytes int    `json:"bytes"`
	}
	if err := json.Unmarshal([]byte(r.out), &summary); err != nil {
		t.Fatalf("stdout summary invalid JSON: %v (%q)", err, r.out)
	}
	if summary.Path != outPath || summary.Bytes != len(written) {
		t.Fatalf("summary = %+v, want path=%q bytes=%d", summary, outPath, len(written))
	}
}

func TestStripYouTubeTranscriptSegmentsTopLevelAndInvalid(t *testing.T) {
	top := []byte(`{"videoId":"abc","text":"hi","segments":[{"startMs":0,"text":"hi"}]}`)
	got := string(research.StripYouTubeTranscriptSegments(top))
	if strings.Contains(got, `"segments":`) || !strings.Contains(got, `"segmentsOmitted":true`) {
		t.Fatalf("top-level segments not stripped properly: %q", got)
	}

	raw := []byte(`not-json`)
	if string(research.StripYouTubeTranscriptSegments(raw)) != "not-json" {
		t.Fatalf("invalid JSON should pass through unchanged")
	}
}
