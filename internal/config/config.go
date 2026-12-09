package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

const defaultRequiredCheckName = "grade"

type Config struct {
	YandexDisk    YandexDisk `yaml:"yandex_disk"`
	GitHub        GitHub     `yaml:"github"`
	Kafka         *Kafka     `yaml:"kafka"`
	TasksURL      string     `yaml:"tasks_url"`
	HomeworkCount int        `yaml:"homework_count"`
	LogLevel      string     `yaml:"log_level"`
}

type YandexDisk struct {
	TablePath string `yaml:"table_path"`
	SheetName string `yaml:"sheet_name"`
}

type GitHub struct {
	TeacherLogins     []string `yaml:"teacher_logins"`
	RequiredCheckName string   `yaml:"required_check_name"`
}

type Kafka struct {
	Brokers     []string `yaml:"brokers"`
	Topic       string   `yaml:"topic"`
	ResultTopic string   `yaml:"result_topic"`
	GroupID     string   `yaml:"group_id"`
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("не удалось прочитать файл конфигурации: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("не удалось обработать файл конфигурации: %w", err)
	}

	cfg.GitHub.RequiredCheckName = strings.TrimSpace(cfg.GitHub.RequiredCheckName)
	if cfg.GitHub.RequiredCheckName == "" {
		cfg.GitHub.RequiredCheckName = defaultRequiredCheckName
	}

	if strings.TrimSpace(cfg.YandexDisk.TablePath) == "" {
		return Config{}, fmt.Errorf("не указан yandex_disk.table_path")
	}

	if strings.TrimSpace(cfg.YandexDisk.SheetName) == "" {
		return Config{}, fmt.Errorf("не указан yandex_disk.sheet_name")
	}

	if cfg.HomeworkCount <= 0 {
		return Config{}, fmt.Errorf("homework_count должен быть больше нуля")
	}

	cfg.TasksURL = strings.TrimSpace(cfg.TasksURL)
	if cfg.TasksURL == "" {
		return Config{}, fmt.Errorf("не задана ссылка на условия заданий")
	}
	tasksURL, err := url.Parse(cfg.TasksURL)
	if err != nil || (tasksURL.Scheme != "https" && tasksURL.Scheme != "http") || tasksURL.Host != "github.com" {
		return Config{}, fmt.Errorf("ссылка на условия заданий должна вести на GitHub и начинаться с http:// или https://")
	}

	if cfg.Kafka == nil {
		return cfg, nil
	}

	if len(cfg.Kafka.Brokers) == 0 {
		return Config{}, fmt.Errorf("не указан kafka.brokers")
	}

	for _, broker := range cfg.Kafka.Brokers {
		if strings.TrimSpace(broker) == "" {
			return Config{}, fmt.Errorf("kafka.brokers содержит пустой адрес брокера")
		}
	}

	if strings.TrimSpace(cfg.Kafka.Topic) == "" {
		return Config{}, fmt.Errorf("не указан kafka.topic")
	}

	if strings.TrimSpace(cfg.Kafka.ResultTopic) == "" {
		return Config{}, fmt.Errorf("не указан kafka.result_topic")
	}

	if cfg.Kafka.Topic == cfg.Kafka.ResultTopic {
		return Config{}, fmt.Errorf("kafka.topic и kafka.result_topic должны отличаться")
	}

	if strings.TrimSpace(cfg.Kafka.GroupID) == "" {
		return Config{}, fmt.Errorf("не указан kafka.group_id")
	}

	return cfg, nil
}
