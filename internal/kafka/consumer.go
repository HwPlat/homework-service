package kafka

import (
	"context"
	"fmt"

	kafkago "github.com/segmentio/kafka-go"
)

type Consumer struct {
	reader *kafkago.Reader
}

type ReviewResult struct {
	Grade          int    `json:"rate"`
	HomeworkNumber int    `json:"hwNo"`
	Event          string `json:"event"`
	StudentID      int    `json:"student_id,omitempty"`
}

func NewConsumer(brokers []string, topic, groupID string) (*Consumer, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("не указан ни один адрес Kafka broker")
	}
	if topic == "" {
		return nil, fmt.Errorf("не указан Kafka topic результатов")
	}
	if groupID == "" {
		return nil, fmt.Errorf("не указан Kafka consumer group ID")
	}

	return &Consumer{
		reader: kafkago.NewReader(kafkago.ReaderConfig{
			Brokers: brokers,
			Topic:   topic,
			GroupID: groupID,
		}),
	}, nil
}

func (c *Consumer) Fetch(ctx context.Context) (kafkago.Message, error) {
	message, err := c.reader.FetchMessage(ctx)
	if err != nil {
		return kafkago.Message{}, fmt.Errorf("не удалось прочитать сообщение из Kafka: %w", err)
	}

	return message, nil
}

func (c *Consumer) Commit(ctx context.Context, messages ...kafkago.Message) error {
	if err := c.reader.CommitMessages(ctx, messages...); err != nil {
		return fmt.Errorf("не удалось подтвердить сообщения Kafka: %w", err)
	}

	return nil
}

func (c *Consumer) Close() error {
	if err := c.reader.Close(); err != nil {
		return fmt.Errorf("не удалось закрыть Kafka consumer: %w", err)
	}

	return nil
}
