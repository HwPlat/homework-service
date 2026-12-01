package kafka

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/HwPlat/homework-service/internal/dto"
	kafkago "github.com/segmentio/kafka-go"
)

type Producer struct {
	writer *kafkago.Writer
}

func NewProducer(brokers []string, topic string) (*Producer, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("не указан ни один адрес Kafka broker")
	}
	if topic == "" {
		return nil, fmt.Errorf("не указан Kafka topic")
	}

	return &Producer{
		writer: &kafkago.Writer{
			Addr:         kafkago.TCP(brokers...),
			Topic:        topic,
			Balancer:     &kafkago.Hash{},
			RequiredAcks: kafkago.RequireAll,
		},
	}, nil
}

func (p *Producer) send(ctx context.Context, key, value []byte) error {
	message := kafkago.Message{
		Key:   key,
		Value: value,
	}

	if err := p.writer.WriteMessages(ctx, message); err != nil {
		return fmt.Errorf("не удалось отправить сообщение в Kafka: %w", err)
	}

	return nil
}

func (p *Producer) Close() error {
	if err := p.writer.Close(); err != nil {
		return fmt.Errorf("не удалось закрыть Kafka producer: %w", err)
	}

	return nil
}

func (p *Producer) SendReviewRequest(ctx context.Context, request dto.ReviewRequest) error {
	value, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("не удалось сформировать запрос на ревью: %w", err)
	}

	if len(request.PullRequests) == 0 {
		return fmt.Errorf("список PR пуст")
	}

	key := []byte(request.PullRequests[0].URL)
	if err := p.send(ctx, key, value); err != nil {
		return fmt.Errorf("не удалось отправить запрос на ревью: %w", err)
	}

	return nil
}
