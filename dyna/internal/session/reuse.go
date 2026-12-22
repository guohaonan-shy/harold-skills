package session

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/console"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

func issueKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		for i, p := range parts {
			if (p == "issues" || p == "issue") && i+1 < len(parts) {
				raw = parts[i+1]
				break
			}
		}
	}
	raw = strings.TrimPrefix(raw, "#")
	if n, err := strconv.Atoi(raw); err == nil {
		return strconv.Itoa(n)
	}
	return strings.ToUpper(raw)
}

func openProject(d Deps, c console.Console, o console.OpenOptions, project string) (console.Opened, error) {
	if project == "" || o.Issue == "" {
		if err := projectWorkspace(d, &o, project); err != nil {
			return console.Opened{}, err
		}
		return c.Open(o)
	}
	if o.Repo != "" {
		return console.Opened{}, fmt.Errorf("--repo 和 --project 只给一个")
	}
	ws, err := home.SessionWorkspace(project, d.env())
	if err != nil {
		return console.Opened{}, err
	}
	if err := projectWorkspace(d, &o, project); err != nil {
		return console.Opened{}, err
	}
	list, err := c.List("", 0)
	if err != nil {
		return console.Opened{}, err
	}
	key := issueKey(o.Issue)
	repoName := project
	for _, p := range home.Projects(d.env()) {
		if p.Name == project {
			repoName = p.Repo[strings.LastIndex(p.Repo, "/")+1:]
			break
		}
	}
	var matches []console.Workspace
	for _, w := range list {
		if !home.SameRepository(w.Path, ws.Repo) {
			continue
		}
		titleMatch := strings.HasPrefix(w.Title, repoName+"#"+key+" ")
		if ws.MultiRepo && home.BranchProject(ws.Repo, w.Branch) != project && !titleMatch {
			continue
		}
		if issueKey(w.Issue) != key && !(w.Issue == "" && titleMatch) {
			continue
		}
		matches = append(matches, w)
	}
	if len(matches) > 1 {
		return console.Opened{}, fmt.Errorf("项目 %s 的 #%s 有多个未归档工作区，请清理到只留一个再重跑", project, key)
	}
	if len(matches) == 1 {
		res := console.Opened{Workspace: matches[0], Reused: true}
		if o.Prompt != "" {
			s, err := c.Chat(console.ChatOptions{Workspace: res.Workspace.Path, Prompt: o.Prompt, Agent: o.Agent, Model: o.Model, Effort: o.Effort})
			if err != nil {
				return res, err
			}
			res.Session = &s
		}
		if o.Group != "" || o.Title != "" {
			w, err := c.Set(res.Workspace.Path, o.Group, o.Title)
			if err != nil {
				sid := ""
				if res.Session != nil {
					sid = "，会话 " + res.Session.ID
				}
				return res, fmt.Errorf("工作区 %s%s 已复用，归位失败：%w", res.Workspace.Path, sid, err)
			}
			res.Workspace = w
		}
		return res, nil
	}
	branch, err := home.ExistingIssueBranch(ws.Repo, project, key, ws.MultiRepo)
	if err != nil {
		return console.Opened{}, err
	}
	if branch != "" {
		o.Branch = strings.TrimPrefix(branch, "origin/")
		o.Repo = ws.Repo
		if ws.MultiRepo {
			o.Base = ws.Base
		}
	}
	if ws.MultiRepo {
		if err := home.Bind(o.Branch, project, d.env()); err != nil {
			return console.Opened{}, err
		}
	}
	return c.Open(o)
}
