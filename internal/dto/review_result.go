package dto

type ReviewResult struct {
	Grade          int    `json:"rate"`
	HomeworkNumber int    `json:"hwNo"`
	Event          string `json:"event"`
	StudentID      int    `json:"student_id,omitempty"`
}
