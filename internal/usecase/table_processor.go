package usecase

import "github.com/HwPlat/homework-service/internal/dto"

type TableProcessor interface {
	Merge(originalData []byte, freshData []byte, parsedTable dto.Table, sheetName string, homeworkCount int,
		checkedRepositoryRows []int, results []dto.HomeworkUpdate, cellIssues []dto.CellIssue) (dto.MergeResult, error)
	Parse(data []byte, sheetName string, homeworkCount int) (dto.Table, error)
}
