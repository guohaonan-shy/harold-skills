package issues

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

func linearKeyOf(r spec.IssueRef) (string, error) {
	if !r.IsKey() {
		return "", fmt.Errorf("Linear issue 号应为 KEY-123 形式（给的是「%s」）", r.String())
	}
	return r.Key, nil
}

// ---------- read ----------

// LinearReadFile is one uploads.linear.app file of an issue: where it was saved, or why it was not.
type LinearReadFile struct {
	URL   string `json:"url"`
	Path  string `json:"path,omitempty"`
	Error string `json:"error,omitempty"`
}

// LinearRead is what `read` prints on a Linear project.
type LinearRead struct {
	Number    string           `json:"number"`
	Title     string           `json:"title"`
	State     string           `json:"state"`
	Open      bool             `json:"open"`
	URL       string           `json:"url"`
	Labels    []string         `json:"labels"`
	Assignees []string         `json:"assignees"`
	Priority  *string          `json:"priority"`
	Parent    *string          `json:"parent"`
	Body      string           `json:"body"`
	Comments  []Comment        `json:"comments"`
	Files     []LinearReadFile `json:"files"`
}

var linearUploadRe = regexp.MustCompile(`https://uploads\.linear\.app/[^\s)\]"'<>]+`)
var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// LinearUploads are the uploads.linear.app links in the texts, in order, each once.
func LinearUploads(texts ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range texts {
		for _, u := range linearUploadRe.FindAllString(t, -1) {
			if !seen[u] {
				seen[u] = true
				out = append(out, u)
			}
		}
	}
	return out
}

func uploadFileName(raw string) string {
	name := ""
	if u, err := url.Parse(raw); err == nil {
		name = filepath.Base(u.Path)
	}
	name = unsafeFileChars.ReplaceAllString(name, "_")
	if name == "" || name == "." || name == "/" || name == "_" {
		name = "file"
	}
	return name
}

// sniffedExt is the extension a saved upload gets from its content when its link has none (Linear's links end in an
// id), so a file-reading tool opens it as what it is.
var sniffedExt = map[string]string{
	"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp",
	"application/pdf": ".pdf", "video/mp4": ".mp4", "video/webm": ".webm",
}

// LinearReadIssue reads a Linear issue with all its comments, and downloads its uploads.linear.app files into
// dir/<号>/ (a file of the same name is overwritten). A file that is too big or fails to download is listed with
// the reason; it does not fail the read. files nil means there is no key to download with (why says so).
func LinearReadIssue(lc *LinearClient, docs string, r spec.IssueRef, files LinearFiles, why error, dir string) (LinearRead, error) {
	key, err := linearKeyOf(r)
	if err != nil {
		return LinearRead{}, err
	}
	it, err := lc.Issue(key)
	if err != nil {
		return LinearRead{}, err
	}
	comments, err := lc.Comments(it.ID)
	if err != nil {
		return LinearRead{}, err
	}
	out := LinearRead{
		Number: it.Identifier, Title: it.Title, URL: it.URL, Body: it.Description,
		Open: !isLinearStateClosed(it.StateType), State: it.StateName,
		Labels: it.LabelNames(), Assignees: []string{}, Comments: []Comment{}, Files: []LinearReadFile{},
	}
	if sm, err := ReadStageMap(docs); err == nil && sm != nil {
		match, err := matchLinearStage(sm, docs, it.Identifier, it.StateName, it.LabelNames())
		if err != nil {
			return LinearRead{}, err
		}
		out.State = match.Stage
	}
	if n := linearUserName(it.Assignee); n != "" {
		out.Assignees = append(out.Assignees, n)
	}
	if p := it.PriorityLabel(); p != "" {
		out.Priority = &p
	}
	if it.ParentKey != "" {
		pk := it.ParentKey
		out.Parent = &pk
	}
	texts := []string{it.Description}
	for _, c := range comments {
		out.Comments = append(out.Comments, Comment{Author: linearUserName(c.User), CreatedAt: c.CreatedAt, Body: c.Body})
		texts = append(texts, c.Body)
	}
	links := LinearUploads(texts...)
	if len(links) == 0 {
		return out, nil
	}
	target := filepath.Join(dir, unsafeFileChars.ReplaceAllString(it.Identifier, "_"))
	used := map[string]bool{}
	for i, link := range links {
		f := LinearReadFile{URL: link}
		name := uploadFileName(link)
		if used[name] {
			name = fmt.Sprintf("%d-%s", i+1, name)
		}
		used[name] = true
		switch {
		case files == nil:
			f.Error = fmt.Sprintf("没下载：%v", why)
		default:
			b, err := files(link)
			if err != nil {
				f.Error = err.Error()
				break
			}
			if err := os.MkdirAll(target, 0o755); err != nil {
				f.Error = fmt.Sprintf("存不下：%v", err)
				break
			}
			if filepath.Ext(name) == "" {
				name += sniffedExt[http.DetectContentType(b)]
			}
			p := filepath.Join(target, name)
			if err := os.WriteFile(p, b, 0o644); err != nil {
				f.Error = fmt.Sprintf("存不下：%v", err)
				break
			}
			f.Path = p
		}
		out.Files = append(out.Files, f)
	}
	return out, nil
}

