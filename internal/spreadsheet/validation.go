package spreadsheet

import (
	"fmt"
	"strings"
)

func validateHeader(header []string, homeworkCount int) error {
	expectedHeader := []string{"student_id", "ФИО", "Репозиторий"}

	for homeworkNumber := 1; homeworkNumber <= homeworkCount; homeworkNumber++ {
		expectedHeader = append(expectedHeader, fmt.Sprintf("ДЗ %d", homeworkNumber))
	}

	if len(header) < len(expectedHeader) {
		return fmt.Errorf("expected at least %d columns, got %d", len(expectedHeader), len(header))
	}

	for i, expected := range expectedHeader {
		actual := strings.TrimSpace(header[i])

		if actual != expected {
			return fmt.Errorf("column %d: expected %q, got %q", i+1, expected, actual)
		}
	}

	return nil
}
