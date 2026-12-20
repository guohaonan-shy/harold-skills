package eval

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// DefaultKeepDays is the default retention window (in days) for past eval runs under the output root.
const DefaultKeepDays = 7

var runResultFiles = []string{
	"result.json",
	"ablation-result.json",
	"core-result.json",
}

func resolveKeepDays(days int, explicit bool) (int, error) {
	if days < 0 {
		return 0, fmt.Errorf("--keep-days 不能为负数（现在是 %d）", days)
	}
	if !explicit && days == 0 {
		return DefaultKeepDays, nil
	}
	return days, nil
}

func isTimestampRunID(name string) bool {
	if len(name) < 15 {
		return false
	}
	if len(name) > 15 {
		sep := name[15]
		if sep != '-' && sep != '_' && sep != '.' {
			return false
		}
	}
	_, err := time.Parse("20060102T150405", name[:15])
	return err == nil
}

func runModTime(runPath string, dirInfo os.FileInfo) time.Time {
	latest := dirInfo.ModTime()
	for _, name := range runResultFiles {
		if fi, err := os.Stat(filepath.Join(runPath, name)); err == nil && fi.ModTime().After(latest) {
			latest = fi.ModTime()
		}
	}
	return latest
}

func cleanupExpiredRuns(outRoot string, keepDays int, now time.Time, excludeDir string, stderr io.Writer) {
	if keepDays <= 0 || outRoot == "" {
		return
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	parents, err := os.ReadDir(outRoot)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(stderr, "警告：扫描评测输出目录 %s 失败：%v\n", outRoot, err)
		}
		return
	}
	cutoff := now.Add(-time.Duration(keepDays) * 24 * time.Hour)
	cleanExclude := ""
	if excludeDir != "" {
		cleanExclude = filepath.Clean(excludeDir)
	}
	for _, parent := range parents {
		if !parent.IsDir() {
			continue
		}
		parentPath := filepath.Join(outRoot, parent.Name())
		children, err := os.ReadDir(parentPath)
		if err != nil {
			fmt.Fprintf(stderr, "警告：扫描评测目录 %s 失败：%v\n", parentPath, err)
			continue
		}
		removedAny := false
		for _, child := range children {
			if !child.IsDir() || !isTimestampRunID(child.Name()) {
				continue
			}
			runPath := filepath.Join(parentPath, child.Name())
			if cleanExclude != "" && filepath.Clean(runPath) == cleanExclude {
				continue
			}
			info, err := child.Info()
			if err != nil {
				fmt.Fprintf(stderr, "警告：读取评测目录 %s 时间失败：%v\n", runPath, err)
				continue
			}
			if runModTime(runPath, info).Before(cutoff) {
				if err := os.RemoveAll(runPath); err != nil {
					fmt.Fprintf(stderr, "警告：删除过期评测目录 %s 失败：%v\n", runPath, err)
				} else {
					removedAny = true
				}
			}
		}
		if removedAny {
			if remaining, err := os.ReadDir(parentPath); err == nil && len(remaining) == 0 {
				if err := os.Remove(parentPath); err != nil {
					fmt.Fprintf(stderr, "警告：删除空评测父目录 %s 失败：%v\n", parentPath, err)
				}
			}
		}
	}
}

func removePathsWithWarn(paths []string, stderr io.Writer) {
	if stderr == nil {
		stderr = os.Stderr
	}
	for _, p := range paths {
		if err := os.RemoveAll(p); err != nil {
			fmt.Fprintf(stderr, "警告：清理可重建副本 %s 失败：%v\n", p, err)
		}
	}
}

func slimReplayRunDir(runDir string, stderr io.Writer) {
	removePathsWithWarn([]string{
		filepath.Join(runDir, "before", "project"),
		filepath.Join(runDir, "after", "project"),
		filepath.Join(runDir, "before-plugin"),
	}, stderr)
}

func slimAblationTrialDir(trialDir string, stderr io.Writer) {
	removePathsWithWarn([]string{
		filepath.Join(trialDir, "baseline", "project"),
		filepath.Join(trialDir, "ablated", "project"),
	}, stderr)
}
