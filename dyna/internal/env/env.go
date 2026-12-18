// Package env stores device-level configurable settings in <home>/env.json, validates values against a
// closed set of keys, and resolves effective values in five layers:
// command-line flag > environment variable IDEA_LOOP_<KEY> > marker (runtime only) > env.json > default.
package env

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// FileName is the settings file in home's root directory.
const FileName = "env.json"

// Source labels for where an effective value came from.
const (
	SourceFlag    = "命令行"
	SourceEnv     = "环境变量"
	SourceMarker  = "标记"
	SourceConfig  = "配置"
	SourceDefault = "默认"
)

// Lookup reads an environment variable. Matches home.Env's underlying signature.
type Lookup func(string) string

// LookupEnvFunc reads an environment variable and reports whether it was set.
type LookupEnvFunc func(string) (string, bool)

// RuntimeSource supplies runtime description knowledge without importing internal/runtime.
type RuntimeSource struct {
	KnownNames  func() []string
	MatchMarker func() (name string, notes []string, ok bool)
}

// Period is one dispatch window parsed from dispatch.periods.
type Period struct {
	Start    string   `json:"start"`
	End      string   `json:"end"`
	Dispatch []string `json:"dispatch"`
	PerRound int      `json:"perRound"`
}

// KeyKind classifies a key's value type and validation rule.
type KeyKind string

const (
	KindRuntime  KeyKind = "runtime"
	KindCap      KeyKind = "cap"
	KindPeriods  KeyKind = "periods"
	KindSkip     KeyKind = "skip"
	KindStatusID KeyKind = "status-id"
	KindOptToken KeyKind = "opt-token"
)

const (
	// KeyDesignAgent is the dyna env key for the optional agent override used by design sessions.
	KeyDesignAgent = "design.agent"
	// KeyDesignModel is the dyna env key for the optional model override used by design sessions.
	KeyDesignModel = "design.model"
	// KeyDesignEffort is the dyna env key for the optional reasoning effort used by overall design sessions.
	KeyDesignEffort = "design.effort"
	// KeyDesignPartEffort is the dyna env key for the optional reasoning effort used by part polish child sessions.
	KeyDesignPartEffort = "design.part.effort"
	// KeyOrcaStatusBlocked is the dyna env key for Orca's custom blocked board column id.
	KeyOrcaStatusBlocked = "orca.status.blocked"
	// DefaultOrcaStatusBlocked is the default board column id for blocked in Orca.
	DefaultOrcaStatusBlocked = "status-6"
	// KeyOrcaStatusInDesign is the dyna env key for Orca's custom in-design board column id.
	KeyOrcaStatusInDesign = "orca.status.in-design"
	// DefaultOrcaStatusInDesign is the default board column id for in-design in Orca.
	DefaultOrcaStatusInDesign = "status-7"
)

// KeySpec describes one key in the closed set.
type KeySpec struct {
	Name       string
	Kind       KeyKind
	EnvVar     string
	Default    string
	HasDefault bool
	HasMarker  bool
}

var (
	// Dispatches are the valid states in dispatch.periods.
	Dispatches = []string{"triage", "in-design", "todo"}

	envVarReplacer = strings.NewReplacer(".", "_", "-", "_")

	closedKeys = []KeySpec{
		{Name: KeyDesignAgent, Kind: KindOptToken, EnvVar: EnvVarName(KeyDesignAgent), Default: "", HasDefault: true},
		{Name: KeyDesignEffort, Kind: KindOptToken, EnvVar: EnvVarName(KeyDesignEffort), Default: "", HasDefault: true},
		{Name: KeyDesignModel, Kind: KindOptToken, EnvVar: EnvVarName(KeyDesignModel), Default: "", HasDefault: true},
		{Name: KeyDesignPartEffort, Kind: KindOptToken, EnvVar: EnvVarName(KeyDesignPartEffort), Default: "", HasDefault: true},
		{Name: "dispatch.cap.in-design", Kind: KindCap, EnvVar: EnvVarName("dispatch.cap.in-design"), Default: "4", HasDefault: true},
		{Name: "dispatch.cap.in-progress", Kind: KindCap, EnvVar: EnvVarName("dispatch.cap.in-progress"), Default: "不设", HasDefault: true},
		{Name: "dispatch.cap.in-review", Kind: KindCap, EnvVar: EnvVarName("dispatch.cap.in-review"), Default: "不设", HasDefault: true},
		{Name: "dispatch.cap.triage", Kind: KindCap, EnvVar: EnvVarName("dispatch.cap.triage"), Default: "6", HasDefault: true},
		{Name: "dispatch.periods", Kind: KindPeriods, EnvVar: EnvVarName("dispatch.periods"), Default: "09:00–19:00 triage,in-design 3; 22:00–08:00 todo 1", HasDefault: true},
		{Name: "dispatch.skip", Kind: KindSkip, EnvVar: EnvVarName("dispatch.skip"), Default: "", HasDefault: true},
		{Name: KeyOrcaStatusBlocked, Kind: KindStatusID, EnvVar: EnvVarName(KeyOrcaStatusBlocked), Default: DefaultOrcaStatusBlocked, HasDefault: true},
		{Name: KeyOrcaStatusInDesign, Kind: KindStatusID, EnvVar: EnvVarName(KeyOrcaStatusInDesign), Default: DefaultOrcaStatusInDesign, HasDefault: true},
		{Name: "runtime", Kind: KindRuntime, EnvVar: EnvVarName("runtime"), HasDefault: false, HasMarker: true},
	}

	keyIndex = func() map[string]KeySpec {
		m := make(map[string]KeySpec, len(closedKeys))
		for _, k := range closedKeys {
			m[k.Name] = k
		}
		return m
	}()

	clockRe    = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)
	rangeRe    = regexp.MustCompile(`\s*[–—-]\s*`)
	posIntRe   = regexp.MustCompile(`^\d+$`)
	namesRe    = regexp.MustCompile(`[,，、]`)
	semiRe     = regexp.MustCompile(`[;；]`)
	unsafeRe   = regexp.MustCompile(`[/\\]|^\.\.?$`)
	statusIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// EnvVarName converts a dotted key to IDEA_LOOP_<UPPER_UNDERSCORE>.
