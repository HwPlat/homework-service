package spreadsheet

import (
	"fmt"
	"strconv"
	"strings"
)

func validateTableStructure(rows [][]string, homeworkCount int) (RequiredColumnNumbers, error) {
	if len(rows) == 0 {
		return RequiredColumnNumbers{}, fmt.Errorf("лист пуст")
	}
	columnNumbers, err := validateHeader(rows[0], homeworkCount)
	if err != nil {
		return RequiredColumnNumbers{}, fmt.Errorf("таблица не соответствует шаблону: %w", err)
	}

	studentIDToRow := make(map[int]int)

	for rowIndex := 1; rowIndex < len(rows); rowIndex++ {
		cells := rows[rowIndex]
		if len(cells) < columnNumbers.StudentID {
			continue
		}

		studentID, err := strconv.Atoi(strings.TrimSpace(cells[columnNumbers.StudentID-1]))
		if err != nil || studentID <= 0 {
			continue
		}

		rowNumber := rowIndex + 1
		if previousRowNumber, exists := studentIDToRow[studentID]; exists {
			return RequiredColumnNumbers{}, fmt.Errorf(
				"student_id %d повторяется в строках %d и %d",
				studentID,
				previousRowNumber,
				rowNumber,
			)
		}
		studentIDToRow[studentID] = rowNumber
	}

	return columnNumbers, nil
}

func validateHeader(header []string, homeworkCount int) (RequiredColumnNumbers, error) {
	requiredHeaders := []string{StudentIDHeader, StudentNameHeader, RepositoryHeader}

	for homeworkNumber := 1; homeworkNumber <= homeworkCount; homeworkNumber++ {
		requiredHeaders = append(requiredHeaders, fmt.Sprintf("ДЗ %d", homeworkNumber))
	}

	headerToColumns := make(map[string][]int)
	for index, value := range header {
		name := strings.TrimSpace(value)
		headerToColumns[name] = append(headerToColumns[name], index+1)
	}

	for _, name := range requiredHeaders {
		columnNumbers, exists := headerToColumns[name]
		if !exists {
			return RequiredColumnNumbers{}, fmt.Errorf("обязательный столбец %q не найден", name)
		}
		if len(columnNumbers) > 1 {
			return RequiredColumnNumbers{}, fmt.Errorf("обязательный столбец %q повторяется", name)
		}
	}

	columnNumbers := RequiredColumnNumbers{
		StudentID:   headerToColumns[StudentIDHeader][0],
		StudentName: headerToColumns[StudentNameHeader][0],
		Repository:  headerToColumns[RepositoryHeader][0],
		Homeworks:   make(map[int]int, homeworkCount),
	}
	for homeworkNumber := 1; homeworkNumber <= homeworkCount; homeworkNumber++ {
		columnNumbers.Homeworks[homeworkNumber] = headerToColumns[fmt.Sprintf("ДЗ %d", homeworkNumber)][0]
	}

	return columnNumbers, nil
}
