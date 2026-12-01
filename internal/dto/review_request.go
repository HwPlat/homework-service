package dto

type ReviewRequest struct {
	PullRequests []ReviewRequestItem `json:"pull_requests"`
	Mode         string              `json:"mode"`
	TasksURL     string              `json:"homework_url"`
}

type ReviewRequestItem struct {
	StudentID      int    `json:"student_id"`
	URL            string `json:"url"`
	HomeworkNumber int    `json:"homework_number"`
}
