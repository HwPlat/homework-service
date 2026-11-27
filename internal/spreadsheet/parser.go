package spreadsheet

import (
	"bytes"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type Row struct {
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

type Table struct {
	Rows                  []Row
	CellIssues            []CellIssue
	RequiredColumnNumbers RequiredColumnNumbers
	sourceRows            [][]string
}

func extractGitHubRepository(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("ссылка на GitHub репозиторий не указана")
	}

	if !strings.Contains(value, "://") {
		value = "https://" + value
	}

	githubRepositoryURL, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("некорректная ссылка на GitHub репозиторий")
	}

	if githubRepositoryURL.Hostname() != "github.com" {
		return "", fmt.Errorf("некорректная ссылка на GitHub репозиторий")
	}

	path := strings.Trim(githubRepositoryURL.Path, "/")
	parts := strings.Split(path, "/")

	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("некорректная ссылка на GitHub репозиторий")
	}

	repository := strings.TrimSuffix(parts[1], ".git")
	if repository == "" {
		return "", fmt.Errorf("некорректная ссылка на GitHub репозиторий")
	}

	return parts[0] + "/" + repository, nil
}

func parseRows(rows [][]string, homeworkCount int, columnNumbers RequiredColumnNumbers) Table {
	table := Table{RequiredColumnNumbers: columnNumbers}
	lastRequiredColumn := max(columnNumbers.StudentID, columnNumbers.StudentName, columnNumbers.Repository)
	for _, columnNumber := range columnNumbers.Homeworks {
		lastRequiredColumn = max(lastRequiredColumn, columnNumber)
	}

	for i := range len(rows) {
		cells := rows[i]
		rowNumber := i + 2

		// skip empty rows
		if strings.TrimSpace(strings.Join(cells, "")) == "" {
			continue
		}

		// add "empty cells" for missing required cells so they can be safely validated below
		for len(cells) < lastRequiredColumn {
			cells = append(cells, "")
		}

		// student_id check
		studentIDValue := strings.TrimSpace(cells[columnNumbers.StudentID-1])
		studentID, err := strconv.Atoi(studentIDValue)
		if err != nil {
			table.CellIssues = append(table.CellIssues, CellIssue{
				RowNumber:    rowNumber,
				ColumnNumber: columnNumbers.StudentID,
				Comment:      fmt.Sprintf("student_id %q должен быть целым числом", studentIDValue),
			})
			continue
		}

		if studentID <= 0 {
			table.CellIssues = append(table.CellIssues, CellIssue{
				RowNumber:    rowNumber,
				ColumnNumber: columnNumbers.StudentID,
				Comment:      "student_id должен быть больше нуля",
			})
			continue
		}

		// student name check
		name := strings.TrimSpace(cells[columnNumbers.StudentName-1])
		if name == "" {
			table.CellIssues = append(table.CellIssues, CellIssue{
				RowNumber:    rowNumber,
				ColumnNumber: columnNumbers.StudentName,
				Comment:      `столбец "ФИО" пуст`,
			})
			continue
		}

		// repository link check
		githubRepository, err := extractGitHubRepository(cells[columnNumbers.Repository-1])
		if err != nil {
			table.CellIssues = append(table.CellIssues, CellIssue{
				RowNumber:    rowNumber,
				ColumnNumber: columnNumbers.Repository,
				Comment:      err.Error(),
				LogMessage: fmt.Sprintf(
					"%s: %q",
					err,
					strings.TrimSpace(cells[columnNumbers.Repository-1]),
				),
			})
			continue
		}

		// remember current values and mark already graded homeworks
		gradedHomeworks := make(map[int]bool)
		homeworkValues := make(map[int]string)
		for homeworkNumber := 1; homeworkNumber <= homeworkCount; homeworkNumber++ {
			columnNumber := columnNumbers.Homeworks[homeworkNumber]
			value := strings.TrimSpace(cells[columnNumber-1])
			homeworkValues[homeworkNumber] = value
			if _, err := strconv.Atoi(value); err == nil {
				gradedHomeworks[homeworkNumber] = true
			}
		}

		table.Rows = append(table.Rows, Row{
			RowNumber:        rowNumber,
			StudentID:        studentID,
			Name:             name,
			GitHubRepository: githubRepository,
			GradedHomeworks:  gradedHomeworks,
			HomeworkValues:   homeworkValues,
		})
	}

	return table
}

func Parse(data []byte, sheetName string, homeworkCount int) (Table, error) {
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return Table{}, fmt.Errorf("не удалось открыть файл Excel: %w", err)
	}

	defer func() {
		_ = file.Close()
	}()

	// read cell values from worksheet into rows
	rows, err := file.GetRows(sheetName)
	if err != nil {
		return Table{}, fmt.Errorf("не удалось прочитать лист %q: %w", sheetName, err)
	}
	columnNumbers, err := validateTableStructure(rows, homeworkCount)
	if err != nil {
		return Table{}, err
	}

	// parse data rows without the header
	table := parseRows(rows[1:], homeworkCount, columnNumbers)
	table.sourceRows = rows

	return table, nil
}
