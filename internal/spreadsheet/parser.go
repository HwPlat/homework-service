package spreadsheet

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"

	"github.com/xuri/excelize/v2"
)

type Row struct {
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

func Parse(data []byte, sheetName string) (Table, error) {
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

	var table Table
	for i := 1; i < len(rows); i++ {
		cells := rows[i]

		if len(cells) == 0 {
			continue
		}

		if len(cells) < 3 {
			table.Issues = append(table.Issues, Issue{
				RowNumber: i + 1,
				Message:   "expected at least 3 cells",
			})

			continue
		}

		githubRepository, err := extractGitHubRepository(cells[2])
		if err != nil {
			table.Issues = append(table.Issues, Issue{
				RowNumber: i + 1,
				Message:   err.Error(),
			})

			continue
		}

		table.Rows = append(table.Rows, Row{
			Name:             strings.TrimSpace(cells[1]),
			GitHubRepository: githubRepository,
		})
	}

	return table, nil
}
