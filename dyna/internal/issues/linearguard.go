package issues

import "strings"

// Writes to a Linear connector (the MCP service that gives a session its Linear tools) go through dyna issues, so
// that a write the idea-loop flow depends on (state, label groups, comment marker) is made the one way the
// commands make it. The guard checks either the tool's full name (mcp__<service>__<tool>) or the (service, short)
// pair from a call_mcp_tool payload.

// linearReadPrefixes are the short-name prefixes of a connector's read tools; whoami is the one read tool without one.
var linearReadPrefixes = []string{"get_", "list_", "search_", "extract_"}

// LinearSaveIssueMessage is what a session is told when it calls save_issue: each use of the tool and its command.
const LinearSaveIssueMessage = "不要用 Linear 连接器的 save_issue 写 issue：idea-loop 对 issue 的写入只走 dyna issues（`--help` 看参数）。" +
	"开 issue → `dyna issues new <docs> <标题> <正文文件>`；" +
	"优先级 → `dyna issues priority <docs> <P0|P1|P2|P3|none> <号>...`；" +
	"类型 → `dyna issues kind <docs> <号> <类型>`；" +
	"模块 → `dyna issues type <docs> <号> <模块>`；" +
	"父子 → `dyna issues sub add|remove <docs> <父号> <子号>...`；" +
	"挡路 → `dyna issues block add|remove <docs> <号> <挡路的号>`；" +
	"相关 → `dyna issues related add|remove <docs> <号> <另一个号>...`；" +
	"重复 → `dyna issues set <docs> canceled <号> --duplicate-of=<原号>`；" +
	"状态 → `dyna issues set <docs> <状态> <号>...`。"

// LinearSaveCommentMessage is what a session is told when it calls save_comment.
const LinearSaveCommentMessage = "不要用 Linear 连接器的 save_comment 写评论：用 `dyna issues note <docs> <号> <正文文件>`。"

// LinearOtherWriteMessage is what a session is told for any other write tool of the connector (documents,
// projects, releases, labels and the like): dyna has no command for them.
const LinearOtherWriteMessage = "idea-loop 不写这些（文档、项目、release、label 等）；要改请人在 Linear 网页上改。"

// LinearConnectorWrite reports whether tool is a write tool of a Linear connector, and what the session is told.
// A tool of a connector whose service segment holds "linear" (any case) is a write unless its short name is a read
// (get_, list_, search_, extract_ or whoami), so a write tool the connector adds later is stopped too.
func LinearConnectorWrite(tool string) (string, bool) {
	parts := strings.Split(tool, "__")
	if len(parts) < 3 || parts[0] != "mcp" {
		return "", false
	}
	service, short := strings.Join(parts[1:len(parts)-1], "__"), parts[len(parts)-1]
	return LinearConnectorWriteTool(service, short)
}

// LinearConnectorWriteTool reports whether an MCP call with service and short tool name is a write tool of a Linear
// connector, and what the session is told. Empty service or short name is allowed so incomplete payloads do not trip
// the fail-closed check.
func LinearConnectorWriteTool(service, short string) (string, bool) {
	if service == "" || short == "" {
		return "", false
	}
	if !strings.Contains(strings.ToLower(service), "linear") {
		return "", false
	}
	if short == "whoami" {
		return "", false
	}
	for _, p := range linearReadPrefixes {
		if strings.HasPrefix(short, p) {
			return "", false
		}
	}
	switch short {
	case "save_issue":
		return LinearSaveIssueMessage, true
	case "save_comment":
		return LinearSaveCommentMessage, true
	}
	return LinearOtherWriteMessage, true
}
