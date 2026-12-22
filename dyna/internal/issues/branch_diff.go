package issues

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/repos"
	"github.com/spf13/cobra"
)

type branchDiffFile struct {
	Path      string `json:"path"`
	Change    string `json:"change"`
	Added     int    `json:"added"`
	Deleted   int    `json:"deleted"`
	BaseLines int    `json:"baseLines"`
	RenameTo  string `json:"renameTo"`
}

type branchDiffHit struct {
	Branch string           `json:"branch"`
	Kind   string           `json:"kind"`
	Issue  any              `json:"issue"`
	Ahead  int              `json:"ahead"`
	Files  []branchDiffFile `json:"files"`
}

func branchDiffCommand(d Deps) *cobra.Command {
	c := leaf("branch-diff <docs> <file>...", "只读检查在途 issue / release 分支对目标文件的删除、重命名、重写与修改，输出 JSON（不拉取远端）", registry.CallerSession,
		"dyna issues read <docs> <号>", func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 {
				return fmt.Errorf("usage: dyna issues branch-diff <docs> <file>...")
			}
			s, err := d.open(cmd, "branch-diff", args[0], "")
			if err != nil {
				return err
			}
			dir, _ := cmd.Flags().GetString("dir")
			if dir == "" {
				dir, err = os.Getwd()
				if err != nil {
					return err
				}
			}
			git := d.runGit(dir)
			repo, _ := cmd.Flags().GetString("repo")
			base, err := branchDiffBase(s, git, repo)
			if err != nil {
				return err
			}
			base = "origin/" + base
			if _, err := git([]string{"rev-parse", "--verify", base + "^{commit}"}); err != nil {
				return fmt.Errorf("远端基准分支 %s 不存在：%w", base, err)
			}
			paths := map[string]bool{}
			for _, p := range args[1:] {
				p = filepath.ToSlash(filepath.Clean(p))
				if p == "." || filepath.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../") {
					return fmt.Errorf("目标文件须为相对仓库根的路径：%s", p)
				}
				paths[p] = true
			}
			open, err := branchDiffOpenIssues(s)
			if err != nil {
				return fmt.Errorf("查询开着 issue 列表失败：%w", err)
			}
			exclude, _ := cmd.Flags().GetString("exclude-issue")
			if exclude != "" {
				r, err := parseSessionIssueRef(exclude)
				if err != nil {
					return err
				}
				delete(open, strings.ToUpper(r.String()))
			}
			refs, err := git([]string{"for-each-ref", "--sort=refname", "--format=%(refname:short)", "refs/remotes/origin/"})
			if err != nil {
				return err
			}
			hits := []branchDiffHit{}
			for _, branch := range strings.Fields(refs) {
				kind, key := "", ""
				var issue any
				if strings.HasPrefix(branch, "origin/release/") {
					kind = "release"
				} else if m := branchDiffIssueRE.FindStringSubmatch(branch); m != nil {
					key = strings.ToUpper(m[1])
					if !open[key] {
						continue
					}
					kind = "issue"
					if n, err := strconv.Atoi(key); err == nil {
						issue = n
					} else {
						issue = key
					}
				} else {
					continue
				}
				if branch == base {
					continue
				}
				raw, err := git([]string{"rev-list", "--count", base + ".." + branch})
				if err != nil {
					return fmt.Errorf("检查 %s 领先提交失败：%w", branch, err)
				}
				ahead, err := strconv.Atoi(strings.TrimSpace(raw))
				if err != nil {
					return err
				}
				if ahead == 0 {
					continue
				}
				files, err := branchDiffFiles(git, base, branch, paths)
				if err != nil {
					return fmt.Errorf("比较 %s 失败：%w", branch, err)
				}
				if len(files) > 0 {
					hits = append(hits, branchDiffHit{branch, kind, issue, ahead, files})
				}
			}
			s.json(struct {
				Base     string          `json:"base"`
				Branches []branchDiffHit `json:"branches"`
			}{base, hits})
			return nil
		})
	c.Flags().String("repo", "", "覆盖目标代码仓库 owner/repo（多仓库时选择对应主分支）")
	c.Flags().String("dir", "", "git 工作目录，默认当前目录")
	c.Flags().String("exclude-issue", "", "排除本 issue 自身分支（数字号或 KEY-123）")
	return c
}

var branchDiffIssueRE = regexp.MustCompile(`^origin/issue/([0-9]+|[A-Za-z][A-Za-z0-9]*-[0-9]+)-.+$`)