// ---------- note ----------

// LinearNote comments on a Linear issue with clean text (no hidden markers) and returns the comment's URL.
func LinearNote(lc *LinearClient, r spec.IssueRef, text string) (string, error) {
	_, url, err := LinearNoteWithID(lc, r, text)
	return url, err
}

// LinearNoteWithID comments on a Linear issue with clean text (no hidden markers) and returns the new comment's ID and URL.
func LinearNoteWithID(lc *LinearClient, r spec.IssueRef, text string) (string, string, error) {
	key, err := linearKeyOf(r)
	if err != nil {
		return "", "", err
	}
	t := strings.TrimSpace(text)
	if t == "" {
		return "", "", fmt.Errorf("评论是空的")
	}
	it, err := lc.Issue(key)
	if err != nil {
		return "", "", err
	}
	return lc.CommentWithID(it.ID, t)
}

// ---------- priority ----------

// LinearPriorityValue is Linear's priority number for P0..P3 (1..4) and none (0).
func LinearPriorityValue(p string) (int, error) {
	if p == "none" {
		return 0, nil
	}
	if i := indexOf(Priorities, p); i >= 0 {
		return i + 1, nil
	}
	return 0, fmt.Errorf("优先级只能是 %s / none（给的是「%s」）", strings.Join(Priorities, " / "), p)
}

