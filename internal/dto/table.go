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

type TableRow struct {
	RowNumber        int
	StudentID        int
	Name             string
	GitHubRepository string
	GradedHomeworks  map[int]bool
	HomeworkValues   map[int]string
}

type CellIssue struct {
	RowNumber    int
	ColumnNumber int
	Comment      string
	LogMessage   string
}
