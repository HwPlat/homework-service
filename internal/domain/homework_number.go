package domain

import (
	"fmt"
	"regexp"
	"strconv"
)

var numberPattern = regexp.MustCompile(`[0-9]+`)

func ExtractHomeworkNumber(title string, homeworkCount int) (int, error) {
	numbers := numberPattern.FindAllString(title, -1)

	if len(numbers) == 0 {
		return 0, fmt.Errorf("заголовок PR %q не содержит номера ДЗ", title)
	}

	homeworkNumber, err := strconv.Atoi(numbers[0])
	if err != nil {
		return 0, fmt.Errorf("не удалось преобразовать номер ДЗ %q в число: %w", numbers[0], err)
	}

	// repeated equal numbers are allowed, but different numbers are ambiguous
	for _, number := range numbers[1:] {
		parsedNumber, err := strconv.Atoi(number)
		if err != nil {
			return 0, fmt.Errorf("не удалось преобразовать номер ДЗ %q в число: %w", number, err)
		}

		if parsedNumber != homeworkNumber {
			return 0, fmt.Errorf("заголовок PR %q содержит разные номера ДЗ", title)
		}
	}

	if homeworkNumber < 1 || homeworkNumber > homeworkCount {
		return 0, fmt.Errorf("номер ДЗ %d находится вне диапазона 1..%d", homeworkNumber, homeworkCount)
	}

	return homeworkNumber, nil
}