func branchDiffBase(s *session, git GH, override string) (string, error) {
	rs, err := repos.Read(s.docs)
	if err != nil {
		return "", err
	}
	repo := override
	if repo == "" {
		remote, err := git([]string{"remote", "get-url", "origin"})
		if err != nil {
			return "", fmt.Errorf("读取 origin 仓库失败：%w", err)
		}
		repo, err = (repos.Repo{Slug: strings.TrimSpace(remote)}).GitHubRepo()
		if err != nil {
			return "", err
		}
	}
	for _, r := range rs {
		slug, err := r.GitHubRepo()
		if err != nil {
			return "", err
		}
		if strings.EqualFold(slug, repo) {
			return r.Branch, nil
		}
	}
	if len(rs) > 0 {
		return "", fmt.Errorf("仓库 %s 不在 ISSUE_TRACKER.md 的仓库表中", repo)
	}
	return resolveProjectMainBranch(s.gh, s.docs, repo, true)
}

func branchDiffOpenIssues(s *session) (map[string]bool, error) {
	open := map[string]bool{}
	if s.linear {
		team, err := LinearTeamKey(ReadTracker(s.docs))
		if err != nil {
			return nil, err
		}
		lc, err := s.linearClient()
		if err != nil {
			return nil, err
		}
		rows, err := lc.OpenIssues(team)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			open[strings.ToUpper(r.Identifier)] = true
		}
	} else {
		rows, err := OpenIssues(s.gh, s.project.Repo)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.Open {
				open[strconv.Itoa(r.Number)] = true
			}
		}
	}
	return open, nil
}

func branchDiffFiles(git GH, base, branch string, paths map[string]bool) ([]branchDiffFile, error) {
	comparison := base + "..." + branch
	status, err := git([]string{"diff", "--name-status", "-z", "--find-renames", comparison, "--"})
	if err != nil {
		return nil, err
	}
	numstat, err := git([]string{"diff", "--numstat", "-z", "--find-renames", comparison, "--"})
	if err != nil {
		return nil, err
	}
	stats := map[string][2]int{}
	binary := map[string]bool{}
	parts := strings.Split(strings.TrimSuffix(numstat, "\x00"), "\x00")
	for i := 0; i < len(parts) && parts[i] != ""; i++ {
		fields := strings.SplitN(parts[i], "\t", 3)
		if len(fields) != 3 {
			return nil, fmt.Errorf("无法解析 git numstat：%q", parts[i])
		}
		path := fields[2]
		if path == "" {
			if i+2 >= len(parts) {
				return nil, fmt.Errorf("git numstat 重命名记录不完整")
			}
			path = parts[i+1]
			i += 2
		}
		added, deleted := 0, 0
		binary[path] = fields[0] == "-" || fields[1] == "-"
		if fields[0] != "-" && fields[1] != "-" {
			added, err = strconv.Atoi(fields[0])
			if err != nil {
				return nil, err
			}
			deleted, err = strconv.Atoi(fields[1])
			if err != nil {
				return nil, err
			}
		}
		stats[path] = [2]int{added, deleted}
	}
	var files []branchDiffFile
	parts = strings.Split(strings.TrimSuffix(status, "\x00"), "\x00")
	for i := 0; i < len(parts) && parts[i] != ""; {
		if i+1 >= len(parts) {
			return nil, fmt.Errorf("git 文件状态记录不完整")
		}
		code, path := parts[i], parts[i+1]
		i += 2
		file := branchDiffFile{Path: path, Change: "modified", Added: stats[path][0], Deleted: stats[path][1]}
		if strings.HasPrefix(code, "R") || strings.HasPrefix(code, "C") {
			if i >= len(parts) {
				return nil, fmt.Errorf("git 重命名记录不完整")
			}
			file.RenameTo = parts[i]
			i++
		}
		if !paths[path] {
			continue
		}
		tree, err := git([]string{"ls-tree", "-z", base, "--", ":(top,literal)" + path})
		if err != nil {
			return nil, err
		}
		if tree != "" && !binary[path] {
			content, err := git([]string{"show", base + ":" + path})
			if err != nil {
				return nil, err
			}
			if !strings.ContainsRune(content, 0) {
				file.BaseLines = strings.Count(content, "\n")
				if content != "" && !strings.HasSuffix(content, "\n") {
					file.BaseLines++
				}
			}
		}
		switch {
		case code == "D":
			file.Change = "deleted"
		case strings.HasPrefix(code, "R"):
			file.Change = "renamed"
		case code == "M" && file.BaseLines > 0 && file.Deleted*2 >= file.BaseLines:
			file.Change = "rewritten"
		}
		files = append(files, file)
	}
	return files, nil
}
