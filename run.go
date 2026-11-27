package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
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

	// configure the default logger using the level from the config
	logLevel, err := parseLogLevel(cfg.LogLevel)
	if err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: logLevel,
	})))

	// load .env
	if err := godotenv.Load(); err != nil {
		slog.Warn("не удалось загрузить .env", "err", err)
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
	slog.Info("таблица скачана", "path", cfg.YandexDisk.TablePath)

	const originalTablePath = "/tmp/homework-platform-original.xlsx"
	if err := os.WriteFile(originalTablePath, data, 0o600); err != nil {
		return fmt.Errorf("не удалось сохранить исходную таблицу: %w", err)
	}
	slog.Debug("исходная таблица сохранена локально", "path", originalTablePath)

	table, err := spreadsheet.Parse(data, cfg.YandexDisk.SheetName, cfg.HomeworkCount)
	if err != nil {
		return err
	}
	slog.Info("из таблицы прочитано студентов", "count", len(table.Rows))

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
			slog.Warn("не удалось закрыть проверочное соединение Kafka", "err", err)
		}
		connected = true
		break
	}
	if !connected {
		slog.Warn("Kafka недоступна, продолжается работа только с GitHub", "err", errors.Join(connectionErrors...))
	}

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
				slog.Error("ошибка закрытия Kafka producer", "err", err)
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
				slog.Error("ошибка закрытия Kafka consumer", "err", err)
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
			slog.Warn("не удалось прочитать результаты Kafka, используются только данные GitHub", "err", err)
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
		slog.Warn("расхождение результатов ревью", "details", conflict)
	}

	// upload table to disk
	slog.Debug("таблица повторно скачивается перед объединением изменений")
	freshData, err := yandexDiskClient.Download(ctx, cfg.YandexDisk.TablePath)
	if err != nil {
		return fmt.Errorf("не удалось повторно скачать таблицу: %w", err)
	}

	mergeResult, err := spreadsheet.Merge(data, freshData, table, cfg.YandexDisk.SheetName, cfg.HomeworkCount, checkResult.checkedRepositoryRows, homeworkResults, checkResult.cellIssues)
	if err != nil {
		return fmt.Errorf("не удалось объединить изменения таблицы: %w", err)
	}
	for _, conflict := range mergeResult.Conflicts {
		slog.Warn("изменение сервиса пропущено", "details", conflict)
	}
	if !mergeResult.HasChanges {
		slog.Info("таблица не изменилась, загрузка не требуется")
		if len(messages) > 0 {
			if err := consumer.Commit(ctx, messages...); err != nil {
				return err
			}
		}
		return nil
	}
	updatedData := mergeResult.Data
	slog.Debug("изменения сервиса объединены со свежей таблицей")

	const updatedTablePath = "/tmp/homework-platform-updated.xlsx"
	if err := os.WriteFile(updatedTablePath, updatedData, 0o600); err != nil {
		return fmt.Errorf("не удалось сохранить обновлённую таблицу: %w", err)
	}
	slog.Debug("обновлённая таблица сохранена локально", "path", updatedTablePath)

	slog.Info("начата загрузка обновлённой таблицы", "path", cfg.YandexDisk.TablePath)
	if err := yandexDiskClient.Upload(ctx, cfg.YandexDisk.TablePath, updatedData, true); err != nil {
		return fmt.Errorf("не удалось загрузить обновлённую таблицу: %w", err)
	}
	slog.Info("обновлённая таблица загружена", "path", cfg.YandexDisk.TablePath)

	// commit offsets of processed Kafka messages
	if len(messages) > 0 {
		if err := consumer.Commit(ctx, messages...); err != nil {
			return err
		}
	}

	return nil
}

func parseLogLevel(value string) (slog.Level, error) {
	var logLevel slog.Level

	if value == "" {
		return slog.LevelInfo, nil
	}

	err := logLevel.UnmarshalText([]byte(strings.ToUpper(value)))
	if err != nil {
		return slog.LevelInfo, fmt.Errorf("invalid logger level %q: %w", value, err)
	}

	return logLevel, nil
}
