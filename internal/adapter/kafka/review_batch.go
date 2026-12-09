package kafka

import (
	"context"

	"github.com/HwPlat/homework-service/internal/domain"
	kafkago "github.com/segmentio/kafka-go"
)

type reviewBatch struct {
	results  []domain.AIReviewResult
	messages []kafkago.Message
	consumer *Consumer
}

func (r *reviewBatch) Results() []domain.AIReviewResult {
	return r.results
}

func (r *reviewBatch) Commit(ctx context.Context) error {
	if len(r.messages) == 0 {
		return nil
	}

	err := r.consumer.commit(ctx, r.messages...)
	if err != nil {
		return err
	}

	return nil
}
