package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/HwPlat/homework-service/internal/config"
	"github.com/HwPlat/homework-service/internal/github"
	"github.com/HwPlat/homework-service/internal/spreadsheet"
	"github.com/HwPlat/homework-service/internal/yandexdisk"
	"github.com/joho/godotenv"
)

func main() {
	// read config and env variables
	cfg, err := config.Load("config.yaml")
	if err != nil {
		log.Fatal(err)
	}

	if err := godotenv.Load(); err != nil {
		log.Printf("load .env: %v", err)
	}

	yandexDiskToken, exists := os.LookupEnv("YANDEX_DISK_TOKEN")
	if !exists || yandexDiskToken == "" {
		log.Fatal("YANDEX_DISK_TOKEN is required")
	}

	githubToken, exists := os.LookupEnv("GITHUB_TOKEN")
	if !exists || githubToken == "" {
		log.Fatal("GITHUB_TOKEN is required")
	}

	// connect to yandex disk and download xlsx file
	yandexDiskClient := yandexdisk.NewClient(yandexDiskToken)

	data, err := yandexDiskClient.Download(context.Background(), cfg.YandexDisk.TablePath)
	if err != nil {
		log.Fatal(err)
	}

	table, err := spreadsheet.Parse(data, cfg.YandexDisk.SheetName, cfg.HomeworkCount)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("parsed %d students, found %d row issues", len(table.Rows), len(table.Issues))
	fmt.Println()

	for _, issue := range table.Issues {
		log.Printf("row %d: %s", issue.RowNumber, issue.Message)
	}
	fmt.Println()

	// connect to github
	githubClient := github.NewClient(githubToken)

	// range on students
	for _, row := range table.Rows {
		_, err := githubClient.GetRepository(context.Background(), row.GitHubRepository)
		if err != nil {
			log.Printf("check GitHub repository %q: %v", row.GitHubRepository, err)
			continue
		}

		// get PRs
		pullRequests, err := githubClient.ListPullRequests(context.Background(), row.GitHubRepository)
		if err != nil {
			log.Printf("list pull requests for repository %q: %v", row.GitHubRepository, err)
			continue
		}

		homeworkNumberToPullRequest := make(map[int]github.PullRequest)

		// range on PRs
		for _, pullRequest := range pullRequests {
			// get task number from PR title
			homeworkNumber, err := github.ExtractHomeworkNumber(pullRequest.Title, cfg.HomeworkCount)
			if err != nil {
				log.Printf(
					"pull request %q: parse homework number from title %q: %v",
					pullRequest.HTMLURL,
					pullRequest.Title,
					err,
				)
				continue
			}

			existing, exists := homeworkNumberToPullRequest[homeworkNumber]
			if !exists || pullRequest.Number > existing.Number {
				homeworkNumberToPullRequest[homeworkNumber] = pullRequest
			}
		}

		for homeworkNumber, pullRequest := range homeworkNumberToPullRequest {
			// check pull request reviews
			reviews, err := githubClient.ListPullRequestReviews(context.Background(), row.GitHubRepository, strconv.Itoa(pullRequest.Number))
			if err != nil {
				log.Printf(
					"pull request %q: list reviews for homework %d: %v",
					pullRequest.HTMLURL,
					homeworkNumber,
					err,
				)
				continue
			}

			review, found := github.FindLatestTeacherReview(reviews, cfg.GitHub.TeacherLogins)
			if !found {
				log.Printf(
					"pull request %q: no teacher review for homework %d",
					pullRequest.HTMLURL,
					homeworkNumber,
				)
				continue
			}

			if review.State == "CHANGES_REQUESTED" && review.CommitID != pullRequest.Head.SHA {
				log.Printf(
					"pull request %q: homework %d has new commits",
					pullRequest.HTMLURL,
					homeworkNumber,
				)
				continue
			}

			switch review.State {
			case "CHANGES_REQUESTED":
				log.Printf(
					"pull request %q: homework %d: needs changes",
					pullRequest.HTMLURL,
					homeworkNumber,
				)

			case "APPROVED":
				grade, err := github.ExtractGrade(review.Body)
				if err != nil {
					log.Printf(
						"pull request %q: parse grade for homework %d: %v",
						pullRequest.HTMLURL,
						homeworkNumber,
						err,
					)
					continue
				}

				log.Printf(
					"pull request %q: homework %d: grade=%d",
					pullRequest.HTMLURL,
					homeworkNumber,
					grade,
				)
			}
		}
	}
}
