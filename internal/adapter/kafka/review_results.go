package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/HwPlat/homework-service/internal/domain"
	"github.com/HwPlat/homework-service/internal/dto"
	"github.com/HwPlat/homework-service/internal/usecase"
	kafkago "github.com/segmentio/kafka-go"
)

const reviewResultsReadTimeout = 10 * time.Second

func (c *Consumer) ReadReviewResults(ctx context.Context) (usecase.ReviewBatch, error) {
	readCtx, cancel := context.WithTimeout(ctx, reviewResultsReadTimeout)
	defer cancel()

	var results []domain.AIReviewResult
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

		messages = append(messages, message)

		var result dto.AIReviewResult
		if err := json.Unmarshal(message.Value, &result); err != nil {
			slog.Warn(
				"результат Kafka пропущен: некорректный JSON",
				"topic", message.Topic, "partition", message.Partition, "offset", message.Offset, "err", err,
			)
			continue
		}

		if result.Event != domain.AIReviewApproved && result.Event != domain.AIReviewChangesRequested {
			slog.Warn(
				"результат Kafka пропущен: неизвестное событие",
				"student_id", result.StudentID, "homework", result.HomeworkNumber, "event", result.Event,
			)
			continue
		}

		results = append(results, domain.AIReviewResult{
			StudentID:      result.StudentID,
			HomeworkNumber: result.HomeworkNumber,
			Decision:       result.Event,
			Grade:          result.Grade,
		})
	}
}
