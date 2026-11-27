package main

import (
	"fmt"
	"log"
	"strconv"

	"github.com/HwPlat/homework-service/internal/kafka"
	"github.com/HwPlat/homework-service/internal/spreadsheet"
)

type homeworkKey struct {
	RowNumber      int
	HomeworkNumber int
}

func compareReviews(table spreadsheet.Table, githubResults []spreadsheet.HomeworkResult, aiResults []kafka.ReviewResult, homeworkCount int) ([]spreadsheet.HomeworkResult, []string) {
	studentIDToRow := make(map[int]spreadsheet.Row)
	cellToGithubResult := make(map[homeworkKey]spreadsheet.HomeworkResult)
	conflicts := []string{}

	for _, row := range table.Rows {
		studentIDToRow[row.StudentID] = row
	}

	for _, githubResult := range githubResults {
		cellToGithubResult[homeworkKey{
			RowNumber:      githubResult.RowNumber,
			HomeworkNumber: githubResult.HomeworkNumber,
		}] = githubResult
	}

	for _, aiResult := range aiResults {
		row, exists := studentIDToRow[aiResult.StudentID]
		if !exists {
			log.Printf(
				"результат Kafka пропущен: student_id=%d, ДЗ %d — студент не найден",
				aiResult.StudentID,
				aiResult.HomeworkNumber)
			continue
		}

		if aiResult.HomeworkNumber <= 0 || aiResult.HomeworkNumber > homeworkCount {
			log.Printf(
				"результат Kafka пропущен: student_id=%d, ДЗ %d — некорректный номер ДЗ",
				aiResult.StudentID,
				aiResult.HomeworkNumber,
			)
			continue
		}

		var aiValue spreadsheet.HomeworkValue
		var aiText string
		switch aiResult.Event {
		case "APPROVE":
			if aiResult.Grade < 1 {
				log.Printf(
					"результат Kafka пропущен: student_id=%d, ДЗ %d — оценка %d должна быть не меньше 1",
					aiResult.StudentID,
					aiResult.HomeworkNumber,
					aiResult.Grade,
				)
				continue
			}
			aiValue = spreadsheet.GradeValue(aiResult.Grade)
			aiText = strconv.Itoa(aiResult.Grade)
		case "REQUEST_CHANGES":
			aiValue = spreadsheet.NeedsChangesValue
			aiText = string(spreadsheet.NeedsChangesValue)
		default:
			log.Printf(
				"результат Kafka пропущен: student_id=%d, ДЗ %d — неизвестное событие %q",
				aiResult.StudentID,
				aiResult.HomeworkNumber,
				aiResult.Event,
			)
			continue
		}

		githubResult, exists := cellToGithubResult[homeworkKey{
			RowNumber:      row.RowNumber,
			HomeworkNumber: aiResult.HomeworkNumber,
		}]

		// if GitHub has no planned change for this cell,
		// compare the Kafka result with its original (table) value
		if !exists {
			currentValue := row.HomeworkValues[aiResult.HomeworkNumber]

			if currentValue != aiText {
				conflicts = append(conflicts, fmt.Sprintf(
					"student_id=%d, ДЗ %d: таблица — %q, Kafka — %q; выбран результат Kafka",
					aiResult.StudentID,
					aiResult.HomeworkNumber,
					currentValue,
					aiText,
				))
			}

			githubResult = spreadsheet.HomeworkResult{
				RowNumber:      row.RowNumber,
				HomeworkNumber: aiResult.HomeworkNumber,
			}
			// if results exists and these values are not equal ->
			// 	we give priority to the value from kafka
		} else if githubResult.Value != aiValue {
			conflicts = append(conflicts, fmt.Sprintf(
				"student_id=%d, ДЗ %d: GitHub — %v, Kafka — %v; выбран результат Kafka",
				aiResult.StudentID,
				aiResult.HomeworkNumber,
				githubResult.Value,
				aiValue,
			))
		}

		githubResult.Value = aiValue
		githubResult.Comment = ""
		githubResult.UpdateComment = true
		cellToGithubResult[homeworkKey{
			RowNumber:      row.RowNumber,
			HomeworkNumber: aiResult.HomeworkNumber,
		}] = githubResult
	}

	results := make([]spreadsheet.HomeworkResult, 0, len(cellToGithubResult))

	for _, result := range cellToGithubResult {
		results = append(results, result)
	}

	return results, conflicts
}
