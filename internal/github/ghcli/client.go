// Package ghcli implements the github.Client interface using the local gh CLI
// for authentication and shurcooL/githubv4 for typed GraphQL queries.
// To switch auth providers in the future, replace tokenFromGH() — queries stay intact.
package ghcli

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/shurcooL/githubv4"
	"golang.org/x/oauth2"

	gh "github.com/mrchex/ghchat/internal/github"
)

type Client struct {
	gql    *githubv4.Client
	viewer string // cached login to distinguish personal vs org repos
}

func New() (*Client, error) {
	token, err := tokenFromGH()
	if err != nil {
		return nil, fmt.Errorf("gh auth: %w", err)
	}
	src := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	httpClient := oauth2.NewClient(context.Background(), src)
	return &Client{gql: githubv4.NewClient(httpClient)}, nil
}

func tokenFromGH() (string, error) {
	var out bytes.Buffer
	cmd := exec.Command("gh", "auth", "token")
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

func (c *Client) GetViewer() (*gh.User, error) {
	var q struct {
		Viewer struct {
			Login     string
			AvatarURL string `graphql:"avatarUrl(size: 64)"`
		}
	}
	if err := c.gql.Query(context.Background(), &q, nil); err != nil {
		return nil, err
	}
	c.viewer = q.Viewer.Login
	return &gh.User{Login: q.Viewer.Login, AvatarURL: q.Viewer.AvatarURL}, nil
}

func (c *Client) GetOrganizations() ([]gh.Org, error) {
	viewer, err := c.GetViewer()
	if err != nil {
		return nil, err
	}

	var q struct {
		Viewer struct {
			Organizations struct {
				Nodes []struct {
					Login     string
					Name      string
					AvatarURL string `graphql:"avatarUrl(size: 64)"`
				}
			} `graphql:"organizations(first: 100)"`
		}
	}
	if err := c.gql.Query(context.Background(), &q, nil); err != nil {
		return nil, err
	}

	orgs := []gh.Org{{
		Login:     viewer.Login,
		Name:      viewer.Login + " (Personal)",
		AvatarURL: viewer.AvatarURL,
	}}
	for _, n := range q.Viewer.Organizations.Nodes {
		name := n.Name
		if name == "" {
			name = n.Login
		}
		orgs = append(orgs, gh.Org{Login: n.Login, Name: name, AvatarURL: n.AvatarURL})
	}
	return orgs, nil
}

func (c *Client) GetRepositories(owner string) ([]gh.Repo, error) {
	if c.viewer == "" {
		if _, err := c.GetViewer(); err != nil {
			return nil, err
		}
	}
	if owner == c.viewer {
		return c.personalRepos()
	}
	return c.orgRepos(owner)
}

func (c *Client) personalRepos() ([]gh.Repo, error) {
	var q struct {
		Viewer struct {
			Repositories struct {
				Nodes []struct {
					Name          string
					NameWithOwner string
					Description   string
				}
			} `graphql:"repositories(first: 100, orderBy: {field: UPDATED_AT, direction: DESC})"`
		}
	}
	if err := c.gql.Query(context.Background(), &q, nil); err != nil {
		return nil, err
	}
	nodes := q.Viewer.Repositories.Nodes
	repos := make([]gh.Repo, len(nodes))
	for i, n := range nodes {
		repos[i] = gh.Repo{Name: n.Name, NameWithOwner: n.NameWithOwner, Description: n.Description}
	}
	return repos, nil
}

func (c *Client) orgRepos(login string) ([]gh.Repo, error) {
	var q struct {
		Organization struct {
			Repositories struct {
				Nodes []struct {
					Name          string
					NameWithOwner string
					Description   string
				}
			} `graphql:"repositories(first: 100, orderBy: {field: UPDATED_AT, direction: DESC})"`
		} `graphql:"organization(login: $login)"`
	}
	vars := map[string]interface{}{"login": githubv4.String(login)}
	if err := c.gql.Query(context.Background(), &q, vars); err != nil {
		return nil, err
	}
	nodes := q.Organization.Repositories.Nodes
	repos := make([]gh.Repo, len(nodes))
	for i, n := range nodes {
		repos[i] = gh.Repo{Name: n.Name, NameWithOwner: n.NameWithOwner, Description: n.Description}
	}
	return repos, nil
}

func (c *Client) GetCategories(owner, repo string) ([]gh.Category, error) {
	var q struct {
		Repository struct {
			DiscussionCategories struct {
				Nodes []struct {
					ID    string
					Name  string
					Emoji string
				}
			} `graphql:"discussionCategories(first: 25)"`
		} `graphql:"repository(owner: $owner, name: $name)"`
	}
	vars := map[string]interface{}{
		"owner": githubv4.String(owner),
		"name":  githubv4.String(repo),
	}
	if err := c.gql.Query(context.Background(), &q, vars); err != nil {
		return nil, err
	}
	nodes := q.Repository.DiscussionCategories.Nodes
	cats := make([]gh.Category, len(nodes))
	for i, n := range nodes {
		cats[i] = gh.Category{ID: n.ID, Name: n.Name, Emoji: n.Emoji}
	}
	return cats, nil
}

func (c *Client) GetDiscussions(owner, repo, categoryID string) ([]gh.Discussion, error) {
	var q struct {
		Repository struct {
			Discussions struct {
				Nodes []struct {
					ID     string
					Number int
					Title  string
					Body   string
					Author struct {
						Login     string
						AvatarURL string `graphql:"avatarUrl(size: 64)"`
					}
					Category  struct{ ID string }
					CreatedAt time.Time
					UpdatedAt time.Time
					Comments  struct{ TotalCount int }
				}
			} `graphql:"discussions(first: 50, categoryId: $categoryId, orderBy: {field: UPDATED_AT, direction: DESC})"`
		} `graphql:"repository(owner: $owner, name: $name)"`
	}

	var catID interface{} = (*githubv4.ID)(nil)
	if categoryID != "" {
		id := githubv4.ID(categoryID)
		catID = &id
	}
	vars := map[string]interface{}{
		"owner":      githubv4.String(owner),
		"name":       githubv4.String(repo),
		"categoryId": catID,
	}
	if err := c.gql.Query(context.Background(), &q, vars); err != nil {
		return nil, err
	}

	nodes := q.Repository.Discussions.Nodes
	discs := make([]gh.Discussion, len(nodes))
	for i, n := range nodes {
		discs[i] = gh.Discussion{
			ID:           n.ID,
			Number:       n.Number,
			Title:        n.Title,
			Body:         n.Body,
			CategoryID:   n.Category.ID,
			CreatedAt:    n.CreatedAt,
			UpdatedAt:    n.UpdatedAt,
			CommentCount: n.Comments.TotalCount,
			Author:       gh.User{Login: n.Author.Login, AvatarURL: n.Author.AvatarURL},
		}
	}
	return discs, nil
}

func (c *Client) GetDiscussion(owner, repo string, number int) (*gh.DiscussionDetail, error) {
	var q struct {
		Repository struct {
			Discussion struct {
				ID     string
				Number int
				Title  string
				Body   string
				Author struct {
					Login     string
					AvatarURL string `graphql:"avatarUrl(size: 64)"`
				}
				CreatedAt time.Time
				Comments  struct {
					Nodes []struct {
						ID     string
						Body   string
						Author struct {
							Login     string
							AvatarURL string `graphql:"avatarUrl(size: 64)"`
						}
						CreatedAt time.Time
						Replies   struct {
							Nodes []struct {
								ID     string
								Body   string
								Author struct {
									Login     string
									AvatarURL string `graphql:"avatarUrl(size: 64)"`
								}
								CreatedAt time.Time
							}
						} `graphql:"replies(first: 20)"`
					}
				} `graphql:"comments(first: 100)"`
			} `graphql:"discussion(number: $number)"`
		} `graphql:"repository(owner: $owner, name: $name)"`
	}
	vars := map[string]interface{}{
		"owner":  githubv4.String(owner),
		"name":   githubv4.String(repo),
		"number": githubv4.Int(number),
	}
	if err := c.gql.Query(context.Background(), &q, vars); err != nil {
		return nil, err
	}

	d := q.Repository.Discussion
	detail := &gh.DiscussionDetail{
		Discussion: gh.Discussion{
			ID:        d.ID,
			Number:    d.Number,
			Title:     d.Title,
			Body:      d.Body,
			CreatedAt: d.CreatedAt,
			Author:    gh.User{Login: d.Author.Login, AvatarURL: d.Author.AvatarURL},
		},
	}
	for _, cn := range d.Comments.Nodes {
		comment := gh.Comment{
			ID:        cn.ID,
			Body:      cn.Body,
			CreatedAt: cn.CreatedAt,
			Author:    gh.User{Login: cn.Author.Login, AvatarURL: cn.Author.AvatarURL},
		}
		for _, rn := range cn.Replies.Nodes {
			comment.Replies = append(comment.Replies, gh.Reply{
				ID:        rn.ID,
				Body:      rn.Body,
				CreatedAt: rn.CreatedAt,
				Author:    gh.User{Login: rn.Author.Login, AvatarURL: rn.Author.AvatarURL},
			})
		}
		detail.Comments = append(detail.Comments, comment)
	}
	return detail, nil
}

func (c *Client) PostComment(discussionID, body string) (*gh.Comment, error) {
	var m struct {
		AddDiscussionComment struct {
			Comment struct {
				ID     string
				Body   string
				Author struct {
					Login     string
					AvatarURL string `graphql:"avatarUrl(size: 64)"`
				}
				CreatedAt time.Time
			}
		} `graphql:"addDiscussionComment(input: $input)"`
	}
	input := githubv4.AddDiscussionCommentInput{
		DiscussionID: githubv4.ID(discussionID),
		Body:         githubv4.String(body),
	}
	if err := c.gql.Mutate(context.Background(), &m, input, nil); err != nil {
		return nil, err
	}
	cm := m.AddDiscussionComment.Comment
	return &gh.Comment{
		ID:        cm.ID,
		Body:      cm.Body,
		CreatedAt: cm.CreatedAt,
		Author:    gh.User{Login: cm.Author.Login, AvatarURL: cm.Author.AvatarURL},
	}, nil
}
