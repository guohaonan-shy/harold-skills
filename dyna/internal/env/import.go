package env

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

// LegacyImport carries legacy settings discovered from DISPATCH.md and runtime/selected.
type LegacyImport struct {
	// Keys maps env key names to raw string values to validate and store in env.json.
	Keys map[string]string
	// DeletePaths are all legacy files to delete after validation succeeds.
	DeletePaths []string
	// HomeDeletePaths are the subset of DeletePaths inside home that are tracked in git and should be passed to home.Commit.
	HomeDeletePaths []string
}

type importConflict struct {
	key      string
	existing string
	legacy   string
}

// runImport migrates legacy DISPATCH.md and runtime/selected into <home>/env.json, removes all legacy files,
// and commits home changes in a single commit. Any validation error or key conflict aborts without touching disk.
func runImport(d Deps) error {
	if d.LoadLegacy == nil {
		fmt.Fprintln(d.out(), "没有要迁移的")
		return nil
	}
	legacy, err := d.LoadLegacy()
	if err != nil {
		return err
	}
	if len(legacy.DeletePaths) == 0 && len(legacy.Keys) == 0 {
		fmt.Fprintln(d.out(), "没有要迁移的")
		return nil
	}

	h := d.homeDir()
	data, err := ReadFile(h, d.Runtime)
	if err != nil {
		return err
	}

	keys := make([]string, 0, len(legacy.Keys))
	for k := range legacy.Keys {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	validated := make(map[string]any, len(keys))
	var conflicts []importConflict
	for _, k := range keys {
		norm, disp, err := Validate(k, legacy.Keys[k], d.Runtime)
		if err != nil {
			return fmt.Errorf("迁移键「%s」失败：%v", k, err)
		}
		if cur, exists := data[k]; exists {
			curDisp := DisplayValue(cur)
			if curDisp != disp {
				conflicts = append(conflicts, importConflict{
					key:      k,
					existing: formatValueLabel(curDisp, true),
					legacy:   formatValueLabel(disp, true),
				})
			}
		}
		validated[k] = norm
	}
	if len(conflicts) > 0 {
		var b strings.Builder
		b.WriteString("import 冲突，未改动任何文件：")
		for _, c := range conflicts {
			fmt.Fprintf(&b, "\n  - %s：env.json 是 %s，旧文件是 %s", c.key, c.existing, c.legacy)
		}
		return nexterr.Plain("%s", b.String())
	}

	wroteEnv := false
	if len(keys) > 0 {
		for _, k := range keys {
			data[k] = validated[k]
		}
		if err := WriteFile(h, data); err != nil {
			return err
		}
		wroteEnv = true
	}

	for _, p := range legacy.DeletePaths {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("删旧文件 %s 失败：%v", p, err)
		}
	}

	var commitFiles []string
	if wroteEnv {
		commitFiles = append(commitFiles, FilePath(h))
	}
	commitFiles = append(commitFiles, legacy.HomeDeletePaths...)

	if len(keys) > 0 {
		fmt.Fprintf(d.out(), "已迁入 %d 项：%s\n", len(keys), strings.Join(keys, ", "))
	}
	if len(legacy.DeletePaths) > 0 {
		fmt.Fprintf(d.out(), "已删除旧文件：%s\n", strings.Join(legacy.DeletePaths, "、"))
	}

	if len(commitFiles) > 0 && d.Commit != nil {
		const msg = "env: 从旧文件迁移设置"
		lines, err := d.Commit(msg, commitFiles)
		if err != nil {
			return nexterr.Plain("已写入，未提交：跑 `dyna home commit %q %s`（%v）", msg, FileName, err)
		}
		for _, l := range lines {
			fmt.Fprintln(d.out(), l)
		}
	}
	return nil
}
