package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/HwPlat/homework-service/internal/adapter/excel"
	"github.com/HwPlat/homework-service/internal/adapter/filesystem"
	"github.com/HwPlat/homework-service/internal/adapter/github"
	"github.com/HwPlat/homework-service/internal/adapter/kafka"
	"github.com/HwPlat/homework-service/internal/adapter/yandexdisk"
	"github.com/HwPlat/homework-service/internal/config"
	"github.com/HwPlat/homework-service/internal/usecase"
	"github.com/joho/godotenv"
	kafkago "github.com/segmentio/kafka-go"
)

const kafkaBrokerConnectTimeout = 5 * time.Second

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

	// if Kafka is configured, check broker availability before creating producer and consumer
	var reviewSender usecase.ReviewSender
	var reviewReceiver usecase.ReviewReceiver
	if kafkaConfig := cfg.Kafka; kafkaConfig != nil {
		var connectionErrors []error
		connected := false
		for _, broker := range kafkaConfig.Brokers {
			dialCtx, cancel := context.WithTimeout(ctx, kafkaBrokerConnectTimeout)
			connection, err := kafkago.DialContext(dialCtx, "tcp", broker)
			cancel()
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				connectionErrors = append(connectionErrors, fmt.Errorf("%s: %w", broker, err))
				continue
			}
			err = connection.Close()
			if err != nil {
				slog.Warn("не удалось закрыть проверочное соединение Kafka", "err", err)
			}
			connected = true
			break
		}

		if !connected {
			slog.Warn("Kafka недоступна, продолжается работа только с GitHub", "err", errors.Join(connectionErrors...))
		} else {
			producer, err := kafka.NewProducer(kafkaConfig.Brokers, kafkaConfig.Topic)
			if err != nil {
				return fmt.Errorf("не удалось создать Kafka producer: %w", err)
			}
			defer func() {
				err := producer.Close()
				if err != nil {
					slog.Error("ошибка закрытия Kafka producer", "err", err)
				}
			}()
			reviewSender = producer

			consumer, err := kafka.NewConsumer(kafkaConfig.Brokers, kafkaConfig.ResultTopic, kafkaConfig.GroupID)
			if err != nil {
				return fmt.Errorf("не удалось создать Kafka consumer: %w", err)
			}
			defer func() {
				if err := consumer.Close(); err != nil {
					slog.Error("ошибка закрытия Kafka consumer", "err", err)
				}
			}()
			reviewReceiver = consumer
		}
	}

	githubClient := github.NewClient(githubToken)

	yandexDiskClient := yandexdisk.NewClient(yandexDiskToken)

	tableProcessor := excel.NewProcessor()

	fileWriter := filesystem.NewFileWriter()

	service := usecase.New(yandexDiskClient, githubClient, reviewSender, reviewReceiver, tableProcessor, fileWriter)
	options := usecase.Options{
		TablePath:         cfg.YandexDisk.TablePath,
		SheetName:         cfg.YandexDisk.SheetName,
		TeacherLogins:     cfg.GitHub.TeacherLogins,
		RequiredCheckName: cfg.GitHub.RequiredCheckName,
		TasksURL:          cfg.TasksURL,
		HomeworkCount:     cfg.HomeworkCount,
	}

	// sync homework results with the table
	err = service.Execute(ctx, options)
	if err != nil {
		return err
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
