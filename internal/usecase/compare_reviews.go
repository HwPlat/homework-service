package usecase

import (
	"fmt"
	"log/slog"
	"strconv"

	"github.com/HwPlat/homework-service/internal/domain"
	"github.com/HwPlat/homework-service/internal/dto"
)

type homeworkKey struct {
	rowNumber      int
	homeworkNumber int
}

func compareReviews(table dto.Table, githubResults []dto.HomeworkUpdate,
	aiResults []domain.AIReviewResult, homeworkCount int) ([]dto.HomeworkUpdate, []string) {
	studentIDToRow := make(map[int]dto.TableRow)
	updatesByHomework := make(map[homeworkKey]dto.HomeworkUpdate)
	conflicts := []string{}

	for _, row := range table.Rows {
		studentIDToRow[row.StudentID] = row
	}

	for _, githubResult := range githubResults {
		updatesByHomework[homeworkKey{
			rowNumber:      githubResult.RowNumber,
			homeworkNumber: githubResult.HomeworkNumber,
		}] = githubResult
	}

	for _, aiResult := range aiResults {
		row, exists := studentIDToRow[aiResult.StudentID]
		if !exists {
			slog.Warn("результат Kafka пропущен: студент не найден",
				"student_id", aiResult.StudentID, "homework", aiResult.HomeworkNumber)
			continue
		}

		if aiResult.HomeworkNumber <= 0 || aiResult.HomeworkNumber > homeworkCount {
			slog.Warn(
				"результат Kafka пропущен: некорректный номер ДЗ",
				"student_id", aiResult.StudentID, "homework", aiResult.HomeworkNumber,
			)
			continue
		}

		var aiValue domain.HomeworkValue
		var aiText string
		switch aiResult.Decision {
		case domain.AIReviewApproved:
			if aiResult.Grade < 1 {
				slog.Warn(
					"результат Kafka пропущен: оценка должна быть не меньше 1",
					"student_id", aiResult.StudentID, "homework", aiResult.HomeworkNumber, "grade", aiResult.Grade,
				)
				continue
			}
			aiValue = domain.GradeValue(aiResult.Grade)
			aiText = strconv.Itoa(aiResult.Grade)
		case domain.AIReviewChangesRequested:
			aiValue = domain.NeedsChangesValue
			aiText = string(domain.NeedsChangesValue)
		default:
			slog.Warn(
				"результат ревью пропущен: неизвестное решение",
				"student_id", aiResult.StudentID, "homework", aiResult.HomeworkNumber, "decision", aiResult.Decision,
			)
			continue
		}

		githubResult, exists := updatesByHomework[homeworkKey{
			rowNumber:      row.RowNumber,
			homeworkNumber: aiResult.HomeworkNumber,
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

			githubResult = dto.HomeworkUpdate{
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
		updatesByHomework[homeworkKey{
			rowNumber:      row.RowNumber,
			homeworkNumber: aiResult.HomeworkNumber,
		}] = githubResult
	}

	results := make([]dto.HomeworkUpdate, 0, len(updatesByHomework))

	for _, result := range updatesByHomework {
		results = append(results, result)
	}

	return results, conflicts
}
