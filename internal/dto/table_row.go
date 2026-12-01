package dto

type TableRow struct {
	RowNumber        int
	StudentID        int
	Name             string
	GitHubRepository string
	GradedHomeworks  map[int]bool
	HomeworkValues   map[int]string
}
