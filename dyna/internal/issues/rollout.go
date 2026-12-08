package issues

// A rollout parent is a parent issue labelled `kind:rollout`: a new version going out to production step by step
// (its sub-issues are the steps; one with none is not one, so none is opened without and `kind` refuses to make one). While it is open, every other open issue of the repository that sits in a GitHub
// Project the rollout parent sits in is blocked by it (GitHub's own "blocked by"), so the dispatch, which already
// skips an issue an open issue blocks, hands none of them out. The block is made when the rollout parent is opened
// (NewRollout) and made up for every reconcile round (BlockForRollouts: what joined the Project since). Closing the
// rollout parent frees them: GitHub counts only open blockers. The relation stays as a record, nothing removes it.

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// RolloutKind is the `kind:` value of a rollout parent.
const RolloutKind = "rollout"

// Project is a GitHub Project (the new one, "ProjectV2").
type Project struct {
	ID     string `json:"id"`
	Number int    `json:"number"`
	Title  string `json:"title"`
}

// graphql runs a GraphQL query through `gh api graphql` and decodes its data into into. String variables go in with
// -f, numbers with -F; any error GitHub reports fails the call.
func graphql(gh GH, query string, vars map[string]any, into any) error {
	args := []string{"api", "graphql", "-f", "query=" + query}
	names := make([]string, 0, len(vars))
	for k := range vars {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		switch v := vars[k].(type) {
		case int:
			args = append(args, "-F", fmt.Sprintf("%s=%d", k, v))
		default:
			args = append(args, "-f", fmt.Sprintf("%s=%v", k, v))
		}
	}
	out, err := gh(args)
	if err != nil {
		return err
	}
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := decode(out, &env); err != nil {
		return err
	}
	if len(env.Errors) > 0 {
		return fmt.Errorf("%s", env.Errors[0].Message)
	}
	if into == nil {
		return nil
	}
	return decode(string(env.Data), into)
}

const (
	queryProject  = `query($owner:String!,$number:Int!){repositoryOwner(login:$owner){... on ProjectV2Owner{projectV2(number:$number){id number title}}}}`
	queryProjects = `query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){issue(number:$number){projectItems(first:50){nodes{project{id number title}}}}}}`
	queryItems    = `query($project:ID!,$after:String){node(id:$project){... on ProjectV2{items(first:100,after:$after){pageInfo{hasNextPage endCursor}nodes{content{__typename ... on Issue{number repository{nameWithOwner}}}}}}}}`
	mutationAdd   = `mutation($project:ID!,$content:ID!){addProjectV2ItemById(input:{projectId:$project,contentId:$content}){item{id}}}`
)

// FindProject is Project number of owner (the repository's owner: a user or an organization).
func FindProject(gh GH, owner string, number int) (Project, error) {
	var r struct {
		Owner *struct {
			Project *Project `json:"projectV2"`
		} `json:"repositoryOwner"`
	}
	if err := graphql(gh, queryProject, map[string]any{"owner": owner, "number": number}, &r); err != nil {
		return Project{}, fmt.Errorf("找不到 %s 的 GitHub Project #%d：%v", owner, number, err)
	}
	if r.Owner == nil || r.Owner.Project == nil {
		return Project{}, fmt.Errorf("找不到 %s 的 GitHub Project #%d", owner, number)
	}
	return *r.Owner.Project, nil
}

func splitRepo(repo string) (owner, name string, err error) {
	i := strings.Index(repo, "/")
	if i <= 0 || i == len(repo)-1 {
		return "", "", fmt.Errorf("读不出仓库名「%s」", repo)
	}
	return repo[:i], repo[i+1:], nil
}

// ProjectsOf are the Projects issue n of repo sits in.
func ProjectsOf(gh GH, repo string, n int) ([]Project, error) {
	owner, name, err := splitRepo(repo)
	if err != nil {
		return nil, err
	}
	var r struct {
		Repository struct {
			Issue struct {
				Items struct {
					Nodes []struct {
						Project Project `json:"project"`
					} `json:"nodes"`
				} `json:"projectItems"`
			} `json:"issue"`
		} `json:"repository"`
	}
	if err := graphql(gh, queryProjects, map[string]any{"owner": owner, "name": name, "number": n}, &r); err != nil {
		return nil, err
	}
	var out []Project
	for _, node := range r.Repository.Issue.Items.Nodes {
		out = append(out, node.Project)
	}
	return out, nil
}

