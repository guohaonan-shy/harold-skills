package env

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// FilePath is <homeDir>/env.json.
func FilePath(homeDir string) string {
	return filepath.Join(homeDir, FileName)
}

// ReadFile reads and validates <homeDir>/env.json. A missing file returns an empty map and nil error.
// Any corrupted JSON, unknown key, wrong JSON type, or invalid value returns an error naming the key.
func ReadFile(homeDir string, rt RuntimeSource) (map[string]any, error) {
	path := FilePath(homeDir)
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("读不了 %s：%v", path, err)
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var raw map[string]any
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("%s 格式坏了：%v", path, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("%s 格式坏了：文件末尾有多余内容", path)
	}
	if raw == nil {
		return nil, fmt.Errorf("%s 格式坏了：顶层必须是 JSON 对象", path)
	}

	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make(map[string]any, len(raw))
	for _, k := range keys {
		spec, ok := LookupKey(k)
		if !ok {
			return nil, fmt.Errorf("%s 的键「%s」不合法：%v", path, k, unknownKeyErr(k))
		}
		norm, err := validateJSONValue(spec, raw[k], rt)
		if err != nil {
			return nil, fmt.Errorf("%s 的键「%s」不合法：%v", path, k, err)
		}
		out[k] = norm
	}
	return out, nil
}

func validateJSONValue(spec KeySpec, v any, rt RuntimeSource) (any, error) {
	switch spec.Kind {
	case KindCap:
		switch x := v.(type) {
		case json.Number:
			s := x.String()
			if !posIntRe.MatchString(s) {
				return nil, fmt.Errorf("要写正整数（大于 0）或「不设」，不能是 %s", s)
			}
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("要写正整数（大于 0）或「不设」，不能是 %s", s)
			}
			return n, nil
		case string:
			if x == "不设" {
				return "不设", nil
			}
			return nil, fmt.Errorf("要写正整数（大于 0）或「不设」，不能是「%s」", x)
		default:
			return nil, fmt.Errorf("要写正整数（大于 0）或「不设」，当前类型不对（%v）", v)
		}
	case KindPeriods, KindSkip, KindRuntime, KindStatusID, KindOptToken, KindOptString, KindTier:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("必须是字符串，当前类型不对（%v）", v)
		}
		norm, _, err := Validate(spec.Name, s, rt)
		if err != nil {
			return nil, err
		}
		return norm, nil
	default:
		return nil, unknownKeyErr(spec.Name)
	}
}

// DisplayValue turns a stored or default typed value into its display string.
func DisplayValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case int:
		return strconv.Itoa(x)
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

