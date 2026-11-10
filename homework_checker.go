package main

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/HwPlat/homework-service/internal/config"
	"github.com/HwPlat/homework-service/internal/github"
	"github.com/HwPlat/homework-service/internal/spreadsheet"
)

type homeworkCheckResult struct {
	homeworkResults       []spreadsheet.HomeworkResult
	checkedRepositoryRows []int
	cellIssues            []spreadsheet.CellIssue
}

func checkHomeworks(ctx context.Context, client *github.Client, table spreadsheet.Table, cfg config.Config) homeworkCheckResult {
	result := homeworkCheckResult{cellIssues: table.CellIssues}
	moscowTimeZone := time.FixedZone("МСК", 3*60*60)

	for _, issue := range result.cellIssues {
		logCellIssue(issue)
	}

	addCellIssue := func(issue spreadsheet.CellIssue) {
		result.cellIssues = append(result.cellIssues, issue)
		logCellIssue(issue)
	}

	log.Printf("начата проверка репозиториев GitHub: %d", len(table.Rows))

	for _, row := range table.Rows {
		// skip students whose all homeworks are already graded
		if len(row.GradedHomeworks) == cfg.HomeworkCount {
			continue
		}

		pullRequests, err := client.ListPullRequests(ctx, row.GitHubRepository)
		if err != nil {
			addCellIssue(spreadsheet.CellIssue{
				RowNumber:    row.RowNumber,
				ColumnNumber: table.RequiredColumnNumbers.Repository,
				Comment:      err.Error(),
				LogMessage: fmt.Sprintf(
					"не удалось получить список PR репозитория https://github.com/%s: %v",
					row.GitHubRepository,
					err,
				),
			})
			continue
		}
		result.checkedRepositoryRows = append(result.checkedRepositoryRows, row.RowNumber)

		homeworkNumberToPullRequest := make(map[int]github.PullRequest)
		for _, pullRequest := range pullRequests {
			homeworkNumber, err := github.ExtractHomeworkNumber(pullRequest.Title, cfg.HomeworkCount)
			if err != nil {
				log.Printf("ошибка PR %q: %v", pullRequest.HTMLURL, err)
				continue
			}

			existing, exists := homeworkNumberToPullRequest[homeworkNumber]
			if !exists || pullRequest.Number > existing.Number {
				homeworkNumberToPullRequest[homeworkNumber] = pullRequest
			}
		}

		for homeworkNumber := 1; homeworkNumber <= cfg.HomeworkCount; homeworkNumber++ {
			if row.GradedHomeworks[homeworkNumber] {
				continue
			}

			pullRequest, exists := homeworkNumberToPullRequest[homeworkNumber]
			if !exists {
				result.homeworkResults = append(result.homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.EmptyValue,
					UpdateLink:     true,
					UpdateComment:  true,
				})
				continue
			}

			checksSuccessful, err := client.IsGradeCheckSuccessfulOrMissing(ctx, row.GitHubRepository, pullRequest.Head.SHA)
			if err != nil {
				log.Printf(
					"не удалось получить GitHub Checks для PR %q, ДЗ %d: %v",
					pullRequest.HTMLURL,
					homeworkNumber,
					err,
				)
				continue
			}
			if !checksSuccessful {
				result.homeworkResults = append(result.homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					UpdateComment:  true,
				})
				continue
			}

			reviews, err := client.ListPullRequestReviews(ctx, row.GitHubRepository, strconv.Itoa(pullRequest.Number))
			if err != nil {
				log.Printf("не удалось получить список ревью PR %q для ДЗ %d: %v", pullRequest.HTMLURL, homeworkNumber, err)
				continue
			}

			// only APPROVED and CHANGES_REQUESTED from configured teachers count
			review, found := github.FindLatestTeacherReview(reviews, cfg.GitHub.TeacherLogins)
			if !found {
				result.homeworkResults = append(result.homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.AwaitingReviewValue,
					PullRequestURL: pullRequest.HTMLURL,
					UpdateLink:     true,
					Comment:        "Дата сдачи: " + pullRequest.CreatedAt.In(moscowTimeZone).Format("02.01.2006 15:04") + " (МСК)",
					UpdateComment:  true,
				})
				continue
			}

			// new commit after requested changes
			if review.State == "CHANGES_REQUESTED" && review.CommitID != pullRequest.Head.SHA {
				result.homeworkResults = append(result.homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.AwaitingReviewValue,
					PullRequestURL: pullRequest.HTMLURL,
					UpdateLink:     true,
					Comment:        "Дата сдачи: " + pullRequest.CreatedAt.In(moscowTimeZone).Format("02.01.2006 15:04") + " (МСК)",
					UpdateComment:  true,
				})
				continue
			}

			switch review.State {
			case "CHANGES_REQUESTED":
				result.homeworkResults = append(result.homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.NeedsChangesValue,
					PullRequestURL: pullRequest.HTMLURL,
					UpdateLink:     true,
					UpdateComment:  true,
				})

			case "APPROVED":
				grade, err := github.ExtractGrade(review.Body)
				if err != nil {
					addCellIssue(spreadsheet.CellIssue{
						RowNumber:    row.RowNumber,
						ColumnNumber: table.RequiredColumnNumbers.Homeworks[homeworkNumber],
						Comment:      err.Error(),
						LogMessage: fmt.Sprintf(
							"не удалось получить оценку из ревью PR %q для ДЗ %d: %v; текст ревью: %q",
							pullRequest.HTMLURL,
							homeworkNumber,
							err,
							review.Body,
						),
					})
					continue
				}

				result.homeworkResults = append(result.homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.GradeValue(grade),
					PullRequestURL: pullRequest.HTMLURL,
					UpdateLink:     true,
					UpdateComment:  true,
				})
			}
		}
	}

	log.Printf("проверка репозиториев GitHub завершена: обработано студентов — %d/%d, результатов ДЗ — %d, ошибок в ячейках — %d", len(table.Rows), len(table.Rows), len(result.homeworkResults), len(result.cellIssues))

	return result
}

func logCellIssue(issue spreadsheet.CellIssue) {
	logMessage := issue.Comment
	if issue.LogMessage != "" {
		logMessage = issue.LogMessage
	}

	log.Printf("ошибка в таблице: строка %d, столбец %d: %s", issue.RowNumber, issue.ColumnNumber, logMessage)
}
