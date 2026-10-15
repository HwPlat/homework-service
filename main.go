package main

import (
	"context"
	"log"
	"os"

	"github.com/HwPlat/homework-service/internal/config"
	"github.com/HwPlat/homework-service/internal/spreadsheet"
	"github.com/HwPlat/homework-service/internal/yandexdisk"
)

func main() {
	cfg, err := config.Load("config.yaml")
	if err != nil {
		log.Fatal(err)
	}

	token := os.Getenv("YANDEX_DISK_TOKEN")
	if token == "" {
		log.Fatal("YANDEX_DISK_TOKEN is required")
	}

	yandexDiskClient := yandexdisk.NewClient(token)

	data, err := yandexDiskClient.Download(context.Background(), cfg.YandexDisk.TablePath)
	if err != nil {
		log.Fatal(err)
	}

	if len(data) == 0 {
		log.Fatal("downloaded table is empty")
	}

	table, err := spreadsheet.Parse(data, cfg.YandexDisk.SheetName)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("loaded %d rows", len(table.Rows))
}
