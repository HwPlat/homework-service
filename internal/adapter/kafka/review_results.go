package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/HwPlat/homework-service/internal/dto"
	"github.com/HwPlat/homework-service/internal/usecase"
	kafkago "github.com/segmentio/kafka-go"
)

const reviewResultsReadTimeout = 10 * time.Second

func (c *Consumer) ReadReviewResults(ctx context.Context) (usecase.ReviewBatch, error) {
	readCtx, cancel := context.WithTimeout(ctx, reviewResultsReadTimeout)
	defer cancel()

	var results []dto.ReviewResult
	var messages []kafkago.Message

	for {
		message, err := c.fetch(readCtx)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if errors.Is(err, context.DeadlineExceeded) {
				return &reviewBatch{
					results:  results,
					messages: messages,
					consumer: c,
				}, nil
			}
			return nil, err
		}

		var result dto.ReviewResult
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
