package usecase

import (
	"context"

	"github.com/HwPlat/homework-service/internal/dto"
)

type GitHubClient interface {
	ListPullRequests(ctx context.Context, repositoryFullName string) ([]dto.GitHubPullRequest, error)
	ListCheckRuns(ctx context.Context, repositoryFullName string, headSHA string) ([]dto.CheckRun, error)
	ListPullRequestReviews(ctx context.Context, repositoryFullName string, pullRequestNumber string) ([]dto.PullRequestReview, error)
}
