package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/HwPlat/homework-service/internal/config"
	"github.com/HwPlat/homework-service/internal/github"
	"github.com/HwPlat/homework-service/internal/kafka"
	"github.com/HwPlat/homework-service/internal/spreadsheet"
	"github.com/HwPlat/homework-service/internal/yandexdisk"
	"github.com/joho/godotenv"
	kafkago "github.com/segmentio/kafka-go"
)

func run(ctx context.Context) error {
	// load config
	cfg, err := config.Load("config.yaml")
	if err != nil {
		return err
	}

	// check Kafka connection before processing the table
	var connectionErrors []error
	connected := false
	for _, broker := range cfg.Kafka.Brokers {
		dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		conn, err := kafkago.DialContext(dialCtx, "tcp", broker)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			connectionErrors = append(connectionErrors, fmt.Errorf("%s: %w", broker, err))
			continue
		}
		if err := conn.Close(); err != nil {
			log.Printf("не удалось закрыть проверочное соединение Kafka: %v", err)
		}
		connected = true
		break
	}
	if !connected {
		log.Printf("Kafka недоступна, продолжается работа только с GitHub: %v", errors.Join(connectionErrors...))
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
	log.Printf("из таблицы прочитано студентов: %d", len(table.Rows))

	// initialize Kafka producer and consumer
	var producer *kafka.Producer
	var consumer *kafka.Consumer
	if connected {
		producer, err = kafka.NewProducer(
			cfg.Kafka.Brokers,
			cfg.Kafka.Topic,
		)
		if err != nil {
			return fmt.Errorf("не удалось создать Kafka producer: %w", err)
		}
		defer func() {
			if err := producer.Close(); err != nil {
				log.Printf("%v", err)
			}
		}()

		consumer, err = kafka.NewConsumer(
			cfg.Kafka.Brokers,
			cfg.Kafka.ResultTopic,
			cfg.Kafka.GroupID,
		)
		if err != nil {
			return fmt.Errorf("не удалось создать Kafka consumer: %w", err)
		}
		defer func() {
			if err := consumer.Close(); err != nil {
				log.Printf("%v", err)
			}
		}()

	}

	// create github client
	githubClient := github.NewClient(githubToken)

	// check students' homeworks
	checkResult := checkHomeworks(ctx, githubClient, table, producer, cfg)

	// read and process Kafka results
	var reviewResults []kafka.ReviewResult
	var messages []kafkago.Message
	if consumer != nil {
		reviewResults, messages, err = readAIReviewResults(ctx, consumer)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("не удалось прочитать результаты Kafka, используются только данные GitHub: %v", err)
			reviewResults = nil
			messages = nil
		}
	}

	// compare AI rewiever results with results in table from github and log conflicts
	homeworkResults, conflicts := compareReviews(
		table,
		checkResult.homeworkResults,
		reviewResults,
		cfg.HomeworkCount,
	)
	for _, conflict := range conflicts {
		log.Printf("расхождение результатов ревью: %s", conflict)
	}

	// upload table to disk
	log.Printf("таблица повторно скачивается перед объединением изменений")
	freshData, err := yandexDiskClient.Download(ctx, cfg.YandexDisk.TablePath)
	if err != nil {
		return fmt.Errorf("не удалось повторно скачать таблицу: %w", err)
	}

	mergeResult, err := spreadsheet.Merge(data, freshData, table, cfg.YandexDisk.SheetName, cfg.HomeworkCount, checkResult.checkedRepositoryRows, homeworkResults, checkResult.cellIssues)
	if err != nil {
		return fmt.Errorf("не удалось объединить изменения таблицы: %w", err)
	}
	for _, conflict := range mergeResult.Conflicts {
		log.Printf("изменение сервиса пропущено: %s", conflict)
	}
	if !mergeResult.HasChanges {
		log.Printf("таблица не изменилась, загрузка не требуется")
		if len(messages) > 0 {
			if err := consumer.Commit(ctx, messages...); err != nil {
				return err
			}
		}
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

	// commit offsets of processed Kafka messages
	if len(messages) > 0 {
		if err := consumer.Commit(ctx, messages...); err != nil {
			return err
		}
	}

	return nil
}
