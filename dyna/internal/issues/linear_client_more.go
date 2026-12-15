package issues

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// LinearComment is one comment on a Linear issue.
type LinearComment struct {
	ID         string
	Body       string
	URL        string
	CreatedAt  string
	ResolvedAt string
	ParentID   string
	User       *LinearUser
}

const queryIssueComments = `query($id: String!, $after: String) {
  issue(id: $id) {
    comments(first: 100, after: $after) {
      nodes {
        id
        body
        url
        createdAt
        resolvedAt
        parent {
          id
        }
        user {
          id
          name
          displayName
          email
        }
      }
      pageInfo {
        hasNextPage
        endCursor
      }
    }
  }
}`

// Comments reads every comment of a Linear issue (UUID or identifier), oldest first.
func (c *LinearClient) Comments(idOrKey string) ([]LinearComment, error) {
	var out []LinearComment
	var after any
	for {
		vars := map[string]any{"id": idOrKey}
		if after != nil {
			vars["after"] = after
		}
		var resp struct {
			Issue *struct {
				Comments struct {
					Nodes []struct {
						ID         string `json:"id"`
						Body       string `json:"body"`
						URL        string `json:"url"`
						CreatedAt  string `json:"createdAt"`
						ResolvedAt string `json:"resolvedAt"`
						Parent     *struct {
							ID string `json:"id"`
						} `json:"parent"`
						User *LinearUser `json:"user"`
					} `json:"nodes"`
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
				} `json:"comments"`
			} `json:"issue"`
		}
		if err := c.doJSON(queryIssueComments, vars, &resp); err != nil {
			return nil, err
		}
		if resp.Issue == nil {
			return nil, fmt.Errorf("Linear 中找不到 issue「%s」", idOrKey)
		}
		for _, n := range resp.Issue.Comments.Nodes {
			parentID := ""
			if n.Parent != nil {
				parentID = n.Parent.ID
			}
			out = append(out, LinearComment{ID: n.ID, Body: n.Body, URL: n.URL, CreatedAt: n.CreatedAt, ResolvedAt: n.ResolvedAt, ParentID: parentID, User: n.User})
		}
		pi := resp.Issue.Comments.PageInfo
		if !pi.HasNextPage || pi.EndCursor == "" {
			break
		}
		after = pi.EndCursor
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].CreatedAt < out[b].CreatedAt })
	return out, nil
}

// LinearTeam is one team the key can see.
type LinearTeam struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

const queryTeams = `query {
  teams(first: 100) {
    nodes {
      key
      name
    }
  }
}`

// Teams lists the teams the key can see.
func (c *LinearClient) Teams() ([]LinearTeam, error) {
	var resp struct {
		Teams struct {
			Nodes []LinearTeam `json:"nodes"`
		} `json:"teams"`
	}
	if err := c.doJSON(queryTeams, nil, &resp); err != nil {
		return nil, err
	}
	out := append([]LinearTeam{}, resp.Teams.Nodes...)
	sort.SliceStable(out, func(a, b int) bool { return out[a].Key < out[b].Key })
	return out, nil
}

const mutationIssueFields = `mutation($id: String!, $input: IssueUpdateInput!) {
  issueUpdate(id: $id, input: $input) {
    success
  }
}`

// UpdateIssue writes the given IssueUpdateInput fields of one issue in a single issueUpdate (labels through
// addedLabelIds / removedLabelIds, so labels it does not name stay as they are).
func (c *LinearClient) UpdateIssue(idOrKey string, input map[string]any) error {
	var resp struct {
		IssueUpdate struct {
			Success bool `json:"success"`
		} `json:"issueUpdate"`
	}
	if err := c.doJSON(mutationIssueFields, map[string]any{"id": idOrKey, "input": input}, &resp); err != nil {
		return err
	}
	if !resp.IssueUpdate.Success {
		return fmt.Errorf("Linear 更新 %s 失败（issueUpdate 返回 success=false）", idOrKey)
	}
	return nil
}

const mutationCommentResolve = `mutation($id: String!) {
  commentResolve(id: $id) {
    success
  }
}`

// ResolveComment resolves a top-level Linear comment by its UUID.
func (c *LinearClient) ResolveComment(commentID string) error {
	if strings.TrimSpace(commentID) == "" {
		return fmt.Errorf("Linear 评论 ID 不能为空")
	}
	var resp struct {
		CommentResolve struct {
			Success bool `json:"success"`
		} `json:"commentResolve"`
	}
	if err := c.doJSON(mutationCommentResolve, map[string]any{"id": commentID}, &resp); err != nil {
		return err
	}
	if !resp.CommentResolve.Success {
		return fmt.Errorf("Linear 隐藏评论 %s 失败（commentResolve 返回 success=false）", commentID)
	}
	return nil
}

// LinearFiles downloads one private Linear upload (https://uploads.linear.app/…); tests inject a fake.
type LinearFiles func(url string) ([]byte, error)

// LinearFileMaxBytes is the largest upload `read` downloads; a bigger one is listed with the reason instead.
const LinearFileMaxBytes = 25 << 20

// NewLinearFilesHTTP downloads uploads with the personal key in the Authorization header (uploads.linear.app needs
// it, like the API). rt nil means the default transport.
func NewLinearFilesHTTP(apiKey string, rt http.RoundTripper) LinearFiles {
	client := &http.Client{Timeout: 60 * time.Second, Transport: rt}
	return func(url string) ([]byte, error) {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, fmt.Errorf("链接不对：%v", err)
		}
		req.Header.Set("Authorization", apiKey)
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("下载失败：%v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("下载失败：HTTP %d", resp.StatusCode)
		}
		if resp.ContentLength > LinearFileMaxBytes {
			return nil, fmt.Errorf("文件有 %d 字节，超过 %d MB，没下载", resp.ContentLength, LinearFileMaxBytes>>20)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, LinearFileMaxBytes+1))
		if err != nil {
			return nil, fmt.Errorf("下载失败：%v", err)
		}
		if len(b) > LinearFileMaxBytes {
			return nil, fmt.Errorf("文件超过 %d MB，没下载", LinearFileMaxBytes>>20)
		}
		return b, nil
	}
}

func linearUserName(u *LinearUser) string {
	if u == nil {
		return ""
	}
	return linearAssigneeName(u)
}

func lowerEq(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }
