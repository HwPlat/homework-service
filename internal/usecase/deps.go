package usecase

import (
	"context"

	"github.com/HwPlat/homework-service/internal/domain"
	"github.com/HwPlat/homework-service/internal/dto"
)

type ReviewSender interface {
	SendReviewRequest(ctx context.Context, request dto.ReviewRequest) error
}

type ReviewReceiver interface {
	ReadReviewResults(ctx context.Context) (ReviewBatch, error)
}

type ReviewBatch interface {
	Results() []domain.AIReviewResult
	Commit(ctx context.Context) error
}

type GitHubClient interface {
	ListPullRequests(ctx context.Context, repositoryFullName string) ([]dto.GitHubPullRequest, error)
	ListCheckRuns(ctx context.Context, repositoryFullName string, headSHA string) ([]domain.CheckRun, error)
	ListPullRequestReviews(ctx context.Context, repositoryFullName string, pullRequestNumber string) ([]domain.PullRequestReview, error)
}

type TableStorage interface {
	Download(ctx context.Context, tablePath string) ([]byte, error)
	Upload(ctx context.Context, path string, data []byte, overwrite bool) error
}

type TableProcessor interface {
	Parse(data []byte, sheetName string, homeworkCount int) (dto.Table, error)
	Merge(originalData []byte, freshData []byte, parsedTable dto.Table, sheetName string, homeworkCount int,
		checkedRepositoryRows []int, results []dto.HomeworkUpdate, cellIssues []dto.CellIssue) (dto.MergeResult, error)
}

type FileWriter interface {
	Save(filename string, data []byte) error
}
