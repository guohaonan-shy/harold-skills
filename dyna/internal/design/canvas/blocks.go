package canvas

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/lint"
)

// LineRange is a 1-based inclusive line range in a canvas HTML file.
type LineRange struct {
	StartLine int `json:"startLine"`
	EndLine   int `json:"endLine"`
}

// BlockSummary is the folded metadata of one <template> block in a new canvas.
type BlockSummary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Page         string `json:"page"`
	Device       string `json:"device"`
	State        string `json:"state"`
	W            string `json:"w"`
	H            string `json:"h"`
	FlowTo       string `json:"flowTo"`
	StartLine    int    `json:"startLine"`
	EndLine      int    `json:"endLine"`
	Bytes        int    `json:"bytes"`
	InlineAssets int    `json:"inlineAssets"`
	HasSetup     bool   `json:"hasSetup"`
}

// ListResult is the structured output of `dyna design canvas list`.
type ListResult struct {
	File   string         `json:"file"`
	Blocks []BlockSummary `json:"blocks"`
}

func loadNewCanvas(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	html := string(raw)
	if !lint.IsNewCanvas(html) {
		return "", fmt.Errorf("%s 不是新画布（未加载 %s）：仅支持加载 %s 的多屏参考板", file, Script, Script)
	}
	return html, nil
}

func setupRangesByBlock(html string) map[string][]LineRange {
	out := map[string][]LineRange{}
	for _, s := range lint.PageSetupSpans(html) {
		end := s.End
		if end > s.Start {
			end--
		}
		out[s.ID] = append(out[s.ID], LineRange{
			StartLine: lint.LineOf(html, s.Start),
			EndLine:   lint.LineOf(html, end),
		})
	}
	return out
}

// ListBlocks returns folded metadata for every <template> block in a new canvas HTML file.
func ListBlocks(file string) (ListResult, error) {
	html, err := loadNewCanvas(file)
	if err != nil {
		return ListResult{}, err
	}
	setups := setupRangesByBlock(html)
	spans := lint.TemplateBlockSpans(html)
	blocks := make([]BlockSummary, 0, len(spans))
	for _, sp := range spans {
		endIdx := sp.End
		if endIdx > sp.Start {
			endIdx--
		}
		blocks = append(blocks, BlockSummary{
			ID:           sp.ID,
			Name:         sp.Attrs["data-name"],
			Page:         sp.Attrs["data-page"],
			Device:       sp.Attrs["data-device"],
			State:        sp.Attrs["data-state"],
			W:            sp.Attrs["data-w"],
			H:            sp.Attrs["data-h"],
			FlowTo:       sp.Attrs["data-flow-to"],
			StartLine:    lint.LineOf(html, sp.Start),
			EndLine:      lint.LineOf(html, endIdx),
			Bytes:        sp.End - sp.Start,
			InlineAssets: countLongInlineAssets(html[sp.Start:sp.End]),
			HasSetup:     len(setups[sp.ID]) > 0,
		})
	}
	return ListResult{File: file, Blocks: blocks}, nil
}

func renderListText(res ListResult) string {
	if len(res.Blocks) == 0 {
		return fmt.Sprintf("%s: 无 <template> 块\n", res.File)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%d blocks)\n", res.File, len(res.Blocks))
	for _, blk := range res.Blocks {
		id := blk.ID
		if id == "" {
			id = "(no id)"
		}
		var parts []string
		parts = append(parts, fmt.Sprintf("L%d-L%d", blk.StartLine, blk.EndLine))
		parts = append(parts, fmt.Sprintf("%dB", blk.Bytes))
		if blk.Page != "" || blk.Device != "" || blk.State != "" {
			parts = append(parts, fmt.Sprintf("%s/%s/%s", blk.Page, blk.Device, blk.State))
		}
		if blk.W != "" || blk.H != "" {
			size := blk.W
			if blk.H != "" {
				size += "×" + blk.H
			}
			parts = append(parts, size)
		}
		if blk.InlineAssets > 0 {
			parts = append(parts, fmt.Sprintf("assets=%d", blk.InlineAssets))
		}
		if blk.HasSetup {
			parts = append(parts, "setup")
		}
		if blk.FlowTo != "" {
			parts = append(parts, "flow="+blk.FlowTo)
		}
		line := fmt.Sprintf("- %s", id)
		if blk.Name != "" {
			line += fmt.Sprintf(" (%s)", blk.Name)
		}
		fmt.Fprintf(&b, "%s — %s\n", line, strings.Join(parts, " · "))
	}
	return b.String()
}

