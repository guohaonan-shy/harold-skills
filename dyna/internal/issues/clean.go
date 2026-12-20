package issues

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// CommentRecord is one idea-loop comment tracked in <docs>/raw/issues/<issue>.json.
type CommentRecord struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
}

// CommentIndex is the per-issue JSON index in <docs>/raw/issues/<issue>.json,
// holding idea-loop comment IDs and an optional home-local Linear stage.
type CommentIndex struct {
	Stage    string          `json:"stage,omitempty"`
	Comments []CommentRecord `json:"comments"`
}

// Has reports whether id is present in the index.
func (idx CommentIndex) Has(id string) bool {
	if id == "" {
		return false
	}
	for _, c := range idx.Comments {
		if c.ID == id {
			return true
		}
	}
	return false
}

// CommentIndexPath returns the home JSON index path for an issue's idea-loop comment IDs.
func CommentIndexPath(docs, issueKey string) string {
	return filepath.Join(docs, "raw", "issues", issueKey+".json")
}

// IssueNotePath returns the home private Markdown note path for an issue.
func IssueNotePath(docs, issueKey string) string {
	return filepath.Join(docs, "raw", "issues", issueKey+".md")
}

// ReadCommentIndex reads <docs>/raw/issues/<issueKey>.json. A missing file returns an empty index.
func ReadCommentIndex(docs, issueKey string) (CommentIndex, error) {
	empty := CommentIndex{Comments: []CommentRecord{}}
	if docs == "" || issueKey == "" {
		return empty, nil
	}
	b, err := os.ReadFile(CommentIndexPath(docs, issueKey))
	if err != nil {
		if os.IsNotExist(err) {
			return empty, nil
		}
		return empty, err
	}
	var idx CommentIndex
	if err := json.Unmarshal(b, &idx); err != nil {
		return empty, fmt.Errorf("评论索引 %s 读不懂：%v", CommentIndexPath(docs, issueKey), err)
	}
	if idx.Comments == nil {
		idx.Comments = []CommentRecord{}
	}
	return idx, nil
}

// WriteCommentIndex writes idx to <docs>/raw/issues/<issueKey>.json, creating parent directories as needed.
func WriteCommentIndex(docs, issueKey string, idx CommentIndex) error {
	if docs == "" || issueKey == "" {
		return nil
	}
	if idx.Comments == nil {
		idx.Comments = []CommentRecord{}
	}
	p := CommentIndexPath(docs, issueKey)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(Dump(idx)+"\n"), 0o644)
}

// ReadLocalStage reads the home-local stage recorded in <docs>/raw/issues/<issueKey>.json.
// A missing file returns an empty string without error; corrupted JSON returns an error.
func ReadLocalStage(docs, issueKey string) (string, error) {
	idx, err := ReadCommentIndex(docs, issueKey)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(idx.Stage), nil
}

// WriteLocalStage updates the home-local stage in <docs>/raw/issues/<issueKey>.json while preserving comments.
// Passing an empty stage clears it without creating a new file when none exists.
func WriteLocalStage(docs, issueKey, stage string) error {
	if docs == "" || issueKey == "" {
		return nil
	}
	stage = strings.TrimSpace(stage)
	if stage == "" {
		if _, err := os.Stat(CommentIndexPath(docs, issueKey)); os.IsNotExist(err) {
			return nil
		}
	}
	idx, err := ReadCommentIndex(docs, issueKey)
	if err != nil {
		return err
	}
	if strings.TrimSpace(idx.Stage) == stage {
		return nil
	}
	idx.Stage = stage
	return WriteCommentIndex(docs, issueKey, idx)
}

// RecordComment appends a comment ID to <docs>/raw/issues/<issueKey>.json when id is non-empty and not already present.
func RecordComment(docs, issueKey, id, createdAt string) error {
	if docs == "" || issueKey == "" || id == "" {
		return nil
	}
	idx, err := ReadCommentIndex(docs, issueKey)
	if err != nil {
		return err
	}
	if idx.Has(id) {
		return nil
	}
	if createdAt == "" {
		createdAt = time.Now().UTC().Format(time.RFC3339)
	}
	idx.Comments = append(idx.Comments, CommentRecord{ID: id, CreatedAt: createdAt})
	return WriteCommentIndex(docs, issueKey, idx)
}

func pruneCommentIndex(docs, issueKey string, idx CommentIndex, removed map[string]bool) error {
	if docs == "" || issueKey == "" || len(removed) == 0 {
		return nil
	}
	kept := make([]CommentRecord, 0, len(idx.Comments))
	changed := false
	for _, c := range idx.Comments {
		if removed[c.ID] {
			changed = true
			continue
		}
		kept = append(kept, c)
	}
	if !changed {
		return nil
	}
	idx.Comments = kept
	return WriteCommentIndex(docs, issueKey, idx)
}