// ProjectIssues are the numbers of the issues of repo in the Project, every page of it: pull requests, draft cards
// and the issues of other repositories are left out.
func ProjectIssues(gh GH, projectID, repo string) ([]int, error) {
	var out []int
	after := ""
	for {
		vars := map[string]any{"project": projectID}
		if after != "" {
			vars["after"] = after
		}
		var r struct {
			Node struct {
				Items struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []struct {
						Content *struct {
							Type       string `json:"__typename"`
							Number     int    `json:"number"`
							Repository struct {
								NameWithOwner string `json:"nameWithOwner"`
							} `json:"repository"`
						} `json:"content"`
					} `json:"nodes"`
				} `json:"items"`
			} `json:"node"`
		}
		if err := graphql(gh, queryItems, vars, &r); err != nil {
			return nil, err
		}
		for _, node := range r.Node.Items.Nodes {
			c := node.Content
			if c != nil && c.Type == "Issue" && strings.EqualFold(c.Repository.NameWithOwner, repo) {
				out = append(out, c.Number)
			}
		}
		if !r.Node.Items.PageInfo.HasNextPage {
			return out, nil
		}
		after = r.Node.Items.PageInfo.EndCursor
	}
}

// AddToProject puts the issue (its GraphQL id) in the Project; one already in it stays where it is.
func AddToProject(gh GH, p Project, nodeID string) error {
	return graphql(gh, mutationAdd, map[string]any{"project": p.ID, "content": nodeID}, nil)
}

// blocking are the numbers of the issues #n blocks.
func blocking(gh GH, n int) (map[int]bool, error) {
	out := map[int]bool{}
	for page := 1; ; page++ {
		raw, err := gh([]string{"api", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/dependencies/blocking?per_page=%d&page=%d", n, pageSize, page)})
		if err != nil {
			return nil, err
		}
		var rows []restIssue
		if err := decode(raw, &rows); err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.Number] = true
		}
		if len(rows) < pageSize {
			return out, nil
		}
	}
}

// blockedByID makes #n blocked by the issue whose id is id.
func blockedByID(gh GH, n int, id int64) error {
	_, err := gh([]string{"api", "-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/dependencies/blocked_by", n), "-F", fmt.Sprintf("issue_id=%d", id)})
	return err
}

// IsRollout is true for an issue carrying `kind:rollout`.
func IsRollout(i Issue) bool { return contains(i.Labels, KindPrefix+RolloutKind) }

// BlockScope blocks, by rollout parent r, every open issue of its repository (open lists them) that sits in one of
// projects, except r itself, its sub-issues (and theirs: they are the rollout's own steps) and what r blocks
// already. An issue whose parent is not in the Project is blocked on its own; the parent is not pulled in. The
// issues of a Project are read once per run (items caches them by Project id). Returns the issues it blocked, the
// lower number first.
func BlockScope(gh GH, r Issue, projects []Project, open []Issue, items map[string][]int) ([]Issue, error) {
	own := map[int]bool{r.Number: true}
	for grew := true; grew; {
		grew = false
		for _, i := range open {
			if i.Parent != 0 && own[i.Parent] && !own[i.Number] {
				own[i.Number], grew = true, true
			}
		}
	}
	inScope := map[int]bool{}
	for _, p := range projects {
		nums, ok := items[p.ID]
		if !ok {
			var err error
			if nums, err = ProjectIssues(gh, p.ID, r.Repo); err != nil {
				return nil, err
			}
			items[p.ID] = nums
		}
		for _, n := range nums {
			inScope[n] = true
		}
	}
	var todo []Issue
	for _, i := range open {
		if inScope[i.Number] && !own[i.Number] {
			todo = append(todo, i)
		}
	}
	if len(todo) == 0 {
		return nil, nil
	}
	sort.Slice(todo, func(a, b int) bool { return todo[a].Number < todo[b].Number })
	already, err := blocking(gh, r.Number)
	if err != nil {
		return nil, err
	}
	var out []Issue
	for _, i := range todo {
		if already[i.Number] {
			continue
		}
		if err := blockedByID(gh, i.Number, r.ID); err != nil {
			return out, fmt.Errorf("#%d 没能标成被 #%d 挡着：%v", i.Number, r.Number, err)
		}
		out = append(out, i)
	}
	return out, nil
}