// WriteFile writes data to <homeDir>/env.json atomically (temp file + rename) with sorted keys.
func WriteFile(homeDir string, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		return fmt.Errorf("编码 %s 失败：%v", FileName, err)
	}

	target := FilePath(homeDir)
	tmp, err := os.CreateTemp(homeDir, "."+FileName+".*.tmp")
	if err != nil {
		return fmt.Errorf("写入 %s 失败：%v", target, err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("写入 %s 失败：%v", target, err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("写入 %s 失败：%v", target, err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		cleanup()
		return fmt.Errorf("写入 %s 失败：%v", target, err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		cleanup()
		return fmt.Errorf("写入 %s 失败：%v", target, err)
	}
	return nil
}

// ResolveOptions carries inputs for five-layer value resolution.
type ResolveOptions struct {
	HomeDir      string
	Lookup       Lookup
	LookupEnv    LookupEnvFunc
	Runtime      RuntimeSource
	FlagOverride *string
	// FileData, when non-nil, avoids re-reading env.json across multiple keys.
	FileData map[string]any
}

// Resolved is the effective value of one key and where it came from.
type Resolved struct {
	Key         string   `json:"key"`
	Value       string   `json:"value"`
	HasValue    bool     `json:"hasValue"`
	Source      string   `json:"source"`
	Default     string   `json:"default"`
	HasDefault  bool     `json:"hasDefault"`
	ConfigValue string   `json:"configValue,omitempty"`
	HasConfig   bool     `json:"hasConfig,omitempty"`
	Notes       []string `json:"notes,omitempty"`
}

// Resolve computes the effective value of key in the five-layer precedence order:
// flag > env var IDEA_LOOP_<KEY> > marker (runtime only) > env.json > default.
func Resolve(key string, opts ResolveOptions) (Resolved, error) {
	spec, ok := LookupKey(key)
	if !ok {
		return Resolved{}, unknownKeyErr(key)
	}
	fileData := opts.FileData
	if fileData == nil && opts.HomeDir != "" {
		var err error
		fileData, err = ReadFile(opts.HomeDir, opts.Runtime)
		if err != nil {
			return Resolved{}, err
		}
	}

	res := Resolved{
		Key:        spec.Name,
		Default:    spec.Default,
		HasDefault: spec.HasDefault,
	}
	if v, ok := fileData[spec.Name]; ok {
		res.HasConfig = true
		res.ConfigValue = DisplayValue(v)
	}

	if opts.FlagOverride != nil {
		_, disp, err := Validate(spec.Name, *opts.FlagOverride, opts.Runtime)
		if err != nil {
			return Resolved{}, fmt.Errorf("命令行参数覆盖 %s=%q 不合法：%v", spec.Name, *opts.FlagOverride, err)
		}
		res.Value = disp
		res.HasValue = true
		res.Source = SourceFlag
		return res, nil
	}

	lookupEnv := opts.LookupEnv
	if lookupEnv == nil && opts.Lookup != nil {
		lookupEnv = func(k string) (string, bool) {
			v := opts.Lookup(k)
			return v, v != ""
		}
	}
	if lookupEnv != nil {
		if envVal, ok := lookupEnv(spec.EnvVar); ok {
			_, disp, err := Validate(spec.Name, envVal, opts.Runtime)
			if err != nil {
				return Resolved{}, fmt.Errorf("环境变量 %s=%q 不合法：%v", spec.EnvVar, envVal, err)
			}
			res.Value = disp
			res.HasValue = true
			res.Source = SourceEnv
			return res, nil
		}
	}

	if spec.HasMarker && opts.Runtime.MatchMarker != nil {
		if name, notes, ok := opts.Runtime.MatchMarker(); ok && strings.TrimSpace(name) != "" {
			res.Value = name
			res.HasValue = true
			res.Source = SourceMarker
			res.Notes = notes
			return res, nil
		}
	}

	if res.HasConfig {
		res.Value = res.ConfigValue
		res.HasValue = true
		res.Source = SourceConfig
		return res, nil
	}

	res.Source = SourceDefault
	if spec.HasDefault {
		res.Value = spec.Default
		res.HasValue = true
	}
	return res, nil
}

// ResolveAll resolves every key in the closed set in alphabetical order.
func ResolveAll(opts ResolveOptions) ([]Resolved, error) {
	if opts.FileData == nil && opts.HomeDir != "" {
		data, err := ReadFile(opts.HomeDir, opts.Runtime)
		if err != nil {
			return nil, err
		}
		opts.FileData = data
	}
	out := make([]Resolved, 0, len(closedKeys))
	for _, spec := range closedKeys {
		r, err := Resolve(spec.Name, opts)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// DesignLaunch holds optional agent/model/effort preferences for launching a design session.
type DesignLaunch struct {
	Agent  string
	Model  string
	Effort string
}

// ResolveDesignLaunch resolves design.agent, design.model, and design.effort (or design.part.effort falling back to
// design.effort when isPart is true) from env.json / environment variables.
func ResolveDesignLaunch(opts ResolveOptions, isPart bool) (DesignLaunch, error) {
	if opts.FileData == nil && opts.HomeDir != "" {
		data, err := ReadFile(opts.HomeDir, opts.Runtime)
		if err != nil {
			return DesignLaunch{}, err
		}
		opts.FileData = data
	}
	get := func(key string) (string, error) {
		r, err := Resolve(key, opts)
		if err != nil {
			return "", err
		}
		return r.Value, nil
	}
	agent, err := get(KeyDesignAgent)
	if err != nil {
		return DesignLaunch{}, err
	}
	model, err := get(KeyDesignModel)
	if err != nil {
		return DesignLaunch{}, err
	}
	var effort string
	if isPart {
		effort, err = get(KeyDesignPartEffort)
		if err != nil {
			return DesignLaunch{}, err
		}
	}
	if effort == "" {
		effort, err = get(KeyDesignEffort)
		if err != nil {
			return DesignLaunch{}, err
		}
	}
	return DesignLaunch{Agent: agent, Model: model, Effort: effort}, nil
}

// ResolvedTier holds the effective parsed triple and provenance for one tier (t1–t4).
type ResolvedTier struct {
	Tier        string   `json:"tier"`
	Key         string   `json:"key"`
	Raw         string   `json:"raw"`
	Spec        TierSpec `json:"spec"`
	Source      string   `json:"source"`
	ConfigValue string   `json:"configValue,omitempty"`
	HasConfig   bool     `json:"hasConfig,omitempty"`
}

// ResolveTier resolves tier (t1–t4) through the standard precedence layers and parses its triple.
func ResolveTier(tier string, opts ResolveOptions) (ResolvedTier, error) {
	key, err := TierKey(tier)
	if err != nil {
		return ResolvedTier{}, err
	}
	res, err := Resolve(key, opts)
	if err != nil {
		return ResolvedTier{}, err
	}
	spec, norm, err := ParseTier(res.Value)
	if err != nil {
		return ResolvedTier{}, err
	}
	return ResolvedTier{
		Tier:        strings.TrimPrefix(key, "tier."),
		Key:         key,
		Raw:         norm,
		Spec:        spec,
		Source:      res.Source,
		ConfigValue: res.ConfigValue,
		HasConfig:   res.HasConfig,
	}, nil
}