func EnvVarName(key string) string {
	return "IDEA_LOOP_" + strings.ToUpper(envVarReplacer.Replace(key))
}

// Keys returns the closed set of keys in alphabetical order.
func Keys() []KeySpec {
	out := make([]KeySpec, len(closedKeys))
	copy(out, closedKeys)
	return out
}

// KeyNames returns the names of all keys in alphabetical order.
func KeyNames() []string {
	out := make([]string, len(closedKeys))
	for i, k := range closedKeys {
		out[i] = k.Name
	}
	return out
}

// LookupKey finds a key in the closed set.
func LookupKey(key string) (KeySpec, bool) {
	spec, ok := keyIndex[key]
	return spec, ok
}

func unknownKeyErr(key string) error {
	return fmt.Errorf("不认识的键「%s」；认得的键：%s", key, strings.Join(KeyNames(), ", "))
}

// Validate checks raw against key's type and rules, returning the typed value for env.json and its display text.
func Validate(key, raw string, rt RuntimeSource) (any, string, error) {
	spec, ok := LookupKey(key)
	if !ok {
		return nil, "", unknownKeyErr(key)
	}
	switch spec.Kind {
	case KindCap:
		n, disp, err := ParseCap(raw)
		if err != nil {
			return nil, "", err
		}
		if n == nil {
			return "不设", disp, nil
		}
		return *n, disp, nil
	case KindPeriods:
		_, disp, err := ParsePeriods(raw)
		if err != nil {
			return nil, "", err
		}
		return disp, disp, nil
	case KindSkip:
		_, disp, err := ParseSkip(raw)
		if err != nil {
			return nil, "", err
		}
		return disp, disp, nil
	case KindStatusID:
		s := strings.TrimSpace(raw)
		if s == "" {
			return nil, "", fmt.Errorf("看板状态 id 不能为空")
		}
		if !statusIDRe.MatchString(s) {
			return nil, "", fmt.Errorf("看板状态 id「%s」不合法：只允许字母、数字和 . _ -，且不能以符号开头", raw)
		}
		return s, s, nil
	case KindOptToken:
		s := strings.TrimSpace(raw)
		if strings.ContainsAny(s, " \t\r\n") {
			return nil, "", fmt.Errorf("「%s」不能包含空白字符", raw)
		}
		return s, s, nil
	case KindRuntime:
		name := strings.TrimSpace(raw)
		if name == "" {
			return nil, "", fmt.Errorf("运行环境名不能为空")
		}
		if rt.KnownNames == nil {
			return name, name, nil
		}
		known := rt.KnownNames()
		if len(known) == 0 {
			return nil, "", fmt.Errorf("不认识的运行环境「%s」：当前没有任何运行环境说明；跑 `/idea-loop:setup`", name)
		}
		for _, k := range known {
			if k == name {
				return name, name, nil
			}
		}
		sorted := append([]string{}, known...)
		sort.Strings(sorted)
		return nil, "", fmt.Errorf("不认识的运行环境「%s」；认识的：%s", name, strings.Join(sorted, ", "))
	default:
		return nil, "", unknownKeyErr(key)
	}
}