// RolloutLines say which issues a rollout parent just blocked (why: what to add after each, like "（补标）"), and
// then, in one line, those among them a session may already be working on: the block does not stop a session that is
// open, so whether it finishes or is stopped (`dyna issues set <docs> backlog <n>`) is the person's to decide.
func RolloutLines(r int, blocked []Issue, why string) []string {
	var lines, working []string
	for _, i := range blocked {
		lines = append(lines, fmt.Sprintf("#%d: 被放量 #%d 挡着%s", i.Number, r, why))
		if i.State == "in-progress" || i.State == "in-review" {
			working = append(working, fmt.Sprintf("#%d（%s）", i.Number, i.State))
		}
	}
	if len(working) > 0 {
		lines = append(lines, fmt.Sprintf("放量 #%d 标挡时已经在做的 issue（挡路不影响已开的会话；做完，还是用 dyna issues set <docs> backlog <号> 先停，由人定）：%s", r, strings.Join(working, "、")))
	}
	return lines
}

// NewRollout opens a rollout parent (a parent issue, `kind:rollout`, with at least one sub-issue), puts it in the
// Projects and blocks what they hold. Every Project is found before anything is made. Returns the new number and the lines
// that say what it blocked.
func NewRollout(gh GH, owner, title, body, state string, subs, projects []int) (int, []string, error) {
	if len(projects) == 0 {
		return 0, nil, fmt.Errorf("放量父 issue 要带 --project=<号>…（它影响哪几个 GitHub Project），没开")
	}
	if len(subs) == 0 {
		return 0, nil, fmt.Errorf("放量父 issue 要带 --sub=<号>…（至少一个子 issue，先建好各步再开），没开")
	}
	var found []Project
	for _, n := range projects {
		p, err := FindProject(gh, owner, n)
		if err != nil {
			return 0, nil, fmt.Errorf("%v，没开", err)
		}
		found = append(found, p)
	}
	n, err := newParent(gh, title, body, state, subs, RolloutKind)
	if err != nil {
		return n, nil, err
	}
	r, err := ReadIssue(gh, n)
	if err != nil {
		return n, nil, fmt.Errorf("开了 #%d，读不回它：%v", n, err)
	}
	for _, p := range found {
		if err := AddToProject(gh, p, r.NodeID); err != nil {
			return n, nil, fmt.Errorf("开了 #%d，放进 Project #%d 时出错，还没标挡（放好之后 dyna issues reconcile 会补标）：%v", n, p.Number, err)
		}
	}
	open, err := OpenIssues(gh, "")
	if err != nil {
		return n, nil, err
	}
	blocked, err := BlockScope(gh, r, found, open, map[string][]int{})
	lines := RolloutLines(n, blocked, "")
	if err != nil {
		return n, lines, fmt.Errorf("开了 #%d 并放进 Project，标挡时出错（dyna issues reconcile 会补标）：%v", n, err)
	}
	return n, lines, nil
}

// BlockForRollouts is what reconcile does for every open rollout parent of open (a `kind:rollout` issue with no
// sub-issue is not one: it blocks nothing): block what is in its Projects and
// is not blocked by it yet. gone are the issues reconcile closed in this pass (a rollout parent among them blocks
// nothing), state what it moved the others to.
func BlockForRollouts(gh GH, open []Issue, gone map[int]bool, state map[int]string) ([]string, error) {
	var live []Issue
	for _, i := range open {
		if gone[i.Number] {
			continue
		}
		if s, ok := state[i.Number]; ok {
			i.State = s
		}
		live = append(live, i)
	}
	items := map[string][]int{}
	var lines []string
	for _, r := range live {
		if !IsRollout(r) || r.SubTotal == 0 {
			continue
		}
		projects, err := ProjectsOf(gh, r.Repo, r.Number)
		if err != nil {
			return lines, fmt.Errorf("读 #%d 所在的 Project 出错：%v", r.Number, err)
		}
		blocked, err := BlockScope(gh, r, projects, live, items)
		lines = append(lines, RolloutLines(r.Number, blocked, "（补标）")...)
		if err != nil {
			return lines, err
		}
	}
	return lines, nil
}