// ReadResult is the structured output of `dyna design canvas read`.
type ReadResult struct {
	File        string      `json:"file"`
	Block       string      `json:"block"`
	Head        string      `json:"head,omitempty"`
	HTML        string      `json:"html"`
	Raw         bool        `json:"raw"`
	SetupRanges []LineRange `json:"setupRanges"`
	HasSetup    bool        `json:"hasSetup"`
}

var reHeadBlock = regexp.MustCompile(`(?is)<head\b(?:[^>"']|"[^"]*"|'[^']*')*>[\s\S]*?</head>`)

func findUniqueBlock(html, blockID string) (lint.BlockSpan, error) {
	var found []lint.BlockSpan
	for _, sp := range lint.TemplateBlockSpans(html) {
		if sp.ID == blockID {
			found = append(found, sp)
		}
	}
	if len(found) == 0 {
		return lint.BlockSpan{}, fmt.Errorf("未找到块 id=%q", blockID)
	}
	if len(found) > 1 {
		return lint.BlockSpan{}, fmt.Errorf("存在 %d 个重复的块 id=%q", len(found), blockID)
	}
	return found[0], nil
}

func findHead(html string) string {
	ix := reHeadBlock.FindStringIndex(lint.BlankComments(html))
	if ix == nil {
		return ""
	}
	return html[ix[0]:ix[1]]
}

// ReadBlock extracts one <template> block from a new canvas HTML file, optionally folding inline data: URLs over 256
// chars and reporting associated taste.setup line ranges outside the template markup.
func ReadBlock(file, blockID string, withHead, raw bool) (ReadResult, error) {
	if blockID == "" {
		return ReadResult{}, fmt.Errorf("必须通过 --block 指定块 id")
	}
	html, err := loadNewCanvas(file)
	if err != nil {
		return ReadResult{}, err
	}
	sp, err := findUniqueBlock(html, blockID)
	if err != nil {
		return ReadResult{}, err
	}
	blockHTML := html[sp.Start:sp.End]
	head := ""
	if withHead {
		head = findHead(html)
	}
	if !raw {
		blockHTML = foldInlineAssets(blockHTML)
		if head != "" {
			head = foldInlineAssets(head)
		}
	}
	setups := setupRangesByBlock(html)[blockID]
	if setups == nil {
		setups = []LineRange{}
	}
	return ReadResult{
		File:        file,
		Block:       blockID,
		Head:        head,
		HTML:        blockHTML,
		Raw:         raw,
		SetupRanges: setups,
		HasSetup:    len(setups) > 0,
	}, nil
}

func formatLineRanges(ranges []LineRange) string {
	parts := make([]string, 0, len(ranges))
	for _, r := range ranges {
		if r.StartLine == r.EndLine {
			parts = append(parts, fmt.Sprintf("%d", r.StartLine))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", r.StartLine, r.EndLine))
		}
	}
	return strings.Join(parts, ", ")
}

func renderReadText(res ReadResult) string {
	var b strings.Builder
	if res.Head != "" {
		b.WriteString(res.Head)
		b.WriteByte('\n')
	}
	b.WriteString(res.HTML)
	if !res.Raw {
		if !strings.HasSuffix(res.HTML, "\n") {
			b.WriteByte('\n')
		}
		if res.HasSetup {
			fmt.Fprintf(&b, "<!-- taste.setup('%s', ...): lines %s -->\n", res.Block, formatLineRanges(res.SetupRanges))
		}
	}
	return b.String()
}

