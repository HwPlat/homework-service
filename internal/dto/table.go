package dto

type RequiredColumnNumbers struct {
	StudentID   int
	StudentName int
	Repository  int
	Homeworks   map[int]int
}

type Table struct {
	Rows                  []TableRow
	CellIssues            []CellIssue
	RequiredColumnNumbers RequiredColumnNumbers
}
