package domain

import (
	"fmt"
	"regexp"
	"strconv"
)

var gradePattern = regexp.MustCompile(`^\s*([0-9]+)\s*/\s*([0-9]+)`)

func ExtractGrade(body string) (int, error) {
	match := gradePattern.FindStringSubmatch(body)

	if match == nil {
		return 0, fmt.Errorf("текст ревью не начинается с оценки")
	}

	grade, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, fmt.Errorf("не удалось преобразовать оценку %q в число: %w", match[1], err)
	}

	if grade < 1 {
		return 0, fmt.Errorf("оценка %d должна быть не меньше 1", grade)
	}

	maxGrade, err := strconv.Atoi(match[2])
	if err != nil {
		return 0, fmt.Errorf("не удалось преобразовать максимальную оценку %q в число: %w", match[2], err)
	}

	if maxGrade <= 0 {
		return 0, fmt.Errorf("максимальная оценка должна быть больше нуля")
	}

	if grade > maxGrade {
		return 0, fmt.Errorf("оценка %d превышает максимальную оценку %d", grade, maxGrade)
	}

	return grade, nil
}
