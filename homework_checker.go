package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/HwPlat/homework-service/internal/config"
	"github.com/HwPlat/homework-service/internal/github"
	"github.com/HwPlat/homework-service/internal/kafka"
	"github.com/HwPlat/homework-service/internal/spreadsheet"
)

const commentsReviewMode = "comments"

type homeworkCheckResult struct {
	homeworkResults       []spreadsheet.HomeworkResult
	checkedRepositoryRows []int
	cellIssues            []spreadsheet.CellIssue
}

func checkHomeworks(ctx context.Context, client *github.Client, table spreadsheet.Table, producer *kafka.Producer, cfg config.Config) homeworkCheckResult {
	result := homeworkCheckResult{cellIssues: table.CellIssues}
	moscowTimeZone := time.FixedZone("МСК", 3*60*60)

	// logging cell issues
	for _, issue := range result.cellIssues {
		logCellIssue(issue)
	}

	addCellIssue := func(issue spreadsheet.CellIssue) {
		result.cellIssues = append(result.cellIssues, issue)
		logCellIssue(issue)
	}

	log.Printf("начата проверка репозиториев GitHub")

	for _, row := range table.Rows {
		// skip students whose all homeworks are already graded
		if len(row.GradedHomeworks) == cfg.HomeworkCount {
			continue
		}

		// fetch all students' PRs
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

		// map PR to corresponding HW number
		homeworkNumberToPullRequest := make(map[int]github.PullRequest)
		for _, pullRequest := range pullRequests {
			homeworkNumber, err := github.ExtractHomeworkNumber(pullRequest.Title, cfg.HomeworkCount)
			if err != nil {
				log.Printf("PR пропущен: student_id=%d, PR=%s — %v", row.StudentID, pullRequest.HTMLURL, err)
				continue
			}

			existingPullRequest, exists := homeworkNumberToPullRequest[homeworkNumber]
			if !exists || pullRequest.Number > existingPullRequest.Number {
				homeworkNumberToPullRequest[homeworkNumber] = pullRequest
			}
		}

		// check every HW number
		for homeworkNumber := 1; homeworkNumber <= cfg.HomeworkCount; homeworkNumber++ {
			// skip already graded HWs
			if row.GradedHomeworks[homeworkNumber] {
				continue
			}

			// corresponding PR
			pullRequest, exists := homeworkNumberToPullRequest[homeworkNumber]
			// if it doesn't exist -> student haven't submitted solution to this HW yet (empty cell)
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

			// check github checks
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
			// if checks aren't succesfull we do not edit this cell
			if !checksSuccessful {
				continue
			}

			// if the cell is empty -> set "Awaiting Review" status
			// and send review request to AI-reviewer
			if producer != nil && row.HomeworkValues[homeworkNumber] == "" {
				result.homeworkResults = append(result.homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.AwaitingReviewValue,
					PullRequestURL: pullRequest.HTMLURL,
					UpdateLink:     true,
					Comment:        "Дата сдачи: " + pullRequest.CreatedAt.In(moscowTimeZone).Format("02.01.2006 15:04") + " (МСК)",
					UpdateComment:  true,
				})

				request := kafka.ReviewRequest{
					PullRequests: []kafka.PullRequest{
						{
							StudentID:      row.StudentID,
							URL:            pullRequest.HTMLURL,
							HomeworkNumber: homeworkNumber,
						},
					},
					Mode:     commentsReviewMode,
					TasksURL: cfg.TasksURL,
				}

				value, err := json.Marshal(request)
				if err != nil {
					log.Printf("не удалось сформировать запрос на ревью: student_id=%d, ДЗ %d, PR=%s — %v", row.StudentID, homeworkNumber, pullRequest.HTMLURL, err)
					continue
				}

				key := []byte(pullRequest.HTMLURL)
				if err := producer.Send(ctx, key, value); err != nil {
					log.Printf("не удалось отправить запрос на ревью: student_id=%d, ДЗ %d, PR=%s — %v", row.StudentID, homeworkNumber, pullRequest.HTMLURL, err)
					continue
				}
				log.Printf("запрос на ревью отправлен: student_id=%d, ДЗ %d, PR=%s", row.StudentID, homeworkNumber, pullRequest.HTMLURL)
			}

			// list PR's reviews and find the latest review
			// only APPROVED and CHANGES_REQUESTED from configured teachers count
			reviewsList, err := client.ListPullRequestReviews(ctx, row.GitHubRepository, strconv.Itoa(pullRequest.Number))
			if err != nil {
				log.Printf("не удалось получить список ревью PR %q для ДЗ %d: %v", pullRequest.HTMLURL, homeworkNumber, err)
				continue
			}

			review, found := github.FindLatestTeacherReview(reviewsList, cfg.GitHub.TeacherLogins)
			// no reviews found -> skip the cell, it is stil on review
			if !found {
				continue
			}

			// if there are new changes after CHANGES_REQUESTED -> set "Awaiting Review" status
			// and send to AI-reviewer again
			if producer != nil && review.State == "CHANGES_REQUESTED" && review.CommitID != pullRequest.Head.SHA {
				// if cell status is Awaiting review we do not send it again
				if row.HomeworkValues[homeworkNumber] == string(spreadsheet.AwaitingReviewValue) {
					continue
				}

				result.homeworkResults = append(result.homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.AwaitingReviewValue,
					PullRequestURL: pullRequest.HTMLURL,
					UpdateLink:     true,
					Comment:        "Дата сдачи: " + pullRequest.CreatedAt.In(moscowTimeZone).Format("02.01.2006 15:04") + " (МСК)",
					UpdateComment:  true,
				})

				request := kafka.ReviewRequest{
					PullRequests: []kafka.PullRequest{
						{
							StudentID:      row.StudentID,
							URL:            pullRequest.HTMLURL,
							HomeworkNumber: homeworkNumber,
						},
					},
					Mode:     commentsReviewMode,
					TasksURL: cfg.TasksURL,
				}

				value, err := json.Marshal(request)
				if err != nil {
					log.Printf("не удалось сформировать запрос на ревью: student_id=%d, ДЗ %d, PR=%s — %v", row.StudentID, homeworkNumber, pullRequest.HTMLURL, err)
					continue
				}

				key := []byte(pullRequest.HTMLURL)
				if err := producer.Send(ctx, key, value); err != nil {
					log.Printf("не удалось отправить запрос на ревью: student_id=%d, ДЗ %d, PR=%s — %v", row.StudentID, homeworkNumber, pullRequest.HTMLURL, err)
					continue
				}
				log.Printf("повторный запрос на ревью отправлен: student_id=%d, ДЗ %d, PR=%s", row.StudentID, homeworkNumber, pullRequest.HTMLURL)

				continue
			}

			switch review.State {
			case "CHANGES_REQUESTED":
				result.homeworkResults = append(result.homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.NeedsChangesValue,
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
					UpdateComment:  true,
				})
			}
		}
	}

	log.Printf("проверка репозиториев GitHub завершена")

	return result
}

func logCellIssue(issue spreadsheet.CellIssue) {
	logMessage := issue.Comment
	if issue.LogMessage != "" {
		logMessage = issue.LogMessage
	}

	log.Printf("ошибка в таблице: строка %d, столбец %d: %s", issue.RowNumber, issue.ColumnNumber, logMessage)
}
