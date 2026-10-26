package config

import (
	"fmt"
	"os"

	"go.yaml.in/yaml/v3"
)

type Config struct {
	YandexDisk    YandexDisk `yaml:"yandex_disk"`
	GitHub        GitHub     `yaml:"github"`
	HomeworkCount int        `yaml:"homework_count"`
}

type YandexDisk struct {
	TablePath string `yaml:"table_path"`
	SheetName string `yaml:"sheet_name"`
}

type GitHub struct {
	TeacherLogins []string `yaml:"teacher_logins"`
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

	if cfg.YandexDisk.TablePath == "" {
		return Config{}, fmt.Errorf("не указан yandex_disk.table_path")
	}

	if cfg.YandexDisk.SheetName == "" {
		return Config{}, fmt.Errorf("не указан yandex_disk.sheet_name")
	}

	if cfg.HomeworkCount <= 0 {
		return Config{}, fmt.Errorf("homework_count должен быть больше нуля")
	}

	return cfg, nil
}