var ghCommentIDRe = regexp.MustCompile(`#issuecomment-(\d+)\b`)

func githubCommentRESTID(rawURL string) string {
	if m := ghCommentIDRe.FindStringSubmatch(rawURL); m != nil {
		return m[1]
	}
	return ""
}

type ghComment struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
}

func githubComments(gh GH, n int) ([]ghComment, error) {
	raw, err := gh([]string{"issue", "view", fmt.Sprint(n), "--json", "comments"})
	if err != nil {
		return nil, err
	}
	var v struct {
		Comments []ghComment `json:"comments"`
	}
	if err := decode(raw, &v); err != nil {
		return nil, err
	}
	return v.Comments, nil
}

func deleteGitHubComment(gh GH, id string) error {
	_, err := gh([]string{"api", "-X", "DELETE", fmt.Sprintf("repos/{owner}/{repo}/issues/comments/%s", id)})
	return err
}

func isLinearNotFound(err error) bool {
	if err == nil {
		return false
	}
	if IsNotFound(err) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") || strings.Contains(msg, "不存在")
}

func collectSupersedeIDs(idx CommentIndex, remoteIDs []string, excludeID string) []string {
	seen := map[string]bool{}
	var targets []string
	add := func(id string) {
		if id == "" || id == excludeID || seen[id] {
			return
		}
		seen[id] = true
		targets = append(targets, id)
	}
	for _, c := range idx.Comments {
		add(c.ID)
	}
	for _, id := range remoteIDs {
		add(id)
	}
	return targets
}

func deleteTargetIDs(docs, issueKey string, idx CommentIndex, targets []string, del func(string) error, notFound func(error) bool, prefix string) (int, error) {
	deleted := 0
	removed := map[string]bool{}
	var failed []string
	for _, id := range targets {
		if err := del(id); err != nil {
			if notFound(err) {
				removed[id] = true
				continue
			}
			failed = append(failed, fmt.Sprintf("%s（%v）", id, err))
			continue
		}
		deleted++
		removed[id] = true
	}
	if err := pruneCommentIndex(docs, issueKey, idx, removed); err != nil {
		return deleted, err
	}
	if len(failed) > 0 {
		return deleted, fmt.Errorf("%s删除旧评论失败（%d/%d 条未删除：%s）；可重跑 `dyna issues clean` 补删",
			prefix, len(failed), len(targets), strings.Join(failed, "；"))
	}
	return deleted, nil
}

// SupersedeGitHubComments deletes all previously indexed or legacy-marked idea-loop comments on GitHub issue n
// except excludeID, updating <docs>/raw/issues/<n>.json. Human-written comments are never deleted.
func SupersedeGitHubComments(gh GH, docs string, n int, excludeID string) (int, error) {
	issueKey := strconv.Itoa(n)
	idx, err := ReadCommentIndex(docs, issueKey)
	if err != nil {
		return 0, fmt.Errorf("新评论已发出，但读取评论索引失败（%v）；可重跑 `dyna issues clean` 补删", err)
	}
	comments, err := githubComments(gh, n)
	if err != nil {
		return 0, fmt.Errorf("新评论已发出，但读取旧评论失败（%v）；可重跑 `dyna issues clean` 补删", err)
	}
	var legacyIDs []string
	for _, c := range comments {
		if IsIdeaLoopComment(c.Body) {
			if id := githubCommentRESTID(c.URL); id != "" {
				legacyIDs = append(legacyIDs, id)
			}
		}
	}
	targets := collectSupersedeIDs(idx, legacyIDs, excludeID)
	if len(targets) == 0 {
		return 0, nil
	}
	return deleteTargetIDs(docs, issueKey, idx, targets, func(id string) error {
		return deleteGitHubComment(gh, id)
	}, IsNotFound, "新评论已发出，但")
}

// SupersedeLinearComments deletes all previously indexed or legacy-marked idea-loop comments on a Linear issue
// except excludeID, updating <docs>/raw/issues/<issueKey>.json. Human-written comments are never deleted.
func SupersedeLinearComments(lc *LinearClient, docs, issueKey, excludeID string) (int, error) {
	idx, err := ReadCommentIndex(docs, issueKey)
	if err != nil {
		return 0, fmt.Errorf("新评论已发出，但读取评论索引失败（%v）；可重跑 `dyna issues clean` 补删", err)
	}
	comments, err := lc.Comments(issueKey)
	if err != nil {
		return 0, fmt.Errorf("新评论已发出，但读取旧评论失败（%v）；可重跑 `dyna issues clean` 补删", err)
	}
	var legacyIDs []string
	for _, c := range comments {
		if IsIdeaLoopComment(c.Body) && c.ID != "" {
			legacyIDs = append(legacyIDs, c.ID)
		}
	}
	targets := collectSupersedeIDs(idx, legacyIDs, excludeID)
	if len(targets) == 0 {
		return 0, nil
	}
	return deleteTargetIDs(docs, issueKey, idx, targets, lc.DeleteComment, isLinearNotFound, "新评论已发出，但")
}

