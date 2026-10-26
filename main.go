package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/HwPlat/homework-service/internal/config"
	"github.com/HwPlat/homework-service/internal/github"
	"github.com/HwPlat/homework-service/internal/spreadsheet"
	"github.com/HwPlat/homework-service/internal/yandexdisk"
	"github.com/joho/godotenv"
)

func logCellIssue(issue spreadsheet.CellIssue) {
	logMessage := issue.Comment
	if issue.LogMessage != "" {
		logMessage = issue.LogMessage
	}

	log.Printf("ошибка в таблице: строка %d, столбец %d: %s", issue.RowNumber, issue.ColumnNumber, logMessage)
}

func main() {
	// read config and env variables
	cfg, err := config.Load("config.yaml")
	if err != nil {
		log.Fatal(err)
	}

	if err := godotenv.Load(); err != nil {
		log.Printf("не удалось загрузить .env: %v", err)
	}

	yandexDiskToken, exists := os.LookupEnv("YANDEX_DISK_TOKEN")
	if !exists || yandexDiskToken == "" {
		log.Fatal("не указан YANDEX_DISK_TOKEN")
	}

	githubToken, exists := os.LookupEnv("GITHUB_TOKEN")
	if !exists || githubToken == "" {
		log.Fatal("не указан GITHUB_TOKEN")
	}

	// connect to yandex disk, download xlsx file and parse it
	yandexDiskClient := yandexdisk.NewClient(yandexDiskToken)

	data, err := yandexDiskClient.Download(context.Background(), cfg.YandexDisk.TablePath)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("таблица скачана из %s", cfg.YandexDisk.TablePath)

	table, err := spreadsheet.Parse(data, cfg.YandexDisk.SheetName, cfg.HomeworkCount)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("обработано строк студентов: %d", len(table.Rows))

	// connect to github
	githubClient := github.NewClient(githubToken)
	moscowTimeZone := time.FixedZone("МСК", 3*60*60)

	// changes to be written in xslx
	var homeworkResults []spreadsheet.HomeworkResult
	var checkedRepositoryRows []int

	// logging
	// firstly issues after table parsing
	cellIssues := table.CellIssues
	for _, issue := range cellIssues {
		logCellIssue(issue)
	}

	// later issues (from GitHub for example)
	addCellIssue := func(issue spreadsheet.CellIssue) {
		cellIssues = append(cellIssues, issue)
		logCellIssue(issue)
	}

	log.Printf("начата проверка репозиториев GitHub: %d", len(table.Rows))

	// range on students
	for _, row := range table.Rows {
		if len(row.GradedHomeworks) == cfg.HomeworkCount {
			continue
		}

		// get PRs
		pullRequests, err := githubClient.ListPullRequests(context.Background(), row.GitHubRepository)
		if err != nil {
			addCellIssue(spreadsheet.CellIssue{
				RowNumber:    row.RowNumber,
				ColumnNumber: spreadsheet.RepositoryColumnNumber,
				Comment:      err.Error(),
				LogMessage: fmt.Sprintf(
					"не удалось получить список PR репозитория https://github.com/%s: %v",
					row.GitHubRepository,
					err,
				),
			})
			continue
		}
		checkedRepositoryRows = append(checkedRepositoryRows, row.RowNumber)

		homeworkNumberToPullRequest := make(map[int]github.PullRequest)

		// range on PRs
		for _, pullRequest := range pullRequests {
			// get task number from PR title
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

			// find relevant PR for each homework
			pullRequest, exists := homeworkNumberToPullRequest[homeworkNumber]
			// no PR -> empty cell
			if !exists {
				homeworkResults = append(homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.EmptyValue,
				})
				continue
			}

			// check that all GitHub Checks have passed
			allChecksSuccessful, err := githubClient.AreAllChecksSuccessful(context.Background(), row.GitHubRepository, pullRequest.Head.SHA)
			if err != nil {
				addCellIssue(spreadsheet.CellIssue{
					RowNumber:    row.RowNumber,
					ColumnNumber: spreadsheet.RepositoryColumnNumber + homeworkNumber,
					Comment:      err.Error(),
					LogMessage: fmt.Sprintf(
						"не удалось получить GitHub Checks для PR %q, ДЗ %d: %v",
						pullRequest.HTMLURL,
						homeworkNumber,
						err,
					),
				})
				continue
			}

			if !allChecksSuccessful {
				continue
			}

			// list PR reviews
			reviews, err := githubClient.ListPullRequestReviews(context.Background(), row.GitHubRepository, strconv.Itoa(pullRequest.Number))
			if err != nil {
				addCellIssue(spreadsheet.CellIssue{
					RowNumber:    row.RowNumber,
					ColumnNumber: spreadsheet.RepositoryColumnNumber + homeworkNumber,
					Comment:      err.Error(),
					LogMessage: fmt.Sprintf(
						"не удалось получить список ревью PR %q для ДЗ %d: %v",
						pullRequest.HTMLURL,
						homeworkNumber,
						err,
					),
				})
				continue
			}

			review, found := github.FindLatestTeacherReview(reviews, cfg.GitHub.TeacherLogins)
			if !found {
				homeworkResults = append(homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.AwaitingReviewValue,
					PullRequestURL: pullRequest.HTMLURL,
					Comment:        "Дата сдачи: " + pullRequest.CreatedAt.In(moscowTimeZone).Format("02.01.2006 15:04") + " (МСК)",
				})
				continue
			}

			// new commit after requested changes
			if review.State == "CHANGES_REQUESTED" && review.CommitID != pullRequest.Head.SHA {
				homeworkResults = append(homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.AwaitingReviewValue,
					PullRequestURL: pullRequest.HTMLURL,
					Comment:        "Дата сдачи: " + pullRequest.CreatedAt.In(moscowTimeZone).Format("02.01.2006 15:04") + " (МСК)",
				})
				continue
			}

			switch review.State {
			case "CHANGES_REQUESTED":
				homeworkResults = append(homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.NeedsChangesValue,
					PullRequestURL: pullRequest.HTMLURL,
				})

			case "APPROVED":
				grade, err := github.ExtractGrade(review.Body)
				if err != nil {
					addCellIssue(spreadsheet.CellIssue{
						RowNumber:    row.RowNumber,
						ColumnNumber: spreadsheet.RepositoryColumnNumber + homeworkNumber,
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

				homeworkResults = append(homeworkResults, spreadsheet.HomeworkResult{
					RowNumber:      row.RowNumber,
					HomeworkNumber: homeworkNumber,
					Value:          spreadsheet.GradeValue(grade),
					PullRequestURL: pullRequest.HTMLURL,
				})
			}
		}
	}
	log.Printf("проверка репозиториев GitHub завершена: обработано студентов — %d/%d, результатов ДЗ — %d, ошибок в ячейках — %d", len(table.Rows), len(table.Rows), len(homeworkResults), len(cellIssues))

	// download fresh table
	log.Printf("таблица повторно скачивается перед объединением изменений")
	freshData, err := yandexDiskClient.Download(context.Background(), cfg.YandexDisk.TablePath)
	if err != nil {
		log.Fatalf("не удалось повторно скачать таблицу: %v", err)
	}

	// merge data of two tables
	mergeResult, err := spreadsheet.Merge(data, freshData, table, cfg.YandexDisk.SheetName, cfg.HomeworkCount, checkedRepositoryRows, homeworkResults, cellIssues)
	if err != nil {
		log.Fatalf("не удалось объединить изменения таблицы: %v", err)
	}
	for _, conflict := range mergeResult.Conflicts {
		log.Printf("изменение сервиса пропущено: %s", conflict)
	}
	if !mergeResult.HasChanges {
		log.Printf("таблица не изменилась, загрузка не требуется")
		return
	}
	updatedData := mergeResult.Data
	log.Printf("изменения сервиса объединены со свежей таблицей")

	const outputPath = "/tmp/homework-platform-updated.xlsx"

	if err := os.WriteFile(outputPath, updatedData, 0o600); err != nil {
		log.Fatalf("не удалось сохранить обновлённую таблицу: %v", err)
	}
	log.Printf("обновлённая таблица сохранена в %s", outputPath)

	const uploadPath = "/hw-platform/students-updated.xlsx"

	log.Printf("начата загрузка обновлённой таблицы в %s", uploadPath)
	if err := yandexDiskClient.Upload(context.Background(), uploadPath, updatedData, false); err != nil {
		log.Fatalf("не удалось загрузить обновлённую таблицу: %v", err)
	}
	log.Printf("обновлённая таблица загружена в %s", uploadPath)
}
