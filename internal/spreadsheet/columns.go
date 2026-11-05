package spreadsheet

const (
	StudentIDHeader   = "student_id"
	StudentNameHeader = "ФИО"
	RepositoryHeader  = "Репозиторий"
)

// required columns numbers
type RequiredColumnNumbers struct {
	StudentID   int
	StudentName int
	Repository  int
	Homeworks   map[int]int
}

// find the required column in the new table by its column number in the old table
func (newColumnNumbers RequiredColumnNumbers) correspondingColumn(oldColumnNumbers RequiredColumnNumbers, oldColumnNumber int) (int, bool) {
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
