package spreadsheet

import (
	"fmt"
	"strconv"
	"strings"
)

func validateTableStructure(rows [][]string, homeworkCount int) error {
	if len(rows) == 0 {
		return fmt.Errorf("лист пуст")
	}
	if err := validateHeader(rows[0], homeworkCount); err != nil {
		return fmt.Errorf("таблица не соответствует шаблону: %w", err)
	}

	studentIDToRow := make(map[int]int)

	for rowIndex := 1; rowIndex < len(rows); rowIndex++ {
		cells := rows[rowIndex]
		if len(cells) < StudentIDColumnNumber {
			continue
		}

		studentID, err := strconv.Atoi(strings.TrimSpace(cells[StudentIDColumnNumber-1]))
		if err != nil || studentID <= 0 {
			continue
		}

		rowNumber := rowIndex + 1
		if previousRowNumber, exists := studentIDToRow[studentID]; exists {
			return fmt.Errorf(
				"student_id %d повторяется в строках %d и %d",
				studentID,
				previousRowNumber,
				rowNumber,
			)
		}
		studentIDToRow[studentID] = rowNumber
	}

	return nil
}

func validateHeader(header []string, homeworkCount int) error {
	expectedHeader := []string{"student_id", "ФИО", "Репозиторий"}

	for homeworkNumber := 1; homeworkNumber <= homeworkCount; homeworkNumber++ {
		expectedHeader = append(expectedHeader, fmt.Sprintf("ДЗ %d", homeworkNumber))
	}

	if len(header) < len(expectedHeader) {
		return fmt.Errorf("ожидалось не менее %d столбцов, получено %d", len(expectedHeader), len(header))
	}

	for i, expected := range expectedHeader {
		actual := strings.TrimSpace(header[i])

		if actual != expected {
			return fmt.Errorf("столбец %d: ожидалось %q, получено %q", i+1, expected, actual)
		}
	}

	return nil
}
