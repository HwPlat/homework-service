package main

import (
	"context"
	"log/slog"
	"os"
)

func main() {
	if err := run(context.Background()); err != nil {
		slog.Error("ошибка выполнения", "err", err)
		os.Exit(1)
	}
}
