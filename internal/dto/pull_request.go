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
