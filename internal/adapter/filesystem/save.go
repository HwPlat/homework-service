package filesystem

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

const snapshotDir = "/tmp"
const snapshotFileMode = 0o600

func (f *FileWriter) Save(filename string, data []byte) error {
	path := filepath.Join(snapshotDir, filename)
	if err := os.WriteFile(path, data, snapshotFileMode); err != nil {
		return fmt.Errorf("не удалось сохранить таблицу %q: %w", path, err)
	}
	slog.Debug("таблица сохранена локально", "path", path)
	return nil
}
