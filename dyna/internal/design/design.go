// Package design is the `design` module: the design archive (`docs/design/prod/`) read, checked, queried, written
// and shot, and the checks around a design run: a new canvas (`canvas init`), the canvas lint, the intent file, the critic's
// round, the flow figure, measuring an outside reference, the project's DESIGN.md, the result of a UI acceptance and the
// sweep record. The work is in the packages beside it; this package only puts their commands in one tree:
// `dyna design archive …`, `sweep …`, `canvas init`, `lint`, `intent check`, `critic round`, `flow compose`,
// `reference …`, `md lint|diff`, `acceptance result`.
package design

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/acceptance"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/canvas"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/check"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/critic"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/designmd"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/flow"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/intent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/lint"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/og"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/part"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/query"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/reference"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/sections"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/sweep"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/write"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// Deps is what the module reaches outside the process for.
type Deps struct {
	// Env reads environment variables; nil means the process's.
	Env    home.Env
	Stdout io.Writer
	Stderr io.Writer
	// DesignMD is the official DESIGN.md tool; nil means the real one.
	DesignMD designmd.CLI
}

// Command is the `design` module with the process's own environment.
func Command() *cobra.Command { return CommandWith(Deps{}) }

// CommandWith is the `design` module.
func CommandWith(d Deps) *cobra.Command {
	root := registry.Group("design", "设计档案与设计流程的检查：档案校验、查询、归档、长页分段拍摄；上线前验收的结果；清扫记录；建画布、画布 lint、意图文件、评委一轮、流程图、量外部参考、DESIGN.md、OG 分享卡")
	archive := registry.Group("archive", "设计档案（docs/design/prod/）：check 校验、query 查询、write 归档、sections 长页分段拍摄")
	archive.AddCommand(check.Command(), query.Command(), write.Command(), sections.Command())

	critics := registry.Group("critic", "设计评委：round 校验评委一轮交回的形状，点出方向性意见")
	critics.AddCommand(critic.Command())
	flows := registry.Group("flow", "交互流程图：compose 把截图、箭头、文字拼成一张 PNG")
	flows.AddCommand(flow.Command())
	intents := registry.Group("intent", "意图文件（design/tmp/<spec-slug>/intent.md）：check 校验格式")
	intents.AddCommand(intent.Command())

	root.AddCommand(acceptance.Command(), archive, sweep.Command(), canvas.Command(), lint.Command(), intents, critics, flows, og.Command(og.Deps{Env: d.Env, Stdout: d.Stdout, Stderr: d.Stderr}), part.Command(part.Deps{Env: d.Env}), reference.Command(reference.Deps{Env: d.Env}), designmd.Command(designmd.Deps{Env: d.Env, CLI: d.DesignMD}))
	return root
}
