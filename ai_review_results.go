package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/HwPlat/homework-service/internal/kafka"
	kafkago "github.com/segmentio/kafka-go"
)

func readAIReviewResults(ctx context.Context, consumer *kafka.Consumer) ([]kafka.ReviewResult, []kafkago.Message, error) {
	readCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var results []kafka.ReviewResult
	var messages []kafkago.Message

	for {
		message, err := consumer.Fetch(readCtx)
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			if errors.Is(err, context.DeadlineExceeded) {
				return results, messages, nil
			}
			return nil, nil, err
		}

		var result kafka.ReviewResult
		if err := json.Unmarshal(message.Value, &result); err != nil {
			slog.Warn(
				"результат Kafka пропущен: некорректный JSON",
				"topic", message.Topic, "partition", message.Partition, "offset", message.Offset, "err", err,
			)
			messages = append(messages, message)
			continue
		}

		results = append(results, result)
		messages = append(messages, message)
	}
}
