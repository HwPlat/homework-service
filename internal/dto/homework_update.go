package dto

import "github.com/HwPlat/homework-service/internal/domain"

type HomeworkUpdate struct {
	RowNumber      int
	HomeworkNumber int
	Value          domain.HomeworkValue
	PullRequestURL string
	UpdateLink     bool
	Comment        string
	UpdateComment  bool
}
