package dto

import "time"

type GitHubPullRequest struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	HTMLURL   string    `json:"html_url"`
	CreatedAt time.Time `json:"created_at"`

	Head struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

type PullRequestReview struct {
	Reviewer struct {
		Login string `json:"login"`
	} `json:"user"`

	Body     string `json:"body"`
	State    string `json:"state"`
	CommitID string `json:"commit_id"`
}
