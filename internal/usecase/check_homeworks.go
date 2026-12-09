package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/HwPlat/homework-service/internal/domain"
	"github.com/HwPlat/homework-service/internal/dto"
)

const commentsReviewMode = "comments"

type homeworkCheckResult struct {
	homeworkUpdates       []dto.HomeworkUpdate
	checkedRepositoryRows []int
	cellIssues            []dto.CellIssue
}

func checkHomeworks(ctx context.Context, opt Options, githubClient GitHubClient,
	table dto.Table, reviewSender ReviewSender) homeworkCheckResult {
	result := homeworkCheckResult{cellIssues: table.CellIssues}
	moscowTimeZone := time.FixedZone("МСК", 3*60*60)

	// logging cell issues
	for _, issue := range result.cellIssues {
		logCellIssue(issue)
	}

	addCellIssue := func(issue dto.CellIssue) {
		result.cellIssues = append(result.cellIssues, issue)
		logCellIssue(issue)
	}

	slog.Info("начата проверка репозиториев GitHub")

	for _, row := range table.Rows {
		// skip students whose all homeworks are already graded
		if len(row.GradedHomeworks) == opt.HomeworkCount {
			continue
		}

		// fetch all students' PRs
		pullRequests, err := githubClient.ListPullRequests(ctx, row.GitHubRepository)
		if err != nil {
			addCellIssue(dto.CellIssue{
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
		homeworkNumberToPullRequest := make(map[int]dto.GitHubPullRequest)
		for _, pullRequest := range pullRequests {
			homeworkNumber, err := domain.ExtractHomeworkNumber(pullRequest.Title, opt.HomeworkCount)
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
		for homeworkNumber := 1; homeworkNumber <= opt.HomeworkCount; homeworkNumber++ {
			// skip already graded HWs
			if row.GradedHomeworks[homeworkNumber] {
				continue
			}

			// corresponding PR
			pullRequest, exists := homeworkNumberToPullRequest[homeworkNumber]
			// if it doesn't exist -> student haven't submitted solution to this HW yet (empty cell)
			if !exists {
				result.homeworkUpdates = append(result.homeworkUpdates, dto.HomeworkUpdate{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          domain.EmptyValue,
					UpdateLink:     true,
					UpdateComment:  true,
				})
				continue
			}

			// list github checks and check if required check is successful
			// if checks aren't succesfull we do not edit this cell
			checkRuns, err := githubClient.ListCheckRuns(ctx, row.GitHubRepository, pullRequest.Head.SHA)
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

			checksSuccessful := domain.IsRequiredCheckSuccessfulOrMissing(checkRuns, opt.RequiredCheckName)

			if !checksSuccessful {
				continue
			}

			// list PR's reviews and find the latest review
			// only APPROVED and CHANGES_REQUESTED from configured teachers count
			reviewsList, err := githubClient.ListPullRequestReviews(ctx, row.GitHubRepository, strconv.Itoa(pullRequest.Number))
			if err != nil {
				slog.Error("не удалось получить список ревью PR", "student_id", row.StudentID, "homework", homeworkNumber, "pr", pullRequest.HTMLURL, "err", err)
				continue
			}

			review, found := domain.FindLatestTeacherReview(reviewsList, opt.TeacherLogins)
			// no review found -> set AwaitingReviewValue,
			// then, if request hasn't been sent yet (the cell is empty),
			// send review request to AI-reviewer, if possible
			if !found {
				homeworkResult := dto.HomeworkUpdate{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          domain.AwaitingReviewValue,
					PullRequestURL: pullRequest.HTMLURL,
					UpdateLink:     true,
					Comment:        "Дата сдачи: " + pullRequest.CreatedAt.In(moscowTimeZone).Format("02.01.2006 15:04") + " (МСК)",
					UpdateComment:  true,
				}

				result.homeworkUpdates = append(result.homeworkUpdates, homeworkResult)

				if reviewSender != nil && row.HomeworkValues[homeworkNumber] == "" {
					err := sendForAIReview(ctx, reviewSender, row, pullRequest, homeworkNumber, opt.TasksURL)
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
			case domain.GitHubReviewChangesRequested:
				if review.CommitID != pullRequest.Head.SHA {
					if row.HomeworkValues[homeworkNumber] != string(domain.AwaitingReviewValue) {
						homeworkResult := dto.HomeworkUpdate{
							RowNumber:      row.RowNumber,
							HomeworkNumber: homeworkNumber,
							Value:          domain.AwaitingReviewValue,
							PullRequestURL: pullRequest.HTMLURL,
							UpdateLink:     true,
							Comment:        "Дата сдачи: " + pullRequest.CreatedAt.In(moscowTimeZone).Format("02.01.2006 15:04") + " (МСК)",
							UpdateComment:  true,
						}
						result.homeworkUpdates = append(result.homeworkUpdates, homeworkResult)

						if reviewSender != nil {
							err := sendForAIReview(ctx, reviewSender, row, pullRequest, homeworkNumber, opt.TasksURL)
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
					if row.HomeworkValues[homeworkNumber] != string(domain.NeedsChangesValue) {
						homeworkResult := dto.HomeworkUpdate{
							RowNumber:      row.RowNumber,
							HomeworkNumber: homeworkNumber,
							Value:          domain.NeedsChangesValue,
							PullRequestURL: pullRequest.HTMLURL,
							UpdateLink:     true,
						}
						result.homeworkUpdates = append(result.homeworkUpdates, homeworkResult)
					}
				}

			case domain.GitHubReviewApproved:
				grade, err := domain.ExtractGrade(review.Body)
				if err != nil {
					addCellIssue(dto.CellIssue{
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

				result.homeworkUpdates = append(result.homeworkUpdates, dto.HomeworkUpdate{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          domain.GradeValue(grade),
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

func sendForAIReview(ctx context.Context, reviewSender ReviewSender, row dto.TableRow,
	pullRequest dto.GitHubPullRequest, homeworkNumber int, tasksURL string) error {

	request := dto.ReviewRequest{
		PullRequests: []dto.ReviewRequestItem{
			{
				StudentID:      row.StudentID,
				URL:            pullRequest.HTMLURL,
				HomeworkNumber: homeworkNumber,
			},
		},
		Mode:     commentsReviewMode,
		TasksURL: tasksURL,
	}

	err := reviewSender.SendReviewRequest(ctx, request)
	if err != nil {
		return err
	}

	return nil
}

func logCellIssue(issue dto.CellIssue) {
	logMessage := issue.Comment
	if issue.LogMessage != "" {
		logMessage = issue.LogMessage
	}

	slog.Error("ошибка в ячейке таблицы", "row", issue.RowNumber, "column", issue.ColumnNumber, "details", logMessage)
}
