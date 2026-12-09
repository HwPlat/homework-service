package domain

import (
	"strings"
	"time"
)

type CheckRun struct {
	Name       string
	Status     string
	StartedAt  time.Time
	Conclusion string
}

func IsRequiredCheckSuccessfulOrMissing(checkRuns []CheckRun, requiredCheckName string) bool {
	latestCheckByName := make(map[string]CheckRun)

	for _, checkRun := range checkRuns {
		if checkRun.Name != requiredCheckName && !strings.HasSuffix(checkRun.Name, " / "+requiredCheckName) {
			continue
		}

		if checkRun.StartedAt.IsZero() && checkRun.Status != "completed" {
			return false
		}

		previousCheckRun, ok := latestCheckByName[checkRun.Name]
		if !ok || checkRun.StartedAt.After(previousCheckRun.StartedAt) {
			latestCheckByName[checkRun.Name] = checkRun
			continue
		}
	}

	for _, checkRun := range latestCheckByName {
		if checkRun.Status != "completed" || checkRun.Conclusion != "success" {
			return false
		}
	}

	return true
}
