package github

import "time"

type User struct {
	Login     string
	AvatarURL string
}

type Org struct {
	Login     string
	Name      string
	AvatarURL string
}

type Repo struct {
	Name          string
	NameWithOwner string
	Description   string
}

type Category struct {
	ID    string
	Name  string
	Emoji string
}

type Discussion struct {
	ID           string
	Number       int
	Title        string
	Body         string
	Author       User
	CategoryID   string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	CommentCount int
}

type Reply struct {
	ID        string
	Body      string
	Author    User
	CreatedAt time.Time
}

type Comment struct {
	ID        string
	Body      string
	Author    User
	CreatedAt time.Time
	Replies   []Reply
}

type DiscussionDetail struct {
	Discussion
	Comments []Comment
}
