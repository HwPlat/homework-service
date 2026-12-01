package excel

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/HwPlat/homework-service/internal/dto"
)

func validateTableStructure(rows [][]string, homeworkCount int) (dto.RequiredColumnNumbers, error) {
	if len(rows) == 0 {
		return dto.RequiredColumnNumbers{}, fmt.Errorf("лист пуст")
	}
	columnNumbers, err := validateHeader(rows[0], homeworkCount)
	if err != nil {
		return dto.RequiredColumnNumbers{}, fmt.Errorf("таблица не соответствует шаблону: %w", err)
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
			return dto.RequiredColumnNumbers{}, fmt.Errorf(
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

func validateHeader(header []string, homeworkCount int) (dto.RequiredColumnNumbers, error) {
	requiredHeaders := []string{studentIDHeader, studentNameHeader, repositoryHeader}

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
			return dto.RequiredColumnNumbers{}, fmt.Errorf("обязательный столбец %q не найден", name)
		}
		if len(columnNumbers) > 1 {
			return dto.RequiredColumnNumbers{}, fmt.Errorf("обязательный столбец %q повторяется", name)
		}
	}

	columnNumbers := dto.RequiredColumnNumbers{
		StudentID:   headerToColumns[studentIDHeader][0],
		StudentName: headerToColumns[studentNameHeader][0],
		Repository:  headerToColumns[repositoryHeader][0],
		Homeworks:   make(map[int]int, homeworkCount),
	}
	for homeworkNumber := 1; homeworkNumber <= homeworkCount; homeworkNumber++ {
		columnNumbers.Homeworks[homeworkNumber] = headerToColumns[fmt.Sprintf("ДЗ %d", homeworkNumber)][0]
	}

	return columnNumbers, nil
}