type cleanCandidate struct {
	id        string
	createdAt string
}

func selectCleanTargets(idx CommentIndex, remote []cleanCandidate, all bool) []string {
	sort.SliceStable(remote, func(a, b int) bool { return remote[a].createdAt < remote[b].createdAt })
	keepID := ""
	if !all && len(remote) > 0 {
		keepID = remote[len(remote)-1].id
	}
	remoteIDs := make([]string, 0, len(remote))
	for _, c := range remote {
		remoteIDs = append(remoteIDs, c.id)
	}
	return collectSupersedeIDs(idx, remoteIDs, keepID)
}

// CleanGitHubComments deletes idea-loop comments (tracked in <docs>/raw/issues/<n>.json or carrying legacy markers)
// on GitHub issue n. By default it keeps the newest idea-loop comment; with all=true it deletes all of them.
// Human-written comments are never deleted.
func CleanGitHubComments(gh GH, docs string, n int, all bool) (int, error) {
	issueKey := strconv.Itoa(n)
	idx, err := ReadCommentIndex(docs, issueKey)
	if err != nil {
		return 0, err
	}
	comments, err := githubComments(gh, n)
	if err != nil {
		return 0, err
	}
	var matched []cleanCandidate
	for _, c := range comments {
		id := githubCommentRESTID(c.URL)
		if id == "" {
			continue
		}
		if idx.Has(id) || IsIdeaLoopComment(c.Body) {
			matched = append(matched, cleanCandidate{id: id, createdAt: c.CreatedAt})
		}
	}
	targets := selectCleanTargets(idx, matched, all)
	if len(targets) == 0 {
		return 0, nil
	}
	return deleteTargetIDs(docs, issueKey, idx, targets, func(id string) error {
		return deleteGitHubComment(gh, id)
	}, IsNotFound, "")
}

// CleanLinearComments deletes idea-loop comments (tracked in <docs>/raw/issues/<key>.json or carrying legacy markers)
// on a Linear issue. By default it keeps the newest idea-loop comment; with all=true it deletes all of them.
// Human-written comments are never deleted.
func CleanLinearComments(lc *LinearClient, docs string, r spec.IssueRef, all bool) (int, error) {
	key, err := linearKeyOf(r)
	if err != nil {
		return 0, err
	}
	idx, err := ReadCommentIndex(docs, key)
	if err != nil {
		return 0, err
	}
	comments, err := lc.Comments(key)
	if err != nil {
		return 0, err
	}
	var matched []cleanCandidate
	for _, c := range comments {
		if c.ID == "" {
			continue
		}
		if idx.Has(c.ID) || IsIdeaLoopComment(c.Body) {
			matched = append(matched, cleanCandidate{id: c.ID, createdAt: c.CreatedAt})
		}
	}
	targets := selectCleanTargets(idx, matched, all)
	if len(targets) == 0 {
		return 0, nil
	}
	return deleteTargetIDs(docs, key, idx, targets, lc.DeleteComment, isLinearNotFound, "")
}

func cleanCommand(d Deps) *cobra.Command {
	c := leaf("clean <docs> <n>", "删除 #n 上旧的 idea-loop 评论（默认保留最新一条，--all 全部删除；按 home 索引与历史旧标记识别，绝不删除人手写评论；GitHub 调 REST DELETE，Linear 调 commentDelete）", registry.CallerSession,
		"dyna issues read <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "clean", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return fmt.Errorf("usage: dyna issues clean <docs> <issue 号> [--all]")
			}
			all, _ := cmd.Flags().GetBool("all")
			if s.linear {
				r, err := ref(args[1], "issue")
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				deleted, err := CleanLinearComments(lc, s.docs, r, all)
				if err != nil {
					return err
				}
				if deleted == 0 {
					s.println(fmt.Sprintf("%s: 没有可清理的旧 idea-loop 评论", r.Key))
					return nil
				}
				s.println(fmt.Sprintf("%s: 已删除 %d 条 idea-loop 评论", r.Key, deleted))
				return nil
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			deleted, err := CleanGitHubComments(s.gh, s.docs, n, all)
			if err != nil {
				return err
			}
			if deleted == 0 {
				s.println(fmt.Sprintf("#%d: 没有可清理的旧 idea-loop 评论", n))
				return nil
			}
			s.println(fmt.Sprintf("#%d: 已删除 %d 条 idea-loop 评论", n, deleted))
			return nil
		})
	c.Flags().Bool("all", false, "连最新一条 idea-loop 评论也一起删除（仍不删除人手写评论）")
	return c
}
