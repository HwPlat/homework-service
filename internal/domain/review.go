package domain

import (
	"slices"
	"strings"
)

const (
	GitHubReviewApproved         = "APPROVED"
	GitHubReviewChangesRequested = "CHANGES_REQUESTED"
)

type PullRequestReview struct {
	ReviewerLogin string
	Body          string
	State         string
	CommitID      string
}

const (
	AIReviewApproved         = "APPROVE"
	AIReviewChangesRequested = "REQUEST_CHANGES"
)

type AIReviewResult struct {
	StudentID      int
	HomeworkNumber int
	Decision       string
	Grade          int
}

func isTeacher(login string, teacherLogins []string) bool {
	for _, teacherLogin := range teacherLogins {
		if strings.EqualFold(login, teacherLogin) {
			return true
		}
	}

	return false
}

func FindLatestTeacherReview(reviews []PullRequestReview, teacherLogins []string) (PullRequestReview, bool) {
	// scan backwards to use the latest teacher decision
	for _, review := range slices.Backward(reviews) {
		if !isTeacher(review.ReviewerLogin, teacherLogins) ||
			(review.State != GitHubReviewApproved && review.State != GitHubReviewChangesRequested) {
			continue
		}

		return review, true
	}

	return PullRequestReview{}, false
}
