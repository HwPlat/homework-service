package kafka

import (
	"context"
	"fmt"

	kafkago "github.com/segmentio/kafka-go"
)

type Producer struct {
	writer *kafkago.Writer
}

type ReviewRequest struct {
	PullRequests []PullRequest `json:"pull_requests"`
	Mode         string        `json:"mode"`
	TasksURL     string        `json:"homework_url"`
}

type PullRequest struct {
	StudentID      int    `json:"student_id"`
	URL            string `json:"url"`
	HomeworkNumber int    `json:"homework_number"`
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

func (p *Producer) Send(ctx context.Context, key, value []byte) error {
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
