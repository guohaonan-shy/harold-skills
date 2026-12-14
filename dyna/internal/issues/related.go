package issues

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// RelatedIssue is one row of `related list`.
type RelatedIssue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Open   bool   `json:"open"`
}

const (
	mutationAddRelated    = `mutation($issue:ID!,$related:ID!){addRelatesTo(input:{issueId:$issue,relatedIssueId:$related}){issue{number}}}`
	mutationRemoveRelated = `mutation($issue:ID!,$related:ID!){removeRelatesTo(input:{issueId:$issue,relatedIssueId:$related}){issue{number}}}`
	queryRelated          = `query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){issue(number:$number){relatesTo(first:100){nodes{number title state stateReason labels(first:100){nodes{name}}}}}}}`
)

func mutateRelated(gh GH, mutation string, n, other int) error {
	if n == other {
		return fmt.Errorf("#%d 不能跟自己设或取消相关关系", n)
	}
	a, err := ReadIssue(gh, n)
	if err != nil {
		return err
	}
	b, err := ReadIssue(gh, other)
	if err != nil {
		return err
	}
	return graphql(gh, mutation, map[string]any{"issue": a.NodeID, "related": b.NodeID}, nil)
}

// AddRelated marks #n and #other as related via GitHub GraphQL addRelatesTo (undirected).
func AddRelated(gh GH, n, other int) error {
	return mutateRelated(gh, mutationAddRelated, n, other)
}

// RemoveRelated removes the related link between #n and #other via GitHub GraphQL removeRelatesTo.
func RemoveRelated(gh GH, n, other int) error {
	return mutateRelated(gh, mutationRemoveRelated, n, other)
}

// ListRelated lists issues related to #n in repo via GitHub GraphQL Issue.relatesTo.
func ListRelated(gh GH, repo string, n int) ([]RelatedIssue, error) {
	owner, name, err := splitRepo(repo)
	if err != nil {
		return nil, err
	}
	var r struct {
		Repository struct {
			Issue struct {
				RelatesTo struct {
					Nodes []struct {
						Number      int    `json:"number"`
						Title       string `json:"title"`
						State       string `json:"state"`
						StateReason string `json:"stateReason"`
						Labels      struct {
							Nodes []struct {
								Name string `json:"name"`
							} `json:"nodes"`
						} `json:"labels"`
					} `json:"nodes"`
				} `json:"relatesTo"`
			} `json:"issue"`
		} `json:"repository"`
	}
	if err := graphql(gh, queryRelated, map[string]any{"owner": owner, "name": name, "number": n}, &r); err != nil {
		return nil, err
	}
	nodes := r.Repository.Issue.RelatesTo.Nodes
	out := make([]RelatedIssue, 0, len(nodes))
	for _, node := range nodes {
		open := strings.EqualFold(node.State, "OPEN")
		labels := make([]string, 0, len(node.Labels.Nodes))
		for _, l := range node.Labels.Nodes {
			labels = append(labels, l.Name)
		}
		state := StateOf(labels, open, strings.ToLower(node.StateReason))
		out = append(out, RelatedIssue{
			Number: node.Number,
			Title:  node.Title,
			State:  state,
			Open:   open,
		})
	}
	return out, nil
}

func relatedCommand(d Deps) *cobra.Command {
	group := registry.Group("related", "相关关系：标、去、列（GitHub 包 relatesTo，Linear 是 related 关系；无向，设一次两端可见）")
	// linearMany runs a Linear write for each <other>, printing done (with both keys) after each.
	linearMany := func(s *session, args []string, op func(*LinearClient, spec.IssueRef, spec.IssueRef) error, done string) error {
		n, err := linearRef(args[1], "issue")
		if err != nil {
			return err
		}
		var others []spec.IssueRef
		for _, a := range args[2:] {
			o, err := linearRef(a, "相关 issue")
			if err != nil {
				return err
			}
			others = append(others, o)
		}
		lc, err := s.linearClient()
		if err != nil {
			return err
		}
		for _, o := range others {
			if err := op(lc, n, o); err != nil {
				return err
			}
			s.println(fmt.Sprintf("%s: "+done, n.Key, o.Key))
		}
		return nil
	}
	many := func(cmd *cobra.Command, name string, args []string) (*session, int, []int, error) {
		s, err := d.open(cmd, "related", arg(args, 0), "")
		if err != nil {
			return nil, 0, nil, err
		}
		if len(args) < 3 {
			return nil, 0, nil, fmt.Errorf("usage: dyna issues related %s <docs> <issue 号> <相关 issue 号>...", name)
		}
		if s.linear {
			return s, 0, nil, nil
		}
		n, err := num(args[1], "issue")
		if err != nil {
			return nil, 0, nil, err
		}
		others := make([]int, 0, len(args)-2)
		for _, a := range args[2:] {
			o, err := num(a, "相关 issue")
			if err != nil {
				return nil, 0, nil, err
			}
			if o == n {
				return nil, 0, nil, fmt.Errorf("#%d 不能跟自己设或取消相关关系", n)
			}
			others = append(others, o)
		}
		return s, n, others, nil
	}
	add := leaf("add <docs> <n> <other>...", "标：#n 与 #<other> 相关（无向，设一次两端可见）", registry.CallerSession, "dyna issues related list <docs> <n>",
		func(cmd *cobra.Command, args []string) error {
			s, n, others, err := many(cmd, "add", args)
			if err != nil {
				return err
			}
			if s.linear {
				return linearMany(s, args, LinearRelatedAdd, "相关 %s")
			}
			for _, o := range others {
				if err := AddRelated(s.gh, n, o); err != nil {
					return err
				}
				s.println(fmt.Sprintf("#%d: 相关 #%d", n, o))
			}
			return nil
		})
	remove := leaf("remove <docs> <n> <other>...", "去：取消 #n 与 #<other> 的相关关系", registry.CallerSession, "dyna issues related list <docs> <n>",
		func(cmd *cobra.Command, args []string) error {
			s, n, others, err := many(cmd, "remove", args)
			if err != nil {
				return err
			}
			if s.linear {
				return linearMany(s, args, LinearRelatedRemove, "取消相关 %s")
			}
			for _, o := range others {
				if err := RemoveRelated(s.gh, n, o); err != nil {
					return err
				}
				s.println(fmt.Sprintf("#%d: 取消相关 #%d", n, o))
			}
			return nil
		})
	list := leaf("list <docs> <n>", "列：JSON，与 #n 相关的 issue", registry.CallerSession, "dyna issues show <docs> <n>",
		func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "related", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return fmt.Errorf("usage: dyna issues related list <docs> <issue 号>")
			}
			if s.linear {
				return s.linearRows(args[1], LinearRelatedList)
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			rows, err := ListRelated(s.gh, s.project.Repo, n)
			if err != nil {
				return err
			}
			s.json(rows)
			return nil
		})
	group.AddCommand(add, remove, list)
	return group
}
