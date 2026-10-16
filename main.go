package main

import (
	"context"
	"log"
	"os"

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

	if len(data) == 0 {
		log.Fatal("downloaded table is empty")
	}

	table, err := spreadsheet.Parse(data, cfg.YandexDisk.SheetName)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("loaded %d rows, skipped %d rows", len(table.Rows), len(table.Issues))
	log.Print("skipped rows:")
	for _, issue := range table.Issues {
		log.Printf("row %d: %s", issue.RowNumber, issue.Message)
	}
	log.Print("others:")

	// connect to github
	githubClient := github.NewClient(githubToken)

	for _, row := range table.Rows {
		repository, err := githubClient.GetRepository(context.Background(), row.GitHubRepository)
		if err != nil {
			log.Printf("check GitHub repository %q: %v", row.GitHubRepository, err)
			continue
		}

		log.Printf("GitHub repository found: %s", repository.FullName)
	}
}