// WriteOptions configures one `dyna design canvas write` operation.
type WriteOptions struct {
	File   string
	Block  string
	From   string
	Out    string
	Append bool
	Delete bool
	NoLint bool
	Stdin  io.Reader
}

// LintFinding is a JSON-serializable lint finding returned by `write --json`.
type LintFinding struct {
	File     string `json:"file"`
	Block    string `json:"block,omitempty"`
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Why      string `json:"why"`
	Detail   string `json:"detail"`
	Line     int    `json:"line,omitempty"`
}

// WriteResult is the structured output of `dyna design canvas write`.
type WriteResult struct {
	File         string        `json:"file"`
	Out          string        `json:"out"`
	Block        string        `json:"block"`
	Action       string        `json:"action"`
	LintSkipped  bool          `json:"lintSkipped"`
	LintBlocking bool          `json:"lintBlocking"`
	LintFindings []LintFinding `json:"lintFindings"`
	LintReport   string        `json:"lintReport,omitempty"`
}

var (
	reBodyClose        = regexp.MustCompile(`(?i)</body\s*>`)
	reTemplateBoundary = regexp.MustCompile(`(?i)<template(?:[\s/>]|$)|</template\s*>`)
)

func extractValidatedFragment(fragment, blockID string) (string, error) {
	spans := lint.TemplateBlockSpans(fragment)
	if len(spans) != 1 {
		return "", fmt.Errorf("--from 片段必须恰好包含 1 个 <template> 块，实际找到 %d 个", len(spans))
	}
	sp := spans[0]
	blank := lint.BlankComments(fragment)
	if reTemplateBoundary.MatchString(blank[:sp.Start]) || reTemplateBoundary.MatchString(blank[sp.End:]) {
		return "", fmt.Errorf("--from 片段存在未配对的多余 <template> 或 </template> 标签")
	}
	if sp.ID == "" {
		return "", fmt.Errorf("--from 片段的 <template> 缺少 id 属性（期望 %q）", blockID)
	}
	if sp.ID != blockID {
		return "", fmt.Errorf("--from 片段的 id=%q 与 --block %q 不一致", sp.ID, blockID)
	}
	return fragment[sp.Start:sp.End], nil
}

func sameTargetFile(src, dst string, srcInfo os.FileInfo) bool {
	if dstInfo, err := os.Stat(dst); err == nil && srcInfo != nil {
		if os.SameFile(srcInfo, dstInfo) {
			return true
		}
	}
	srcAbs, err1 := filepath.Abs(src)
	dstAbs, err2 := filepath.Abs(dst)
	if err1 == nil && err2 == nil {
		if filepath.Clean(srcAbs) == filepath.Clean(dstAbs) {
			return true
		}
		if srcReal, err := filepath.EvalSymlinks(srcAbs); err == nil {
			if dstReal, err := filepath.EvalSymlinks(dstAbs); err == nil && filepath.Clean(srcReal) == filepath.Clean(dstReal) {
				return true
			}
		}
	}
	return false
}