// LinearPriority sets the priority of each issue, one issueUpdate each; every reference is checked first.
func LinearPriority(lc *LinearClient, p string, refs []spec.IssueRef) ([]string, error) {
	v, err := LinearPriorityValue(p)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, r := range refs {
		k, err := linearKeyOf(r)
		if err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	var lines []string
	for _, k := range keys {
		if err := lc.UpdateIssue(k, map[string]any{"priority": v}); err != nil {
			return lines, fmt.Errorf("%s 的优先级没改：%w", k, err)
		}
		shown := p
		if p == "none" {
			shown = "没有优先级"
		}
		lines = append(lines, fmt.Sprintf("%s: %s", k, shown))
	}
	return lines, nil
}

// ---------- kind and type: labels by name ----------

var kindGroupRe = regexp.MustCompile("(?m)^\\s*[-*]\\s*类型[：:][^\\n]*?label 组\\s*`([^`]+)`")

// LinearKindGroup is the label group the project's 「分类 label」 names for the kinds (「类型：label 组 `<组名>`」);
// "" when it names none (the kind labels are then found by name anywhere in the team and workspace).
func LinearKindGroup(md string) string {
	if m := kindGroupRe.FindStringSubmatch(md); m != nil && !strings.HasPrefix(m[1], "<") {
		return m[1]
	}
	return ""
}

// LinearKindLabelName is the Linear label of a kind: Bug / Feature / Improvement.
func LinearKindLabelName(k string) string {
	if k == "" {
		return ""
	}
	return strings.ToUpper(k[:1]) + k[1:]
}

func linearKindLabel(meta *LinearTeamMeta, group, k string) (LinearLabel, bool) {
	name := LinearKindLabelName(k)
	if group == "" {
		return meta.LabelByName(name)
	}
	for _, l := range meta.Labels {
		if !l.IsGroup && lowerEq(l.ParentName, group) && lowerEq(l.Name, name) {
			return l, true
		}
	}
	return LinearLabel{}, false
}

func isLinearKindLabel(l LinearLabel, group string) bool {
	if group != "" {
		return lowerEq(l.ParentName, group)
	}
	for _, k := range Kinds {
		if k != RolloutKind && lowerEq(l.Name, LinearKindLabelName(k)) {
			return true
		}
	}
	return false
}

// labelDiff is one issueUpdate's label change, by id: want's labels the issue lacks, and the in-scope labels it has that want does not.
func labelDiff(have []LinearLabel, want []LinearLabel, inScope func(LinearLabel) bool) (add, remove []string) {
	wantIDs := map[string]bool{}
	for _, w := range want {
		wantIDs[w.ID] = true
	}
	haveIDs := map[string]bool{}
	for _, h := range have {
		haveIDs[h.ID] = true
		if inScope(h) && !wantIDs[h.ID] {
			remove = append(remove, h.ID)
		}
	}
	for _, w := range want {
		if !haveIDs[w.ID] {
			add = append(add, w.ID)
		}
	}
	return add, remove
}

func applyLabelDiff(lc *LinearClient, key string, add, remove []string) error {
	if len(add) == 0 && len(remove) == 0 {
		return nil
	}
	input := map[string]any{}
	if len(add) > 0 {
		input["addedLabelIds"] = add
	}
	if len(remove) > 0 {
		input["removedLabelIds"] = remove
	}
	return lc.UpdateIssue(key, input)
}

func teamMetaOf(lc *LinearClient, tracker string) (*LinearTeamMeta, error) {
	teamKey, err := LinearTeamKey(tracker)
	if err != nil {
		return nil, err
	}
	return lc.TeamMeta(teamKey)
}

// LinearKind leaves the issue carrying exactly the label of kind k among the kind labels, in one issueUpdate that
// adds it and removes the others (no other label is touched). rollout is refused: rollouts live on GitHub only.
func LinearKind(lc *LinearClient, docs string, r spec.IssueRef, k string) (string, error) {
	if !contains(Kinds, k) {
		return "", fmt.Errorf("类型只能是 %s（给的是「%s」）", strings.Join(Kinds, " / "), k)
	}
	if k == RolloutKind {
		return "", fmt.Errorf("%s 在 Linear 项目上不用：放量父 issue 只在 GitHub 项目上用，Linear 上要挡用 blocked by", KindPrefix+RolloutKind)
	}
	key, err := linearKeyOf(r)
	if err != nil {
		return "", err
	}
	tracker := ReadTracker(docs)
	meta, err := teamMetaOf(lc, tracker)
	if err != nil {
		return "", err
	}
	group := LinearKindGroup(tracker)
	want, ok := linearKindLabel(meta, group, k)
	if !ok {
		where := "团队和工作区"
		if group != "" {
			where = "label 组「" + group + "」"
		}
		return "", nexterr.New("dyna issues labels "+docs+" --linear", "Linear 团队 %s 的%s里没有 label「%s」，%s 没有改", meta.Key, where, LinearKindLabelName(k), key)
	}
	it, err := lc.Issue(key)
	if err != nil {
		return "", err
	}
	add, remove := labelDiff(it.Labels, []LinearLabel{want}, func(l LinearLabel) bool { return isLinearKindLabel(l, group) })
	if err := applyLabelDiff(lc, key, add, remove); err != nil {
		return "", err
	}
	return want.Name, nil
}

// linearModuleLabels are the Linear labels of the type values: a parent is the label of its name, a child the label
// of its name inside the parent's label group (the parent itself is then a group and not put on the issue).
func linearModuleLabels(meta *LinearTeamMeta, types *Types, values []string) ([]LinearLabel, []string, error) {
	set, err := TypeSet(types, values)
	if err != nil {
		return nil, nil, err
	}
	var out []LinearLabel
	var shown []string
	seen := map[string]bool{}
	add := func(l LinearLabel) {
		if !seen[l.ID] {
			seen[l.ID] = true
			out = append(out, l)
		}
	}
	hasChild := map[string]bool{}
	for _, v := range set {
		if parts := strings.SplitN(strings.TrimPrefix(v, TypePrefix), "/", 2); len(parts) == 2 {
			hasChild[parts[0]] = true
		}
	}
	for _, v := range set {
		name := strings.TrimPrefix(v, TypePrefix)
		shown = append(shown, name)
		parts := strings.SplitN(name, "/", 2)
		if len(parts) == 2 {
			found := false
			for _, l := range meta.Labels {
				if !l.IsGroup && lowerEq(l.ParentName, parts[0]) && lowerEq(l.Name, parts[1]) {
					add(l)
					found = true
					break
				}
			}
			if !found {
				return nil, nil, fmt.Errorf("Linear 团队 %s 的 label 组「%s」里没有 label「%s」", meta.Key, parts[0], parts[1])
			}
			continue
		}
		if l, ok := meta.LabelByName(parts[0]); ok {
			add(l)
			continue
		}
		if linearIsGroup(meta, parts[0]) {
			if hasChild[parts[0]] {
				continue
			}
			return nil, nil, fmt.Errorf("「%s」在 Linear 团队 %s 里是 label 组，不能直接打：给它的子类（%s/<子类>）", parts[0], meta.Key, parts[0])
		}
		return nil, nil, fmt.Errorf("Linear 团队 %s 里没有 label「%s」", meta.Key, parts[0])
	}
	return out, shown, nil
}

func linearIsGroup(meta *LinearTeamMeta, name string) bool {
	for _, l := range meta.Labels {
		if l.IsGroup && lowerEq(l.Name, name) {
			return true
		}
	}
	return false
}

// isLinearModuleLabel: whether l is one of the project's module labels (a parent's label, or a label inside a
// parent's group).
func isLinearModuleLabel(l LinearLabel, types *Types) bool {
	if types == nil || l.IsGroup {
		return false
	}
	for _, p := range types.Parents {
		if lowerEq(l.Name, p.Name) || lowerEq(l.ParentName, p.Name) {
			return true
		}
	}
	return false
}

// LinearType leaves the issue carrying exactly the module labels of values, in one issueUpdate; stage and kind
// labels are not touched.
func LinearType(lc *LinearClient, docs string, r spec.IssueRef, values []string) ([]string, error) {
	key, err := linearKeyOf(r)
	if err != nil {
		return nil, err
	}
	tracker := ReadTracker(docs)
	types, err := ParseTypes(tracker)
	if err != nil {
		return nil, err
	}
	meta, err := teamMetaOf(lc, tracker)
	if err != nil {
		return nil, err
	}
	want, shown, err := linearModuleLabels(meta, types, values)
	if err != nil {
		return nil, err
	}
	it, err := lc.Issue(key)
	if err != nil {
		return nil, err
	}
	sm, _ := ParseStageMap(tracker)
	stageIDs := meta.StageGroupLabelIDs(sm)
	group := LinearKindGroup(tracker)
	add, remove := labelDiff(it.Labels, want, func(l LinearLabel) bool {
		return !stageIDs[l.ID] && !isLinearKindLabel(l, group) && isLinearModuleLabel(l, types)
	})
	if err := applyLabelDiff(lc, key, add, remove); err != nil {
		return nil, err
	}
	return shown, nil
}

// ---------- backlog ----------

// LinearBacklogRow is an issue the weekly triage should look at, on a Linear project.
type LinearBacklogRow struct {
	Number    string   `json:"number"`
	Title     string   `json:"title"`
	Labels    []string `json:"labels"`
	CreatedAt *string  `json:"createdAt"`
}

// LinearBacklog are the team's open issues in the backlog stage, oldest first, at most limit. One whose newest
// comment is identified via <docs>/raw/issues/<key>.json (or carries a legacy idea-loop marker/prefix, or was
// written by the key's own user for older unmarked comments), says 「还要你补」, and has not been updated since
// (up to a minute after the comment, which the comment itself may cause) is left out and does not use up the limit.
func LinearBacklog(lc *LinearClient, docs string, limit int) ([]LinearBacklogRow, error) {
	tracker := ReadTracker(docs)
	sm, err := ParseStageMap(tracker)
	if err != nil {
		return nil, err
	}
	teamKey, err := LinearTeamKey(tracker)
	if err != nil {
		return nil, err
	}
	all, err := lc.OpenIssues(teamKey)
	if err != nil {
		return nil, err
	}
	var waiting []LinearIssue
	for _, it := range all {
		match, err := matchLinearStage(sm, docs, it.Identifier, it.StateName, it.LabelNames())
		if err != nil {
			return nil, err
		}
		if match.Stage == "backlog" {
			waiting = append(waiting, it)
		}
	}
	sort.SliceStable(waiting, func(a, b int) bool {
		if waiting[a].CreatedAt != waiting[b].CreatedAt {
			return waiting[a].CreatedAt < waiting[b].CreatedAt
		}
		return waiting[a].Number < waiting[b].Number
	})
	var me *LinearViewer
	out := []LinearBacklogRow{}
	for _, it := range waiting {
		if len(out) >= limit {
			break
		}
		comments, err := lc.Comments(it.ID)
		if err != nil {
			return nil, err
		}
		var last *LinearComment
		if len(comments) > 0 {
			last = &comments[len(comments)-1]
		}
		if last != nil && strings.Contains(last.Body, "还要你补") {
			idx, _ := ReadCommentIndex(docs, it.Identifier)
			byIdeaLoop := idx.Has(last.ID) || IsIdeaLoopComment(last.Body)
			if !byIdeaLoop && last.User != nil {
				if me == nil {
					v, err := lc.Viewer()
					if err != nil {
						return nil, err
					}
					me = &v
				}
				byIdeaLoop = last.User.ID == me.ID
			}
			if byIdeaLoop {
				upd, e1 := time.Parse(time.RFC3339, it.UpdatedAt)
				cr, e2 := time.Parse(time.RFC3339, last.CreatedAt)
				if e1 == nil && e2 == nil && upd.Sub(cr) <= minute {
					continue
				}
			}
		}
		created := it.CreatedAt
		out = append(out, LinearBacklogRow{Number: it.Identifier, Title: it.Title, Labels: it.LabelNames(), CreatedAt: &created})
	}
	return out, nil
}

// ---------- labels (read only) ----------

// LinearLabelGroup is one label group of a team with its labels.
type LinearLabelGroup struct {
	Name   string   `json:"name"`
	Labels []string `json:"labels"`
}

// LinearTeamReport is what `labels --linear` prints for a team. Nothing is created or deleted.
type LinearTeamReport struct {
	Team                  LinearTeam         `json:"team"`
	TriageEnabled         bool               `json:"triageEnabled"`
	AutoCloseParentIssues *bool              `json:"autoCloseParentIssues"`
	States                []LinearStateName  `json:"states"`
	Groups                []LinearLabelGroup `json:"groups"`
	Labels                []string           `json:"labels"`
	Missing               []string           `json:"missing"`
}

// LinearStateName is a workflow state as `labels --linear` prints it.
type LinearStateName struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// LinearTeamsReport is what `labels --linear` prints when no team is known yet.
type LinearTeamsReport struct {
	Teams []LinearTeam `json:"teams"`
}

// LinearLabels reads, without writing anything: the teams the key sees when no team is known (team "" and the
// project's ISSUE_TRACKER.md names none), or the team's states, label groups, settings, and the names the
// project's stage map and 「分类 label」 use that the team lacks.
func LinearLabels(lc *LinearClient, docs, team string) (any, error) {
	tracker := ReadTracker(docs)
	if team == "" {
		team, _ = LinearTeamKey(tracker)
	}
	if team == "" {
		teams, err := lc.Teams()
		if err != nil {
			return nil, err
		}
		return LinearTeamsReport{Teams: teams}, nil
	}
	meta, err := lc.TeamMeta(team)
	if err != nil {
		return nil, err
	}
	rep := LinearTeamReport{
		Team: LinearTeam{Key: meta.Key, Name: meta.Name}, TriageEnabled: meta.TriageEnabled,
		AutoCloseParentIssues: meta.AutoCloseParentIssues, States: []LinearStateName{},
		Groups: []LinearLabelGroup{}, Labels: []string{}, Missing: LinearMissingNames(tracker, meta),
	}
	for _, st := range meta.States {
		rep.States = append(rep.States, LinearStateName{Name: st.Name, Type: st.Type})
	}
	idx := map[string]int{}
	for _, l := range meta.Labels {
		if l.IsGroup {
			if _, ok := idx[l.Name]; !ok {
				idx[l.Name] = len(rep.Groups)
				rep.Groups = append(rep.Groups, LinearLabelGroup{Name: l.Name, Labels: []string{}})
			}
		}
	}
	for _, l := range meta.Labels {
		if l.IsGroup {
			continue
		}
		if l.ParentName != "" {
			i, ok := idx[l.ParentName]
			if !ok {
				i = len(rep.Groups)
				idx[l.ParentName] = i
				rep.Groups = append(rep.Groups, LinearLabelGroup{Name: l.ParentName, Labels: []string{}})
			}
			rep.Groups[i].Labels = append(rep.Groups[i].Labels, l.Name)
			continue
		}
		rep.Labels = append(rep.Labels, l.Name)
	}
	return rep, nil
}

// LinearMissingNames are the states, labels and label groups ISSUE_TRACKER.md names (the stage map, the kind group
// and kinds, the module categories) that the team does not have, one line each.
func LinearMissingNames(md string, meta *LinearTeamMeta) []string {
	out := []string{}
	seen := map[string]bool{}
	miss := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if sm, err := ParseStageMap(md); err == nil && sm != nil && PlatformOf(md) == "linear" {
		for _, s := range States {
			r := sm.Rules[s]
			if r.Unused {
				continue
			}
			for i, e := range append([]PlatformExpr{r.Write}, r.Also...) {
				col := "写成"
				if i > 0 {
					col = "也认作"
				}
				if _, ok := meta.StateByName(e.State); !ok && e.State != "" {
					miss(fmt.Sprintf("状态「%s」（对照表 %s 的%s）", e.State, s, col))
				}
				if !isClosedStage(s) && e.Label != "" {
					if _, ok := meta.LabelByName(e.Label); !ok {
						miss(fmt.Sprintf("label「%s」（对照表 %s 的%s）", e.Label, s, col))
					}
				}
			}
		}
	}
	group := LinearKindGroup(md)
	if group != "" && !linearIsGroup(meta, group) {
		miss(fmt.Sprintf("label 组「%s」（分类 label 的类型）", group))
	}
	if group != "" || strings.Contains(md, "## "+TypesHeading) {
		for _, k := range Kinds {
			if k == RolloutKind {
				continue
			}
			if _, ok := linearKindLabel(meta, group, k); !ok {
				miss(fmt.Sprintf("label「%s」（分类 label 的类型）", LinearKindLabelName(k)))
			}
		}
	}
	if types, err := ParseTypes(md); err == nil && types != nil {
		for _, p := range types.Parents {
			_, isLabel := meta.LabelByName(p.Name)
			if !isLabel && !linearIsGroup(meta, p.Name) {
				miss(fmt.Sprintf("label「%s」（分类 label 的模块）", p.Name))
			}
			for _, c := range p.Children {
				found := false
				for _, l := range meta.Labels {
					if !l.IsGroup && lowerEq(l.ParentName, p.Name) && lowerEq(l.Name, c.Name) {
						found = true
					}
				}
				if !found {
					miss(fmt.Sprintf("label「%s」（分类 label 的模块，在组「%s」里）", c.Name, p.Name))
				}
			}
		}
	}
	return out
}
