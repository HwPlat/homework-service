package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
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

	slog.Info("начата проверка репозиториев GitHub")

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
				slog.Warn("PR пропущен", "student_id", row.StudentID, "pr", pullRequest.HTMLURL, "err", err)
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
				slog.Error(
					"не удалось получить GitHub Checks",
					"student_id", row.StudentID,
					"homework", homeworkNumber,
					"pr", pullRequest.HTMLURL,
					"err", err,
				)
				continue
			}
			// if checks aren't succesfull we do not edit this cell
			if !checksSuccessful {
				continue
			}

			// list PR's reviews and find the latest review
			// only APPROVED and CHANGES_REQUESTED from configured teachers count
			reviewsList, err := client.ListPullRequestReviews(ctx, row.GitHubRepository, strconv.Itoa(pullRequest.Number))
			if err != nil {
				slog.Error("не удалось получить список ревью PR", "student_id", row.StudentID, "homework", homeworkNumber, "pr", pullRequest.HTMLURL, "err", err)
				continue
			}

			review, found := github.FindLatestTeacherReview(reviewsList, cfg.GitHub.TeacherLogins)
			// no review found -> set AwaitingReviewValue,
			// then, if request hasn't been sent yet (the cell is empty),
			// send review request to AI-reviewer, if possible
			if !found {
				homeworkResult := spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.AwaitingReviewValue,
					PullRequestURL: pullRequest.HTMLURL,
					UpdateLink:     true,
					Comment:        "Дата сдачи: " + pullRequest.CreatedAt.In(moscowTimeZone).Format("02.01.2006 15:04") + " (МСК)",
					UpdateComment:  true,
				}

				result.homeworkResults = append(result.homeworkResults, homeworkResult)

				if producer != nil && row.HomeworkValues[homeworkNumber] == "" {
					err := sendForAIreview(ctx, producer, row, pullRequest, homeworkNumber, cfg.TasksURL)
					if err != nil {
						slog.Error("ошибка отправки на ревью", "student_id", row.StudentID, "homework", homeworkNumber, "pr", pullRequest.HTMLURL, "err", err)
						continue
					}

					slog.Info("запрос на ревью отправлен", "student_id", row.StudentID, "homework", homeworkNumber, "pr", pullRequest.HTMLURL)
				}

				continue
			}

			switch review.State {
			// if there are new changes after CHANGES_REQUESTED
			// and latest cell value is not AwaitingReviewValue -> set AwaitingReviewValue
			// and send review request to AI-reviewer, if possible
			case "CHANGES_REQUESTED":
				if review.CommitID != pullRequest.Head.SHA {
					if row.HomeworkValues[homeworkNumber] != string(spreadsheet.AwaitingReviewValue) {
						homeworkResult := spreadsheet.HomeworkResult{
							RowNumber:      row.RowNumber,
							HomeworkNumber: homeworkNumber,
							Value:          spreadsheet.AwaitingReviewValue,
							PullRequestURL: pullRequest.HTMLURL,
							UpdateLink:     true,
							Comment:        "Дата сдачи: " + pullRequest.CreatedAt.In(moscowTimeZone).Format("02.01.2006 15:04") + " (МСК)",
							UpdateComment:  true,
						}
						result.homeworkResults = append(result.homeworkResults, homeworkResult)

						if producer != nil {
							err := sendForAIreview(ctx, producer, row, pullRequest, homeworkNumber, cfg.TasksURL)
							if err != nil {
								slog.Error("ошибка отправки на ревью", "student_id", row.StudentID, "homework", homeworkNumber, "pr", pullRequest.HTMLURL, "err", err)
								continue
							}

							slog.Info("повторный запрос на ревью отправлен", "student_id", row.StudentID, "homework", homeworkNumber, "pr", pullRequest.HTMLURL)
						}
					}
				} else {
					// if there are no new changes after CHANGES_REQUESTED
					// and latest cell value is not NeedsChangesValue -> set NeedsChangesValue
					if row.HomeworkValues[homeworkNumber] != string(spreadsheet.NeedsChangesValue) {
						homeworkResult := spreadsheet.HomeworkResult{
							RowNumber:      row.RowNumber,
							HomeworkNumber: homeworkNumber,
							Value:          spreadsheet.NeedsChangesValue,
							PullRequestURL: pullRequest.HTMLURL,
							UpdateLink:     true,
						}
						result.homeworkResults = append(result.homeworkResults, homeworkResult)
					}
				}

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

	slog.Info("проверка репозиториев GitHub завершена")

	return result
}

func sendForAIreview(ctx context.Context, producer *kafka.Producer, row spreadsheet.Row,
	pullRequest github.PullRequest, homeworkNumber int, tasksURL string) error {

	request := kafka.ReviewRequest{
		PullRequests: []kafka.PullRequest{
			{
				StudentID:      row.StudentID,
				URL:            pullRequest.HTMLURL,
				HomeworkNumber: homeworkNumber,
			},
		},
		Mode:     commentsReviewMode,
		TasksURL: tasksURL,
	}

	value, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("не удалось сформировать запрос на ревью: %w", err)
	}

	key := []byte(pullRequest.HTMLURL)
	if err := producer.Send(ctx, key, value); err != nil {
		return fmt.Errorf("не удалось отправить запрос на ревью: %w", err)
	}

	return nil
}

func logCellIssue(issue spreadsheet.CellIssue) {
	logMessage := issue.Comment
	if issue.LogMessage != "" {
		logMessage = issue.LogMessage
	}

	slog.Error("ошибка в ячейке таблицы", "row", issue.RowNumber, "column", issue.ColumnNumber, "details", logMessage)
}
