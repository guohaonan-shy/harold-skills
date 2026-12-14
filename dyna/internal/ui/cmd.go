// Package ui is the `ui` module: the UI implementation loop's judge (`ui measure`) and the screenshot comparison the
// design archive's reconcile uses (`ui compare`).
package ui

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/uicompare"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/uiconcurrency"
)

// Deps is what the commands reach outside the process through, so tests can stand in for the machine and the
// browser.
type Deps struct {
	Env    home.Env
	Stdout io.Writer
	Stderr io.Writer
	// Machine says how many cores, how many of them are idle and how much memory is free; nil reads this machine.
	Machine func() (cpus int, idleCores, availableBytes float64)
	// Browser opens the browser `measure` drives; nil launches Chrome.
	Browser func(ctx context.Context) (Browser, error)
}

func (d Deps) env() home.Env {
	if d.Env == nil {
		return home.OSEnv
	}
	return d.Env
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

func (d Deps) errOut() io.Writer {
	if d.Stderr == nil {
		return os.Stderr
	}
	return d.Stderr
}

func (d Deps) machine() (int, float64, float64) {
	if d.Machine == nil {
		return uiconcurrency.Machine()
	}
	return d.Machine()
}

func (d Deps) browser(ctx context.Context) (Browser, error) {
	if d.Browser != nil {
		return d.Browser(ctx)
	}
	path, err := FindChrome(d.env())
	if err != nil {
		return nil, err
	}
	return launchChrome(ctx, path)
}

// exit ends the command with a code; msg is printed to stderr when it is not empty.
func exit(code int, format string, a ...any) error {
	return &nexterr.Exit{Code: code, Msg: fmt.Sprintf(format, a...)}
}

func leaf(use, short, next string, run func(cmd *cobra.Command, args []string) error) *cobra.Command {
	c := &cobra.Command{Use: use, Short: short, SilenceUsage: true, SilenceErrors: true, RunE: run}
	registry.Mark(c, registry.CallerSession, next)
	return c
}

// Command is the `ui` module.
func Command(d Deps) *cobra.Command {
	root := registry.Group("ui", "UI 实现环的裁判：量设计画布和本地页面的差、比两张截图")
	root.AddCommand(measureCommand(d), compareCommand(d))
	return root
}

// ---------- compare ----------

const compareUsage = "usage: dyna ui compare <archive.png> <fresh.png> [--antialias 0.1] [--pixel 1] [--json]"

func compareCommand(d Deps) *cobra.Command {
	c := leaf("compare <archive.png> <fresh.png>",
		"比两张同一状态的截图（档案里的、新拍的），按 UI 环自己的容差：一致（退出 0）就不用重拍，超出（1）或读不了（2）",
		"dyna ui compare <archive.png> <fresh.png>", func(cmd *cobra.Command, args []string) error {
			antialias, _ := cmd.Flags().GetFloat64("antialias")
			pixel, _ := cmd.Flags().GetFloat64("pixel")
			asJSON, _ := cmd.Flags().GetBool("json")
			files := [2][]byte{}
			for i, f := range args {
				b, err := os.ReadFile(f)
				if err != nil {
					return exit(2, "ui-png-compare: %s", describeReadError(err))
				}
				files[i] = b
			}
			res, err := ComparePNGs(files[0], files[1], antialias, pixel)
			if err != nil {
				var pe *pngError
				if errors.As(err, &pe) {
					return exit(2, "ui-png-compare: %s", pe.msg)
				}
				return exit(2, "ui-png-compare: %v", err)
			}
			if asJSON {
				if err := writeJSON(d.out(), res); err != nil {
					return err
				}
			} else {
				fmt.Fprintf(d.out(), "ui-png-compare: %s\n", res.Reason)
			}
			if !res.Within {
				return &nexterr.Exit{Code: 1}
			}
			return nil
		})
	c.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) != 2 {
			return exit(2, "%s", compareUsage)
		}
		return nil
	}
	c.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error { return exit(2, "%s", compareUsage) })
	c.Flags().Float64("antialias", uicompare.DefaultAntialiasTolerance, "两个像素当作同一个颜色的感知色差（0 到 1）")
	c.Flags().Float64("pixel", uicompare.DefaultPixelThreshold, "允许不同的像素占比（百分数）")
	c.Flags().Bool("json", false, "输出 JSON：within、percent、threshold、antialias、reason")
	return c
}

func describeReadError(err error) string {
	if pe, ok := err.(*os.PathError); ok {
		return fmt.Sprintf("%s: %s", pe.Path, strings.TrimPrefix(pe.Err.Error(), "open "))
	}
	return err.Error()
}

// ---------- measure ----------

const measureUsage = "usage: dyna ui measure <matrix.json> [<matrix.json> …] [--json] [--concurrency N]"

// measureHelp is what whoever writes a canvas, an implementation or a matrix follows; `--help` is where it is read.
//
//go:embed measure_help.md
var measureHelp string

func measureCommand(d Deps) *cobra.Command {
	c := leaf("measure <matrix.json>...",
		"把设计画布和本地页面逐格量一遍：先量锚点的位置和样式，再比整页像素（格上写 shotAnchor 就只比那个锚点的区域，写 reducedMotion 就在那种减弱动效偏好下比；颜色先换成 8 位 sRGB 再精确比，margin 和 gap 不比）；没有问题（或只剩要人看的格）退出 0，有 finding 退出 2。矩阵写 \"mode\": \"canvas-diff\" 就比同一画布的两版：列出变了的锚点和两版区域截图，有改动集时分出没声明的；没变或变的都声明过退出 0，其余退出 2",
		"dyna ui measure <matrix.json>...", func(cmd *cobra.Command, args []string) error {
			asJSON, _ := cmd.Flags().GetBool("json")
			var requested *int
			if cmd.Flags().Changed("concurrency") {
				n, _ := cmd.Flags().GetInt("concurrency")
				if n < 1 {
					return exit(1, "%s", measureUsage)
				}
				requested = &n
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return d.measure(ctx, measureOptions{Paths: args, JSON: asJSON, Requested: requested})
		})
	c.Long = c.Short + "\n\n" + measureHelp
	c.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return exit(1, "%s", measureUsage)
		}
		return nil
	}
	c.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error { return exit(1, "%s", measureUsage) })
	c.Flags().Bool("json", false, "输出 JSON：一份矩阵是 {findings, 瓶颈, humanReviewCells}（canvas-diff 是 {mode, classified, changed, declared, undeclared, declaredUnchanged, unchecked, humanReviewCells}），多份是 {matrices: […]}")
	c.Flags().Int("concurrency", 0, "同时跑几份矩阵（至多 4）；不给就按机器空闲的内存和 CPU 定")
	return c
}
