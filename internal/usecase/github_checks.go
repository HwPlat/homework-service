package usecase

import (
	"strings"

	"github.com/HwPlat/homework-service/internal/dto"
)

const requiredCheckName = "grade"

func isRequiredCheckSuccessfulOrMissing(checkRuns []dto.CheckRun) bool {
	for _, checkRun := range checkRuns {
		if checkRun.Name != requiredCheckName && !strings.HasSuffix(checkRun.Name, " / "+requiredCheckName) {
			continue
		}

		if checkRun.Status != "completed" || checkRun.Conclusion != "success" {
			return false
		}
	}

	return true
}
