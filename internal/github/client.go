package github

// Client abstracts all GitHub API operations.
// The ghcli package implements this via gh subprocess; future implementations
// may call the GraphQL API directly.
type Client interface {
	GetViewer() (*User, error)
	GetOrganizations() ([]Org, error)
	GetRepositories(owner string) ([]Repo, error)
	GetCategories(owner, repo string) ([]Category, error)
	GetDiscussions(owner, repo, categoryID string) ([]Discussion, error)
	GetDiscussion(owner, repo string, number int) (*DiscussionDetail, error)
	PostComment(discussionID, body string) (*Comment, error)
}
