package spreadsheet

import (
	"bytes"
	"fmt"

	"github.com/xuri/excelize/v2"
)

type Row struct {
	Name        string
	GitHubLogin string
}

type Table struct {
	Rows []Row
}

func Parse(data []byte, sheetName string) (Table, error) {
	// открыть Excel;
	// найти лист;
	// прочитать строки;
	// собрать Table.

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

		if len(cells) < 3 {
			continue
		}

		table.Rows = append(table.Rows, Row{
			Name:        cells[1],
			GitHubLogin: cells[2],
		})
	}

	return table, nil

}
