package excel

import "github.com/HwPlat/homework-service/internal/dto"

const (
	studentIDHeader   = "student_id"
	studentNameHeader = "ФИО"
	repositoryHeader  = "Репозиторий"
)

// find the required column in the new table by its column number in the old table
func correspondingColumn(oldColumnNumbers dto.RequiredColumnNumbers,
	newColumnNumbers dto.RequiredColumnNumbers, oldColumnNumber int) (int, bool) {
	switch oldColumnNumber {
	case oldColumnNumbers.StudentID:
		return newColumnNumbers.StudentID, true
	case oldColumnNumbers.StudentName:
		return newColumnNumbers.StudentName, true
	case oldColumnNumbers.Repository:
		return newColumnNumbers.Repository, true
	}

	for homeworkNumber, columnNumber := range oldColumnNumbers.Homeworks {
		if oldColumnNumber == columnNumber {
			return newColumnNumbers.Homeworks[homeworkNumber], true
		}
	}

	return 0, false
}
