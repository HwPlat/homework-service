package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/HwPlat/homework-service/internal/config"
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

	// test download
	if len(data) == 0 {
		log.Fatal("downloaded table is empty")
	}

	log.Printf(
		"downloaded %d bytes, content type: %s", len(data), http.DetectContentType(data))

	const outputPath = "/tmp/homework-table.xlsx"

	if err := os.WriteFile(outputPath, data, 0o600); err != nil {
		log.Fatalf("save downloaded table: %v", err)
	}

	log.Printf("table saved to %s", outputPath)
}
