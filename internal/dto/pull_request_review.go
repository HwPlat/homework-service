package dto

type PullRequestReview struct {
	Reviewer struct {
		Login string `json:"login"`
	} `json:"user"`

	Body     string `json:"body"`
	State    string `json:"state"`
	CommitID string `json:"commit_id"`
}