// ParseCap parses a positive integer or 「不设」.
func ParseCap(raw string) (*int, string, error) {
	s := strings.TrimSpace(raw)
	if s == "不设" {
		return nil, "不设", nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || !posIntRe.MatchString(s) || n < 1 {
		return nil, "", fmt.Errorf("要写正整数（大于 0）或「不设」，不能是「%s」", raw)
	}
	return &n, strconv.Itoa(n), nil
}

// ParsePeriods parses semicolon-separated dispatch periods and rejects any overlapping minute.
func ParsePeriods(raw string) ([]Period, string, error) {
	const formatHint = "每段写成「开始–结束 派什么 每轮最多新开」（三项用空格分开），多段用 ; 分开，例如 09:00–19:00 triage,in-design 3; 22:00–08:00 todo 1"
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, "", fmt.Errorf("时段不能为空：%s", formatHint)
	}
	parts := semiRe.Split(s, -1)
	var out []Period
	var owner [24 * 60]int
	for idx, seg := range parts {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			return nil, "", fmt.Errorf("第 %d 段为空：%s", idx+1, formatHint)
		}
		fields := strings.Fields(seg)
		if len(fields) != 3 {
			return nil, "", fmt.Errorf("「%s」格式不对：%s", seg, formatHint)
		}
		ends := rangeRe.Split(fields[0], -1)
		if len(ends) != 2 {
			return nil, "", fmt.Errorf("「%s」要写成 开始–结束，例如 09:00–19:00", fields[0])
		}
		from, ok1 := minutesOf(ends[0])
		to, ok2 := minutesOf(ends[1])
		if !ok1 || !ok2 {
			return nil, "", fmt.Errorf("「%s」里有不是时刻的（要 HH:MM，00:00 到 23:59）", fields[0])
		}
		if from == to {
			return nil, "", fmt.Errorf("「%s」开始和结束是同一时刻", fields[0])
		}
		what, err := parseDispatchList(fields[1])
		if err != nil {
			return nil, "", err
		}
		n, err := strconv.Atoi(fields[2])
		if err != nil || !posIntRe.MatchString(fields[2]) || n < 1 {
			return nil, "", fmt.Errorf("每轮最多新开要写正整数（大于 0），不是「%s」", fields[2])
		}
		p := Period{Start: clock(from), End: clock(to), Dispatch: what, PerRound: n}

		mark := func(lo, hi int) error {
			for m := lo; m < hi; m++ {
				if prev := owner[m]; prev != 0 {
					other := out[prev-1]
					return fmt.Errorf("时段重叠：「%s–%s」和「%s–%s」在 %s 重叠", other.Start, other.End, p.Start, p.End, clock(m))
				}
				owner[m] = idx + 1
			}
			return nil
		}
		if from < to {
			if err := mark(from, to); err != nil {
				return nil, "", err
			}
		} else {
			if err := mark(from, 24*60); err != nil {
				return nil, "", err
			}
			if err := mark(0, to); err != nil {
				return nil, "", err
			}
		}
		out = append(out, p)
	}
	return out, FormatPeriods(out), nil
}

// FormatPeriods formats periods into canonical semicolon-separated text.
func FormatPeriods(periods []Period) string {
	segs := make([]string, len(periods))
	for i, p := range periods {
		segs[i] = fmt.Sprintf("%s–%s %s %d", p.Start, p.End, strings.Join(p.Dispatch, ","), p.PerRound)
	}
	return strings.Join(segs, "; ")
}

func parseDispatchList(cell string) ([]string, error) {
	how := fmt.Sprintf("写 %s 里的一个或几个，几个用逗号分开", strings.Join(Dispatches, "、"))
	var out []string
	for _, n := range namesRe.Split(cell, -1) {
		n = strings.TrimSpace(n)
		switch {
		case n == "":
			return nil, fmt.Errorf("「%s」里有空的一项，要%s", cell, how)
		case !containsStr(Dispatches, n):
			return nil, fmt.Errorf("「%s」不是状态，要%s", n, how)
		case containsStr(out, n):
			return nil, fmt.Errorf("「%s」写了两次，要%s", n, how)
		}
		out = append(out, n)
	}
	return out, nil
}

// ParseSkip parses comma-separated project names (empty allowed).
func ParseSkip(raw string) ([]string, string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return []string{}, "", nil
	}
	var out []string
	seen := map[string]bool{}
	for _, part := range namesRe.Split(s, -1) {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if unsafeRe.MatchString(name) {
			return nil, "", fmt.Errorf("项目名「%s」不合法：不能含路径分隔符或 . / ..", name)
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out, strings.Join(out, ","), nil
}

func minutesOf(hhmm string) (int, bool) {
	m := clockRe.FindStringSubmatch(hhmm)
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	if h > 23 || mi > 59 {
		return 0, false
	}
	return h*60 + mi, true
}

func clock(min int) string { return fmt.Sprintf("%02d:%02d", min/60, min%60) }

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