func readFragment(from string, stdin io.Reader) (string, error) {
	if from == "-" {
		if stdin == nil {
			stdin = os.Stdin
		}
		b, err := io.ReadAll(stdin)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	b, err := os.ReadFile(from)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func atomicWriteFile(target string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".canvas-write-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// WriteBlock replaces, appends, or deletes one <template> block using byte-offset slicing so untouched blocks,
// <head>, and outside content are preserved byte for byte. When NoLint is false it runs static design lint on the
// written output; callers should exit 2 when LintBlocking is true.
func WriteBlock(opts WriteOptions) (WriteResult, error) {
	if opts.Block == "" {
		return WriteResult{}, fmt.Errorf("必须通过 --block 指定块 id")
	}
	if opts.Append && opts.Delete {
		return WriteResult{}, fmt.Errorf("--append 与 --delete 不能同时使用")
	}
	if opts.Delete && opts.From != "" {
		return WriteResult{}, fmt.Errorf("--delete 模式下不能传 --from")
	}
	if !opts.Delete && opts.From == "" {
		return WriteResult{}, fmt.Errorf("替换或追加模式必须通过 --from 指定片段文件或 -")
	}

	html, err := loadNewCanvas(opts.File)
	if err != nil {
		return WriteResult{}, err
	}
	perm := os.FileMode(0o644)
	srcInfo, srcStatErr := os.Stat(opts.File)
	if srcStatErr == nil {
		perm = srcInfo.Mode().Perm()
	}
	if opts.Out != "" && sameTargetFile(opts.File, opts.Out, srcInfo) {
		return WriteResult{}, fmt.Errorf("--out 不能与源文件指向同一文件（%s）", opts.Out)
	}

	action := "replace"
	var updated string

	switch {
	case opts.Delete:
		action = "delete"
		sp, err := findUniqueBlock(html, opts.Block)
		if err != nil {
			return WriteResult{}, err
		}
		updated = html[:sp.Start] + html[sp.End:]

	case opts.Append:
		action = "append"
		for _, sp := range lint.TemplateBlockSpans(html) {
			if sp.ID == opts.Block {
				return WriteResult{}, fmt.Errorf("块 id=%q 已存在，无法追加重复 id", opts.Block)
			}
		}
		rawFrag, err := readFragment(opts.From, opts.Stdin)
		if err != nil {
			return WriteResult{}, err
		}
		tpl, err := extractValidatedFragment(rawFrag, opts.Block)
		if err != nil {
			return WriteResult{}, err
		}
		tpl, err = restoreInlineAssets(tpl, buildHandleMap(html))
		if err != nil {
			return WriteResult{}, err
		}
		bodyClose := reBodyClose.FindStringIndex(lint.BlankComments(html))
		if bodyClose == nil {
			return WriteResult{}, fmt.Errorf("%s 缺少 </body>，无法追加块", opts.File)
		}
		prefix := html[:bodyClose[0]]
		if prefix != "" && !strings.HasSuffix(prefix, "\n") {
			tpl = "\n" + tpl
		}
		updated = prefix + tpl + "\n" + html[bodyClose[0]:]

	default:
		sp, err := findUniqueBlock(html, opts.Block)
		if err != nil {
			return WriteResult{}, err
		}
		rawFrag, err := readFragment(opts.From, opts.Stdin)
		if err != nil {
			return WriteResult{}, err
		}
		tpl, err := extractValidatedFragment(rawFrag, opts.Block)
		if err != nil {
			return WriteResult{}, err
		}
		tpl, err = restoreInlineAssets(tpl, buildHandleMap(html, html[sp.Start:sp.End]))
		if err != nil {
			return WriteResult{}, err
		}
		updated = html[:sp.Start] + tpl + html[sp.End:]
	}

	target := opts.Out
	if target == "" {
		target = opts.File
	}
	if err := atomicWriteFile(target, []byte(updated), perm); err != nil {
		return WriteResult{}, err
	}

	res := WriteResult{
		File:         opts.File,
		Out:          target,
		Block:        opts.Block,
		Action:       action,
		LintSkipped:  opts.NoLint,
		LintFindings: []LintFinding{},
	}
	if !opts.NoLint {
		findings := lint.Lint(updated, target)
		res.LintBlocking = lint.Blocking(findings)
		res.LintReport = lint.Render(findings)
		for _, f := range findings {
			res.LintFindings = append(res.LintFindings, LintFinding{
				File:     f.File,
				Block:    f.Block,
				ID:       f.ID,
				Severity: f.Severity,
				Why:      f.Why,
				Detail:   f.Detail,
				Line:     f.Line,
			})
		}
	}
	return res, nil
}

func renderWriteText(res WriteResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "design canvas write: %s block %s -> %s\n", res.Action, res.Block, res.Out)
	if !res.LintSkipped {
		b.WriteString(res.LintReport)
		b.WriteByte('\n')
	}
	return b.String()
}
