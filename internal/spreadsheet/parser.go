package spreadsheet

import (
	"bytes"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const requiredColumnsNumber = 3

type Row struct {
	RowNumber        int
	StudentID        int
	Name             string
	GitHubRepository string
}

type Issue struct {
	RowNumber int
	Message   string
}

type Table struct {
	Rows   []Row
	Issues []Issue
}

func extractGitHubRepository(value string) (string, error) {
	value = strings.TrimSpace(value)

	githubRepositoryURL, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("parse GitHub URL: %w", err)
	}

	if githubRepositoryURL.Hostname() != "github.com" {
		return "", fmt.Errorf("unexpected GitHub host %q", githubRepositoryURL.Hostname())
	}

	path := strings.Trim(githubRepositoryURL.Path, "/")
	parts := strings.Split(path, "/")

	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("invalid GitHub repository URL %q", value)
	}

	repository := strings.TrimSuffix(parts[1], ".git")
	if repository == "" {
		return "", fmt.Errorf("invalid GitHub repository URL %q", value)
	}

	return parts[0] + "/" + repository, nil
}

func parseRows(rows [][]string) Table {
	var table Table

	for i := range len(rows) {
		cells := rows[i]
		rowNumber := i + 2

		if len(cells) == 0 {
			continue
		}

		// number of columns restriction
		if len(cells) < requiredColumnsNumber {
			table.Issues = append(table.Issues, Issue{
				RowNumber: rowNumber,
				Message:   fmt.Sprintf("expected at least %d cells", requiredColumnsNumber),
			})
			continue
		}

		// student_id check
		studentIDValue := strings.TrimSpace(cells[0])
		studentID, err := strconv.Atoi(studentIDValue)
		if err != nil {
			table.Issues = append(table.Issues, Issue{
				RowNumber: rowNumber,
				Message:   fmt.Sprintf("student_id %q must be an integer", studentIDValue),
			})
			continue
		}

		if studentID <= 0 {
			table.Issues = append(table.Issues, Issue{
				RowNumber: rowNumber,
				Message:   "student_id must be greater than zero",
			})
			continue
		}

		// student name check
		name := strings.TrimSpace(cells[1])
		if name == "" {
			table.Issues = append(table.Issues, Issue{
				RowNumber: rowNumber,
				Message:   `column "ФИО" is empty`,
			})
			continue
		}

		// repository link check
		githubRepository, err := extractGitHubRepository(cells[2])
		if err != nil {
			table.Issues = append(table.Issues, Issue{
				RowNumber: rowNumber,
				Message:   err.Error(),
			})
			continue
		}

		table.Rows = append(table.Rows, Row{
			RowNumber:        rowNumber,
			StudentID:        studentID,
			Name:             name,
			GitHubRepository: githubRepository,
		})
	}

	return table
}

func Parse(data []byte, sheetName string, homeworkCount int) (Table, error) {
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return Table{}, fmt.Errorf("open Excel file: %w", err)
	}

	defer func() {
		_ = file.Close()
	}()

	rows, err := file.GetRows(sheetName)
	if err != nil {
		return Table{}, fmt.Errorf("read sheet %q: %w", sheetName, err)
	}

	if len(rows) == 0 {
		return Table{}, fmt.Errorf("sheet %q is empty", sheetName)
	}

	// validate table structure
	if err := validateHeader(rows[0], homeworkCount); err != nil {
		return Table{}, fmt.Errorf("validate table structure: %w", err)
	}

	// then parse rows
	table := parseRows(rows[1:])

	return table, nil
}
