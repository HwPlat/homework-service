package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/HwPlat/homework-service/internal/config"
	"github.com/HwPlat/homework-service/internal/github"
	"github.com/HwPlat/homework-service/internal/spreadsheet"
	"github.com/HwPlat/homework-service/internal/yandexdisk"
	"github.com/joho/godotenv"
)

func run(ctx context.Context) error {
	// load config
	cfg, err := config.Load("config.yaml")
	if err != nil {
		return err
	}

	// load .env
	if err := godotenv.Load(); err != nil {
		log.Printf("не удалось загрузить .env: %v", err)
	}

	// read required tokens
	yandexDiskToken, exists := os.LookupEnv("YANDEX_DISK_TOKEN")
	if !exists || yandexDiskToken == "" {
		return fmt.Errorf("не указан необходимый YANDEX_DISK_TOKEN")
	}

	githubToken, exists := os.LookupEnv("GITHUB_TOKEN")
	if !exists || githubToken == "" {
		return fmt.Errorf("не указан необходимый GITHUB_TOKEN")
	}

	// download data from disk
	yandexDiskClient := yandexdisk.NewClient(yandexDiskToken)
	data, err := yandexDiskClient.Download(ctx, cfg.YandexDisk.TablePath)
	if err != nil {
		return err
	}
	log.Printf("таблица скачана из %s", cfg.YandexDisk.TablePath)

	const originalTablePath = "/tmp/homework-platform-original.xlsx"
	if err := os.WriteFile(originalTablePath, data, 0o600); err != nil {
		return fmt.Errorf("не удалось сохранить исходную таблицу: %w", err)
	}
	log.Printf("исходная таблица сохранена в %s", originalTablePath)

	table, err := spreadsheet.Parse(data, cfg.YandexDisk.SheetName, cfg.HomeworkCount)
	if err != nil {
		return err
	}
	log.Printf("обработано строк студентов: %d", len(table.Rows))

	// check students' homeworks
	githubClient := github.NewClient(githubToken)
	checkResult := checkHomeworks(ctx, githubClient, table, cfg)

	// upload table to disk
	log.Printf("таблица повторно скачивается перед объединением изменений")
	freshData, err := yandexDiskClient.Download(ctx, cfg.YandexDisk.TablePath)
	if err != nil {
		return fmt.Errorf("не удалось повторно скачать таблицу: %w", err)
	}

	mergeResult, err := spreadsheet.Merge(data, freshData, table, cfg.YandexDisk.SheetName, cfg.HomeworkCount, checkResult.checkedRepositoryRows, checkResult.homeworkResults, checkResult.cellIssues)
	if err != nil {
		return fmt.Errorf("не удалось объединить изменения таблицы: %w", err)
	}
	for _, conflict := range mergeResult.Conflicts {
		log.Printf("изменение сервиса пропущено: %s", conflict)
	}
	if !mergeResult.HasChanges {
		log.Printf("таблица не изменилась, загрузка не требуется")
		return nil
	}
	updatedData := mergeResult.Data
	log.Printf("изменения сервиса объединены со свежей таблицей")

	const outputPath = "/tmp/homework-platform-updated.xlsx"
	if err := os.WriteFile(outputPath, updatedData, 0o600); err != nil {
		return fmt.Errorf("не удалось сохранить обновлённую таблицу: %w", err)
	}
	log.Printf("обновлённая таблица сохранена в %s", outputPath)

	log.Printf("начата загрузка обновлённой таблицы в %s", cfg.YandexDisk.TablePath)
	if err := yandexDiskClient.Upload(ctx, cfg.YandexDisk.TablePath, updatedData, true); err != nil {
		return fmt.Errorf("не удалось загрузить обновлённую таблицу: %w", err)
	}
	log.Printf("обновлённая таблица загружена в %s", cfg.YandexDisk.TablePath)

	return nil
}
