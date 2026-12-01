package usecase

import (
	"slices"
	"strings"

	"github.com/HwPlat/homework-service/internal/dto"
)

func isTeacher(login string, teacherLogins []string) bool {
	for _, teacherLogin := range teacherLogins {
		if strings.EqualFold(login, teacherLogin) {
			return true
		}
	}

	return false
}

func findLatestTeacherReview(reviews []dto.PullRequestReview, teacherLogins []string) (dto.PullRequestReview, bool) {
	// scan backwards to use the latest teacher decision
	for _, review := range slices.Backward(reviews) {
		if !isTeacher(review.Reviewer.Login, teacherLogins) ||
			(review.State != "APPROVED" && review.State != "CHANGES_REQUESTED") {
			continue
		}

		return review, true
	}

	return dto.PullRequestReview{}, false
}
