package kafka

import (
	"context"

	"github.com/HwPlat/homework-service/internal/dto"
	kafkago "github.com/segmentio/kafka-go"
)

type reviewBatch struct {
	results  []dto.ReviewResult
	messages []kafkago.Message
	consumer *Consumer
}

func (r *reviewBatch) Results() []dto.ReviewResult {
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
