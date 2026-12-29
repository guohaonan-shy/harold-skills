package env_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/env"
)

func fakeRT(known []string, marker string) env.RuntimeSource {
	return env.RuntimeSource{
		KnownNames: func() []string { return known },
		MatchMarker: func() (string, []string, bool) {
			if marker == "" {
				return "", nil, false
			}
			return marker, nil, true
		},
	}
}

func TestEnvVarName(t *testing.T) {
	cases := map[string]string{
		"runtime":                  "IDEA_LOOP_RUNTIME",
		"dispatch.cap.triage":      "IDEA_LOOP_DISPATCH_CAP_TRIAGE",
		"dispatch.cap.in-design":   "IDEA_LOOP_DISPATCH_CAP_IN_DESIGN",
		"dispatch.cap.in-progress": "IDEA_LOOP_DISPATCH_CAP_IN_PROGRESS",
		"dispatch.cap.in-review":   "IDEA_LOOP_DISPATCH_CAP_IN_REVIEW",
		"dispatch.periods":         "IDEA_LOOP_DISPATCH_PERIODS",
		"dispatch.skip":            "IDEA_LOOP_DISPATCH_SKIP",
		"orca.status.blocked":      "IDEA_LOOP_ORCA_STATUS_BLOCKED",
		"orca.status.in-design":    "IDEA_LOOP_ORCA_STATUS_IN_DESIGN",
		"orca.status.todo":         "IDEA_LOOP_ORCA_STATUS_TODO",
		"orca.watch-pr.bot":        "IDEA_LOOP_ORCA_WATCH_PR_BOT",
		"tier.t1":                  "IDEA_LOOP_TIER_T1",
		"tier.t2":                  "IDEA_LOOP_TIER_T2",
		"tier.t3":                  "IDEA_LOOP_TIER_T3",
		"tier.t4":                  "IDEA_LOOP_TIER_T4",
	}
	for key, want := range cases {
		if got := env.EnvVarName(key); got != want {
			t.Errorf("EnvVarName(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestValidateCapKeys(t *testing.T) {
	rt := fakeRT([]string{"orca"}, "")
	for _, key := range []string{"dispatch.cap.triage", "dispatch.cap.in-design", "dispatch.cap.in-progress", "dispatch.cap.in-review"} {
		v, disp, err := env.Validate(key, "10", rt)
		if err != nil || v != 10 || disp != "10" {
			t.Errorf("%s=10: got (%#v, %q, %v)", key, v, disp, err)
		}
		v, disp, err = env.Validate(key, "不设", rt)
		if err != nil || v != "不设" || disp != "不设" {
			t.Errorf("%s=不设: got (%#v, %q, %v)", key, v, disp, err)
		}
		for _, bad := range []string{"0", "-1", "三个", "1.5", ""} {
			if _, _, err := env.Validate(key, bad, rt); err == nil {
				t.Errorf("%s=%q: want error, got nil", key, bad)
			}
		}
	}
}

func TestValidateUnknownKeyListsKnownKeys(t *testing.T) {
	_, _, err := env.Validate("dispatch.foo", "1", fakeRT(nil, ""))
	if err == nil {
		t.Fatal("expected error for unknown key")
	}
	for _, k := range []string{"dispatch.cap.triage", "dispatch.periods", "dispatch.skip", "runtime"} {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("error %q does not list known key %q", err.Error(), k)
		}
	}
}

func TestValidateRuntime(t *testing.T) {
	rt := fakeRT([]string{"claude-desktop", "orca"}, "")
	v, disp, err := env.Validate("runtime", "orca", rt)
	if err != nil || v != "orca" || disp != "orca" {
		t.Fatalf("got (%#v, %q, %v)", v, disp, err)
	}
	_, _, err = env.Validate("runtime", "nope", rt)
	if err == nil || !strings.Contains(err.Error(), "claude-desktop") || !strings.Contains(err.Error(), "orca") {
		t.Fatalf("want error listing known runtimes, got %v", err)
	}
	_, _, err = env.Validate("runtime", "orca", fakeRT(nil, ""))
	if err == nil {
		t.Fatal("expected error when no runtime descriptions exist")
	}
}

func TestValidatePeriodsAndOverlap(t *testing.T) {
	rt := fakeRT(nil, "")
	valid := []struct {
		in   string
		want string
	}{
		{"09:00–19:00 triage,in-design 3; 22:00–08:00 todo 1", "09:00–19:00 triage,in-design 3; 22:00–08:00 todo 1"},
		{"9:00-19:00 triage 2; 19:00-22:00 in-design 1; 22:00-09:00 todo 1", "09:00–19:00 triage 2; 19:00–22:00 in-design 1; 22:00–09:00 todo 1"},
	}
	for _, tc := range valid {
		v, disp, err := env.Validate("dispatch.periods", tc.in, rt)
		if err != nil || v != tc.want || disp != tc.want {
			t.Errorf("periods %q: got (%#v, %q, %v), want %q", tc.in, v, disp, err, tc.want)
		}
	}

	overlaps := []struct {
		in   string
		seg1 string
		seg2 string
	}{
		{"08:00–16:30 triage,in-design 2; 07:00–09:00 todo 1", "08:00–16:30", "07:00–09:00"},
		{"22:00–08:00 todo 1; 07:30–12:00 triage 2", "22:00–08:00", "07:30–12:00"},
		{"23:00–02:00 todo 1; 01:00–03:00 triage 1", "23:00–02:00", "01:00–03:00"},
	}
	for _, tc := range overlaps {
		_, _, err := env.Validate("dispatch.periods", tc.in, rt)
		if err == nil {
			t.Errorf("expected overlap error for %q", tc.in)
			continue
		}
		if !strings.Contains(err.Error(), tc.seg1) || !strings.Contains(err.Error(), tc.seg2) {
			t.Errorf("overlap error %q should name both %q and %q", err.Error(), tc.seg1, tc.seg2)
		}
	}

	bad := []string{
		"",
		"09:00–09:00 triage 1",
		"25:00–10:00 triage 1",
		"09:00–19:00 unknown 1",
		"09:00–19:00 triage,triage 1",
		"09:00–19:00 triage 0",
		"09:00–19:00 triage",
	}
	for _, b := range bad {
		if _, _, err := env.Validate("dispatch.periods", b, rt); err == nil {
			t.Errorf("expected error for malformed periods %q", b)
		}
	}
}

func TestValidateSkip(t *testing.T) {
	rt := fakeRT(nil, "")
	v, disp, err := env.Validate("dispatch.skip", "", rt)
	if err != nil || v != "" || disp != "" {
		t.Fatalf("empty skip: (%#v, %q, %v)", v, disp, err)
	}
	v, disp, err = env.Validate("dispatch.skip", "foo, bar", rt)
	if err != nil || v != "foo,bar" || disp != "foo,bar" {
		t.Fatalf("skip: (%#v, %q, %v)", v, disp, err)
	}
	if _, _, err := env.Validate("dispatch.skip", "../evil", rt); err == nil {
		t.Fatal("expected error for unsafe project name")
	}
}

func TestValidateOrcaStatusInDesign(t *testing.T) {
	rt := fakeRT(nil, "")
	for _, good := range []string{"status-7", "status-9", "  status-12  ", "custom_col.1"} {
		v, disp, err := env.Validate("orca.status.in-design", good, rt)
		want := strings.TrimSpace(good)
		if err != nil || v != want || disp != want {
			t.Errorf("orca.status.in-design=%q: got (%#v, %q, %v), want %q", good, v, disp, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "-status", "status 7", "`status-7`", "a/b"} {
		if _, _, err := env.Validate("orca.status.in-design", bad, rt); err == nil {
			t.Errorf("orca.status.in-design=%q: want error, got nil", bad)
		}
	}
}

func TestValidateOrcaStatusBlockedAndResolve(t *testing.T) {
	rt := fakeRT(nil, "")
	for _, good := range []string{"status-6", "status-99", "  status-12  ", "custom_col.1"} {
		v, disp, err := env.Validate(env.KeyOrcaStatusBlocked, good, rt)
		want := strings.TrimSpace(good)
		if err != nil || v != want || disp != want {
			t.Errorf("orca.status.blocked=%q: got (%#v, %q, %v), want %q", good, v, disp, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "-status", "status 6", "`status-6`", "a/b"} {
		if _, _, err := env.Validate(env.KeyOrcaStatusBlocked, bad, rt); err == nil {
			t.Errorf("orca.status.blocked=%q: want error, got nil", bad)
		}
	}

	homeDir := t.TempDir()
	envMap := func(m map[string]string) env.Lookup { return func(k string) string { return m[k] } }
	res, err := env.Resolve(env.KeyOrcaStatusBlocked, env.ResolveOptions{HomeDir: homeDir, Lookup: envMap(nil), Runtime: rt})
	if err != nil || res.Value != "status-6" || res.Source != env.SourceDefault {
		t.Fatalf("default orca.status.blocked: %+v %v", res, err)
	}
	if err := env.WriteFile(homeDir, map[string]any{env.KeyOrcaStatusBlocked: "status-99"}); err != nil {
		t.Fatal(err)
	}
	res, err = env.Resolve(env.KeyOrcaStatusBlocked, env.ResolveOptions{HomeDir: homeDir, Lookup: envMap(nil), Runtime: rt})
	if err != nil || res.Value != "status-99" || res.Source != env.SourceConfig {
		t.Fatalf("config orca.status.blocked: %+v %v", res, err)
	}
	res, err = env.Resolve(env.KeyOrcaStatusBlocked, env.ResolveOptions{
		HomeDir: homeDir,
		Lookup:  envMap(map[string]string{"IDEA_LOOP_ORCA_STATUS_BLOCKED": "status-42"}),
		Runtime: rt,
	})
	if err != nil || res.Value != "status-42" || res.Source != env.SourceEnv {
		t.Fatalf("env orca.status.blocked: %+v %v", res, err)
	}
}

func TestReadWriteFileAndCorruptionErrorsNameKey(t *testing.T) {
	homeDir := t.TempDir()
	rt := fakeRT([]string{"claude-desktop", "orca"}, "")

	m, err := env.ReadFile(homeDir, rt)
	if err != nil || len(m) != 0 {
		t.Fatalf("missing file: (%v, %v)", m, err)
	}

	err = env.WriteFile(homeDir, map[string]any{
		"runtime":                  "orca",
		"dispatch.cap.triage":      10,
		"dispatch.cap.in-progress": "不设",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(homeDir, env.FileName))
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := "{\n  \"dispatch.cap.in-progress\": \"不设\",\n  \"dispatch.cap.triage\": 10,\n  \"runtime\": \"orca\"\n}\n"
	if string(raw) != wantJSON {
		t.Fatalf("env.json:\ngot:\n%s\nwant:\n%s", string(raw), wantJSON)
	}

	got, err := env.ReadFile(homeDir, rt)
	if err != nil || got["dispatch.cap.triage"] != 10 || got["dispatch.cap.in-progress"] != "不设" || got["runtime"] != "orca" {
		t.Fatalf("ReadFile: (%#v, %v)", got, err)
	}

	corrupt := []struct {
		body    string
		wantKey string
	}{
		{`{"dispatch.cap.triage": 0}`, "dispatch.cap.triage"},
		{`{"dispatch.cap.triage": "三个"}`, "dispatch.cap.triage"},
		{`{"dispatch.cap.triage": 1.5}`, "dispatch.cap.triage"},
		{`{"dispatch.cap.triage": true}`, "dispatch.cap.triage"},
		{`{"dispatch.periods": "08:00–16:30 triage 2; 07:00–09:00 todo 1"}`, "dispatch.periods"},
		{`{"runtime": "nope"}`, "runtime"},
		{`{"runtime": 123}`, "runtime"},
		{`{"orca.status.blocked": 6}`, "orca.status.blocked"},
		{`{"orca.status.blocked": ""}`, "orca.status.blocked"},
		{`{"orca.status.in-design": 7}`, "orca.status.in-design"},
		{`{"orca.status.in-design": ""}`, "orca.status.in-design"},
		{`{"orca.watch-pr.bot": 123}`, "orca.watch-pr.bot"},
		{`{"orca.watch-pr.bot": "   "}`, "orca.watch-pr.bot"},
		{`{"tier.t2": 123}`, "tier.t2"},
		{`{"tier.t2": "badprovider:model"}`, "tier.t2"},
		{`{"dispatch.foo": 1}`, "dispatch.foo"},
	}
	for _, tc := range corrupt {
		if err := os.WriteFile(filepath.Join(homeDir, env.FileName), []byte(tc.body), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := env.ReadFile(homeDir, rt)
		if err == nil || !strings.Contains(err.Error(), tc.wantKey) {
			t.Errorf("corrupt %s: want error naming %q, got %v", tc.body, tc.wantKey, err)
		}
	}

	if err := os.WriteFile(filepath.Join(homeDir, env.FileName), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := env.ReadFile(homeDir, rt); err == nil {
		t.Fatal("expected error for broken JSON")
	}
}

func TestResolveFiveLayersPrecedence(t *testing.T) {
	homeDir := t.TempDir()
	rtNoMarker := fakeRT([]string{"claude-desktop", "orca", "codex"}, "")
	rtMarker := fakeRT([]string{"claude-desktop", "orca", "codex"}, "orca")
	envMap := func(m map[string]string) env.Lookup { return func(k string) string { return m[k] } }

	res, err := env.Resolve("dispatch.cap.triage", env.ResolveOptions{HomeDir: homeDir, Lookup: envMap(nil), Runtime: rtNoMarker})
	if err != nil || res.Value != "6" || res.Source != env.SourceDefault {
		t.Fatalf("default cap: %+v %v", res, err)
	}
	res, err = env.Resolve("runtime", env.ResolveOptions{HomeDir: homeDir, Lookup: envMap(nil), Runtime: rtNoMarker})
	if err != nil || res.Value != "" || res.Source != env.SourceDefault || res.HasValue {
		t.Fatalf("unset runtime: %+v %v", res, err)
	}

	if err := env.WriteFile(homeDir, map[string]any{"runtime": "claude-desktop", "dispatch.cap.triage": 10}); err != nil {
		t.Fatal(err)
	}
	res, err = env.Resolve("runtime", env.ResolveOptions{HomeDir: homeDir, Lookup: envMap(nil), Runtime: rtNoMarker})
	if err != nil || res.Value != "claude-desktop" || res.Source != env.SourceConfig || !res.HasValue {
		t.Fatalf("config runtime: %+v %v", res, err)
	}

	res, err = env.Resolve("runtime", env.ResolveOptions{HomeDir: homeDir, Lookup: envMap(nil), Runtime: rtMarker})
	if err != nil || res.Value != "orca" || res.Source != env.SourceMarker || !res.HasConfig || res.ConfigValue != "claude-desktop" {
		t.Fatalf("marker runtime: %+v %v", res, err)
	}

	res, err = env.Resolve("runtime", env.ResolveOptions{
		HomeDir: homeDir,
		Lookup:  envMap(map[string]string{"IDEA_LOOP_RUNTIME": "codex"}),
		Runtime: rtMarker,
	})
	if err != nil || res.Value != "codex" || res.Source != env.SourceEnv {
		t.Fatalf("env runtime: %+v %v", res, err)
	}

	flagVal := "claude-desktop"
	res, err = env.Resolve("runtime", env.ResolveOptions{
		HomeDir:      homeDir,
		Lookup:       envMap(map[string]string{"IDEA_LOOP_RUNTIME": "codex"}),
		Runtime:      rtMarker,
		FlagOverride: &flagVal,
	})
	if err != nil || res.Value != "claude-desktop" || res.Source != env.SourceFlag {
		t.Fatalf("flag runtime: %+v %v", res, err)
	}

	_, err = env.Resolve("dispatch.cap.triage", env.ResolveOptions{
		HomeDir: homeDir,
		Lookup:  envMap(map[string]string{"IDEA_LOOP_DISPATCH_CAP_TRIAGE": "abc"}),
		Runtime: rtNoMarker,
	})
	if err == nil || !strings.Contains(err.Error(), "IDEA_LOOP_DISPATCH_CAP_TRIAGE") {
		t.Fatalf("expected invalid env var error naming variable, got %v", err)
	}
}

func TestResolveEmptyEnvVarPresence(t *testing.T) {
	homeDir := t.TempDir()
	rtMarker := fakeRT([]string{"claude-desktop", "orca"}, "orca")
	lookupMap := func(m map[string]string) env.LookupEnvFunc {
		return func(k string) (string, bool) {
			v, ok := m[k]
			return v, ok
		}
	}

	if err := env.WriteFile(homeDir, map[string]any{
		"dispatch.skip":            "Foo,bar",
		"dispatch.cap.triage":      10,
		"dispatch.cap.in-design":   5,
		"dispatch.cap.in-progress": 2,
		"dispatch.cap.in-review":   3,
		"dispatch.periods":         "08:00–16:00 triage 2",
		"runtime":                  "claude-desktop",
	}); err != nil {
		t.Fatal(err)
	}

	res, err := env.Resolve("dispatch.skip", env.ResolveOptions{
		HomeDir:   homeDir,
		LookupEnv: lookupMap(map[string]string{}),
		Runtime:   rtMarker,
	})
	if err != nil || res.Value != "Foo,bar" || res.Source != env.SourceConfig {
		t.Fatalf("unset dispatch.skip: %+v %v", res, err)
	}

	res, err = env.Resolve("dispatch.skip", env.ResolveOptions{
		HomeDir:   homeDir,
		LookupEnv: lookupMap(map[string]string{"IDEA_LOOP_DISPATCH_SKIP": ""}),
		Runtime:   rtMarker,
	})
	if err != nil || res.Value != "" || !res.HasValue || res.Source != env.SourceEnv || !res.HasConfig || res.ConfigValue != "Foo,bar" {
		t.Fatalf("empty IDEA_LOOP_DISPATCH_SKIP: %+v %v", res, err)
	}

	all, err := env.ResolveAll(env.ResolveOptions{
		HomeDir:   homeDir,
		LookupEnv: lookupMap(map[string]string{"IDEA_LOOP_DISPATCH_SKIP": ""}),
		Runtime:   rtMarker,
	})
	if err != nil {
		t.Fatalf("ResolveAll with empty skip: %v", err)
	}
	foundSkip := false
	for _, item := range all {
		if item.Key == "dispatch.skip" {
			foundSkip = true
			if item.Value != "" || item.Source != env.SourceEnv {
				t.Fatalf("ResolveAll dispatch.skip: %+v", item)
			}
		}
	}
	if !foundSkip {
		t.Fatal("ResolveAll missing dispatch.skip")
	}

	nonEmptyKeys := []string{
		"dispatch.cap.triage",
		"dispatch.cap.in-design",
		"dispatch.cap.in-progress",
		"dispatch.cap.in-review",
		"dispatch.periods",
		"orca.status.blocked",
		"orca.status.in-design",
		"runtime",
	}
	for _, key := range nonEmptyKeys {
		envName := env.EnvVarName(key)
		_, err := env.Resolve(key, env.ResolveOptions{
			HomeDir:   homeDir,
			LookupEnv: lookupMap(map[string]string{envName: ""}),
			Runtime:   rtMarker,
		})
		if err == nil || !strings.Contains(err.Error(), envName) {
			t.Errorf("%s with empty %s: want error naming variable, got %v", key, envName, err)
		}
	}
}

func TestDesignLaunchKeysAndFallback(t *testing.T) {
	rt := env.RuntimeSource{KnownNames: func() []string { return []string{"orca"} }}
	for _, key := range []string{env.KeyDesignAgent, env.KeyDesignModel, env.KeyDesignEffort, env.KeyDesignPartEffort} {
		v, disp, err := env.Validate(key, "", rt)
		if err != nil || v != "" || disp != "" {
			t.Fatalf("%s empty: got (%v, %q, %v)", key, v, disp, err)
		}
		v, disp, err = env.Validate(key, "claude-opus-5-5", rt)
		if err != nil || v != "claude-opus-5-5" || disp != "claude-opus-5-5" {
			t.Fatalf("%s valid: got (%v, %q, %v)", key, v, disp, err)
		}
		if _, _, err := env.Validate(key, "claude opus", rt); err == nil {
			t.Fatalf("%s with space: want error, got nil", key)
		}
	}

	homeDir := t.TempDir()
	if err := env.WriteFile(homeDir, map[string]any{
		env.KeyDesignModel:  "claude-opus-5-5",
		env.KeyDesignEffort: "high",
	}); err != nil {
		t.Fatal(err)
	}
	overall, err := env.ResolveDesignLaunch(env.ResolveOptions{HomeDir: homeDir}, false)
	if err != nil || overall.Agent != "" || overall.Model != "claude-opus-5-5" || overall.Effort != "high" {
		t.Fatalf("overall: %+v %v", overall, err)
	}
	// Part falls back to design.effort when design.part.effort is unset.
	partFallback, err := env.ResolveDesignLaunch(env.ResolveOptions{HomeDir: homeDir}, true)
	if err != nil || partFallback.Effort != "high" {
		t.Fatalf("part fallback: %+v %v", partFallback, err)
	}

	if err := env.WriteFile(homeDir, map[string]any{
		env.KeyDesignModel:      "claude-opus-5-5",
		env.KeyDesignEffort:     "high",
		env.KeyDesignPartEffort: "medium",
	}); err != nil {
		t.Fatal(err)
	}
	partSpecific, err := env.ResolveDesignLaunch(env.ResolveOptions{HomeDir: homeDir}, true)
	if err != nil || partSpecific.Effort != "medium" {
		t.Fatalf("part specific: %+v %v", partSpecific, err)
	}
}

func TestValidateAndParseTierTriples(t *testing.T) {
	rt := fakeRT([]string{"orca"}, "")

	validCases := []struct {
		in       string
		wantStr  string
		wantSpec env.TierSpec
	}{
		{"", "", env.TierSpec{}},
		{"antigravity:gemini-helium-high", "antigravity:gemini-helium-high", env.TierSpec{Provider: "antigravity", Model: "gemini-helium-high"}},
		{"agy:gemini-helium-high:HIGH", "antigravity:gemini-helium-high:high", env.TierSpec{Provider: "antigravity", Model: "gemini-helium-high", Effort: "high"}},
		{"CLAUDE:claude-opus-4-6:Medium", "claude:claude-opus-4-6:medium", env.TierSpec{Provider: "claude", Model: "claude-opus-4-6", Effort: "medium"}},
		{"Codex:gpt-5.4:xhigh", "codex:gpt-5.4:xhigh", env.TierSpec{Provider: "codex", Model: "gpt-5.4", Effort: "xhigh"}},
		{"claude:sonnet:none", "claude:sonnet:none", env.TierSpec{Provider: "claude", Model: "sonnet", Effort: "none"}},
		{"claude:sonnet:low", "claude:sonnet:low", env.TierSpec{Provider: "claude", Model: "sonnet", Effort: "low"}},
		{"claude:sonnet:max", "claude:sonnet:max", env.TierSpec{Provider: "claude", Model: "sonnet", Effort: "max"}},
	}
	for _, key := range []string{env.KeyTierT1, env.KeyTierT2, env.KeyTierT3, env.KeyTierT4} {
		for _, tc := range validCases {
			v, disp, err := env.Validate(key, tc.in, rt)
			if err != nil || v != tc.wantStr || disp != tc.wantStr {
				t.Errorf("Validate(%s, %q) = (%#v, %q, %v), want %q", key, tc.in, v, disp, err, tc.wantStr)
			}
		}
	}
	for _, tc := range validCases {
		spec, norm, err := env.ParseTier(tc.in)
		if err != nil || spec != tc.wantSpec || norm != tc.wantStr || spec.String() != tc.wantStr {
			t.Errorf("ParseTier(%q) = (%+v, %q, %v), want (%+v, %q)", tc.in, spec, norm, err, tc.wantSpec, tc.wantStr)
		}
		if spec.IsEmpty() != (tc.wantStr == "") {
			t.Errorf("ParseTier(%q).IsEmpty() = %v, want %v", tc.in, spec.IsEmpty(), tc.wantStr == "")
		}
	}

	invalidCases := []struct {
		in      string
		wantMsg string
	}{
		{"   ", "空白"},
		{" claude:sonnet", "空白"},
		{"claude:sonnet ", "空白"},
		{"claude:son net", "空白"},
		{"claude:sonnet:high\n", "空白"},
		{"claude", "provider:model"},
		{"claude:sonnet:high:extra", "provider:model"},
		{"badprovider:x:high", "provider"},
		{":sonnet", "provider"},
		{"claude:", "model"},
		{"claude::high", "model"},
		{"claude:sonnet:", "effort"},
		{"claude:sonnet:ultra", "effort"},
	}
	for _, tc := range invalidCases {
		if _, _, err := env.Validate(env.KeyTierT2, tc.in, rt); err == nil {
			t.Errorf("Validate(tier.t2, %q): want error, got nil", tc.in)
		} else if !strings.Contains(err.Error(), tc.wantMsg) {
			t.Errorf("Validate(tier.t2, %q): error %q missing %q", tc.in, err.Error(), tc.wantMsg)
		}
	}
}

func TestResolveTierAndKeyLookup(t *testing.T) {
	keys := env.KeyNames()
	for i := 1; i < len(keys); i++ {
		if keys[i-1] >= keys[i] {
			t.Fatalf("KeyNames not strictly sorted: %v", keys)
		}
	}

	if k, err := env.TierKey("T2"); err != nil || k != env.KeyTierT2 {
		t.Fatalf("TierKey(T2) = (%q, %v), want (%q, nil)", k, err, env.KeyTierT2)
	}
	for _, bad := range []string{"", "t0", "t5", "tier.t1", "high"} {
		if _, err := env.TierKey(bad); err == nil {
			t.Errorf("TierKey(%q): want error, got nil", bad)
		}
	}

	homeDir := t.TempDir()
	lookupMap := func(m map[string]string) env.LookupEnvFunc {
		return func(k string) (string, bool) {
			v, ok := m[k]
			return v, ok
		}
	}

	res, err := env.ResolveTier("t2", env.ResolveOptions{HomeDir: homeDir, LookupEnv: lookupMap(nil)})
	if err != nil || res.Tier != "t2" || res.Key != env.KeyTierT2 || !res.Spec.IsEmpty() || res.Raw != "" || res.Source != env.SourceDefault {
		t.Fatalf("default ResolveTier(t2): %+v %v", res, err)
	}

	if err := env.WriteFile(homeDir, map[string]any{env.KeyTierT2: "agy:gemini-helium-high:HIGH"}); err != nil {
		t.Fatal(err)
	}
	res, err = env.ResolveTier("t2", env.ResolveOptions{HomeDir: homeDir, LookupEnv: lookupMap(nil)})
	wantSpec := env.TierSpec{Provider: "antigravity", Model: "gemini-helium-high", Effort: "high"}
	if err != nil || res.Spec != wantSpec || res.Raw != "antigravity:gemini-helium-high:high" || res.Source != env.SourceConfig || !res.HasConfig {
		t.Fatalf("config ResolveTier(t2): %+v %v", res, err)
	}

	res, err = env.ResolveTier("T2", env.ResolveOptions{
		HomeDir:   homeDir,
		LookupEnv: lookupMap(map[string]string{"IDEA_LOOP_TIER_T2": "claude:sonnet:medium"}),
	})
	wantEnvSpec := env.TierSpec{Provider: "claude", Model: "sonnet", Effort: "medium"}
	if err != nil || res.Tier != "t2" || res.Spec != wantEnvSpec || res.Raw != "claude:sonnet:medium" || res.Source != env.SourceEnv || res.ConfigValue != "antigravity:gemini-helium-high:high" {
		t.Fatalf("env ResolveTier(t2): %+v %v", res, err)
	}

	res, err = env.ResolveTier("t2", env.ResolveOptions{
		HomeDir:   homeDir,
		LookupEnv: lookupMap(map[string]string{"IDEA_LOOP_TIER_T2": ""}),
	})
	if err != nil || !res.Spec.IsEmpty() || res.Raw != "" || res.Source != env.SourceEnv {
		t.Fatalf("empty env ResolveTier(t2): %+v %v", res, err)
	}

	_, err = env.ResolveTier("t2", env.ResolveOptions{
		HomeDir:   homeDir,
		LookupEnv: lookupMap(map[string]string{"IDEA_LOOP_TIER_T2": "bad:model:nope"}),
	})
	if err == nil || !strings.Contains(err.Error(), "IDEA_LOOP_TIER_T2") {
		t.Fatalf("invalid env ResolveTier(t2): want error naming IDEA_LOOP_TIER_T2, got %v", err)
	}
}

func TestTodoStatusIsOptionalAndResolvesFromDefault(t *testing.T) {
	rt := fakeRT(nil, "")
	for _, good := range []string{"", "status-8", "Todo_2.x"} {
		v, display, err := env.Validate("orca.status.todo", good, rt)
		if err != nil || v != good || display != good {
			t.Fatalf("%q: %v %q %v", good, v, display, err)
		}
	}
	for _, bad := range []string{"-bad", "a/b", "a b"} {
		if _, _, err := env.Validate("orca.status.todo", bad, rt); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	res, err := env.Resolve("orca.status.todo", env.ResolveOptions{HomeDir: t.TempDir(), Lookup: func(string) string { return "" }, Runtime: rt})
	if err != nil || res.Value != "" || res.Source != env.SourceDefault {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestTodoStatusCanBeConfiguredAndCleared(t *testing.T) {
	dir := t.TempDir()
	for _, value := range []string{"status-8", ""} {
		cmd := env.Command(env.Deps{HomeDir: func() string { return dir }, Env: func(string) string { return "" }, Stdout: &strings.Builder{}})
		cmd.SetArgs([]string{"set", "orca.status.todo", value})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		result, err := env.Resolve("orca.status.todo", env.ResolveOptions{HomeDir: dir, Lookup: func(string) string { return "" }})
		if err != nil || result.Value != value || result.Source != env.SourceConfig {
			t.Fatalf("%+v %v", result, err)
		}
	}
}

func TestValidateOrcaWatchPRBotAndResolve(t *testing.T) {
	rt := fakeRT(nil, "")
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"", ""},
		{"My Bot", "My Bot"},
		{"  My Bot  ", "My Bot"},
		{"Review-Bot_1.0", "Review-Bot_1.0"},
	} {
		v, disp, err := env.Validate("orca.watch-pr.bot", tc.in, rt)
		if err != nil || v != tc.want || disp != tc.want {
			t.Errorf("orca.watch-pr.bot=%q: got (%#v, %q, %v), want %q", tc.in, v, disp, err, tc.want)
		}
	}
	for _, bad := range []string{" ", "   ", "\t", "\n", " \t\r\n "} {
		if _, _, err := env.Validate("orca.watch-pr.bot", bad, rt); err == nil {
			t.Errorf("orca.watch-pr.bot=%q: want error for whitespace-only value, got nil", bad)
		}
	}

	homeDir := t.TempDir()
	lookupMap := func(m map[string]string) env.LookupEnvFunc {
		return func(k string) (string, bool) {
			v, ok := m[k]
			return v, ok
		}
	}

	res, err := env.Resolve("orca.watch-pr.bot", env.ResolveOptions{HomeDir: homeDir, LookupEnv: lookupMap(nil), Runtime: rt})
	if err != nil || res.Value != "" || !res.HasValue || res.Source != env.SourceDefault {
		t.Fatalf("default orca.watch-pr.bot: %+v %v", res, err)
	}
	if err := env.WriteFile(homeDir, map[string]any{"orca.watch-pr.bot": "My Bot"}); err != nil {
		t.Fatal(err)
	}
	res, err = env.Resolve("orca.watch-pr.bot", env.ResolveOptions{HomeDir: homeDir, LookupEnv: lookupMap(nil), Runtime: rt})
	if err != nil || res.Value != "My Bot" || res.Source != env.SourceConfig {
		t.Fatalf("config orca.watch-pr.bot: %+v %v", res, err)
	}
	res, err = env.Resolve("orca.watch-pr.bot", env.ResolveOptions{
		HomeDir:   homeDir,
		LookupEnv: lookupMap(map[string]string{"IDEA_LOOP_ORCA_WATCH_PR_BOT": ""}),
		Runtime:   rt,
	})
	if err != nil || res.Value != "" || !res.HasValue || res.Source != env.SourceEnv {
		t.Fatalf("empty env override orca.watch-pr.bot: %+v %v", res, err)
	}
	_, err = env.Resolve("orca.watch-pr.bot", env.ResolveOptions{
		HomeDir:   homeDir,
		LookupEnv: lookupMap(map[string]string{"IDEA_LOOP_ORCA_WATCH_PR_BOT": "   "}),
		Runtime:   rt,
	})
	if err == nil || !strings.Contains(err.Error(), "IDEA_LOOP_ORCA_WATCH_PR_BOT") {
		t.Fatalf("whitespace env override should fail naming IDEA_LOOP_ORCA_WATCH_PR_BOT, got %v", err)
	}
}
