package spreadsheet

import (
	"bytes"
	"fmt"
	"log/slog"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const commentAuthor = "Homework Platform"

var relationshipTagPattern = regexp.MustCompile(`<Relationship\b[^>]*/>`)
var contentTypeOverridePattern = regexp.MustCompile(`<Override\b[^>]*/>`)

type HomeworkValue interface {
	isHomeworkValue()
}

type TextValue string

func (TextValue) isHomeworkValue() {}

type GradeValue int

func (GradeValue) isHomeworkValue() {}

const (
	EmptyValue          TextValue = ""
	AwaitingReviewValue TextValue = "Ожидает ревью"
	NeedsChangesValue   TextValue = "На доработке"
)

type HomeworkResult struct {
	RowNumber      int
	HomeworkNumber int
	Value          HomeworkValue
	PullRequestURL string
	UpdateLink     bool
	Comment        string
	UpdateComment  bool
}

type MergeResult struct {
	Data       []byte
	HasChanges bool
	Conflicts  []string
}

type cellKey struct {
	studentID    int
	columnNumber int
}

type cellState struct {
	value   string
	hasLink bool
	link    string
	comment *excelize.Comment
}

type cellChange struct {
	originalRowNumber int
	value             HomeworkValue
	link              string
	updateLink        bool
	comment           *excelize.Comment
	removeComment     bool
}

func Merge(originalData []byte, freshData []byte, parsedTable Table, sheetName string, homeworkCount int, checkedRepositoryRows []int, results []HomeworkResult, cellIssues []CellIssue) (MergeResult, error) {
	originalFile, err := excelize.OpenReader(bytes.NewReader(originalData))
	if err != nil {
		return MergeResult{}, fmt.Errorf("не удалось открыть исходный файл Excel: %w", err)
	}
	defer func() { _ = originalFile.Close() }()

	freshFile, err := excelize.OpenReader(bytes.NewReader(freshData))
	if err != nil {
		return MergeResult{}, fmt.Errorf("не удалось открыть свежий файл Excel: %w", err)
	}
	defer func() { _ = freshFile.Close() }()

	freshRows, err := freshFile.GetRows(sheetName)
	if err != nil {
		return MergeResult{}, fmt.Errorf("не удалось прочитать лист %q свежей таблицы: %w", sheetName, err)
	}
	freshColumnNumbers, err := validateTableStructure(freshRows, homeworkCount)
	if err != nil {
		return MergeResult{}, fmt.Errorf("не удалось проверить свежую таблицу: %w", err)
	}
	freshTable := parseRows(freshRows[1:], homeworkCount, freshColumnNumbers)
	originalRowToStudentID, freshStudentIDToRow := buildStudentRowMaps(
		parsedTable.sourceRows,
		freshRows,
		parsedTable.RequiredColumnNumbers.StudentID,
		freshColumnNumbers.StudentID,
	)

	originalComments, _, err := cellToComments(originalFile, sheetName)
	if err != nil {
		return MergeResult{}, fmt.Errorf("не удалось прочитать комментарии исходной таблицы: %w", err)
	}
	freshComments, commentsNormalized, err := cellToComments(freshFile, sheetName)
	if err != nil {
		return MergeResult{}, fmt.Errorf("не удалось прочитать комментарии свежей таблицы: %w", err)
	}
	threadedCommentsRemoved := removeThreadedCommentParts(freshFile)

	// collect planned changes by student_id and column
	changes := make(map[cellKey]*cellChange)
	var conflicts []string

	addChange := func(rowNumber, columnNumber int) (*cellChange, bool) {
		studentID, exists := originalRowToStudentID[rowNumber]
		if !exists {
			conflicts = append(conflicts, fmt.Sprintf("строка %d: не удалось определить student_id", rowNumber))
			return nil, false
		}

		key := cellKey{studentID: studentID, columnNumber: columnNumber}
		change, exists := changes[key]
		if !exists {
			change = &cellChange{originalRowNumber: rowNumber}
			changes[key] = change
		}
		return change, true
	}
	markServiceCommentForRemoval := func(rowNumber, columnNumber int) error {
		cell, err := excelize.CoordinatesToCellName(columnNumber, rowNumber)
		if err != nil {
			return fmt.Errorf("не удалось определить проверенную ячейку: %w", err)
		}
		comment, exists := originalComments[cell]
		if !exists || comment.Author != commentAuthor {
			return nil
		}
		change, ok := addChange(rowNumber, columnNumber)
		if ok {
			change.removeComment = true
		}
		return nil
	}

	// remove old service comments only from cells checked in this run
	for _, row := range parsedTable.Rows {
		if err := markServiceCommentForRemoval(row.RowNumber, parsedTable.RequiredColumnNumbers.StudentID); err != nil {
			return MergeResult{}, err
		}
		if err := markServiceCommentForRemoval(row.RowNumber, parsedTable.RequiredColumnNumbers.StudentName); err != nil {
			return MergeResult{}, err
		}
		for homeworkNumber := range row.GradedHomeworks {
			if err := markServiceCommentForRemoval(row.RowNumber, parsedTable.RequiredColumnNumbers.Homeworks[homeworkNumber]); err != nil {
				return MergeResult{}, err
			}
		}
	}
	for _, rowNumber := range checkedRepositoryRows {
		if err := markServiceCommentForRemoval(rowNumber, parsedTable.RequiredColumnNumbers.Repository); err != nil {
			return MergeResult{}, err
		}
	}

	for _, result := range results {
		columnNumber := parsedTable.RequiredColumnNumbers.Homeworks[result.HomeworkNumber]
		if result.UpdateComment {
			if err := markServiceCommentForRemoval(result.RowNumber, columnNumber); err != nil {
				return MergeResult{}, err
			}
		}
		change, ok := addChange(result.RowNumber, columnNumber)
		if !ok {
			continue
		}
		change.value = result.Value
		if result.UpdateLink {
			change.link = result.PullRequestURL
			change.updateLink = true
		}
		if result.UpdateComment && result.Comment != "" {
			change.comment = &excelize.Comment{Author: commentAuthor, Text: result.Comment}
		}
	}

	// turn all cell issues into one xlsx comment
	for _, issue := range cellIssues {
		if _, exists := originalRowToStudentID[issue.RowNumber]; !exists && issue.ColumnNumber == parsedTable.RequiredColumnNumbers.StudentID {
			continue
		}

		change, ok := addChange(issue.RowNumber, issue.ColumnNumber)
		if !ok {
			continue
		}
		if change.comment == nil {
			change.comment = &excelize.Comment{Author: commentAuthor}
		}
		if change.comment.Text != "" {
			change.comment.Text += "\n"
		}
		change.comment.Text += issue.Comment
	}

	keys := make([]cellKey, 0, len(changes))
	for key := range changes {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].studentID == keys[j].studentID {
			return keys[i].columnNumber < keys[j].columnNumber
		}
		return keys[i].studentID < keys[j].studentID
	})

	hasChanges := threadedCommentsRemoved || commentsNormalized
	commentsChanged := threadedCommentsRemoved || commentsNormalized
	repositoryUnchanged := make(map[int]bool)

	// apply changes only if the teacher did not edit the cell after the first download
	for _, key := range keys {
		change := changes[key]
		freshRowNumber, exists := freshStudentIDToRow[key.studentID]
		if !exists {
			conflicts = append(conflicts, fmt.Sprintf(
				"student_id %d, столбец %d: студент отсутствует в свежей таблице",
				key.studentID,
				key.columnNumber,
			))
			continue
		}

		if unchanged, checked := repositoryUnchanged[key.studentID]; checked {
			if !unchanged {
				continue
			}
		} else {
			unchanged, err := repositoryCellUnchanged(
				originalFile,
				freshFile,
				sheetName,
				change.originalRowNumber,
				freshRowNumber,
				parsedTable.RequiredColumnNumbers.Repository,
				freshColumnNumbers.Repository,
			)
			if err != nil {
				return MergeResult{}, err
			}
			repositoryUnchanged[key.studentID] = unchanged
			if !unchanged {
				conflicts = append(conflicts, fmt.Sprintf(
					"student_id %d: ссылка на репозиторий изменилась, результаты этого студента пропущены",
					key.studentID,
				))
				continue
			}
		}

		originalCell, err := excelize.CoordinatesToCellName(key.columnNumber, change.originalRowNumber)
		if err != nil {
			return MergeResult{}, fmt.Errorf("не удалось определить исходную ячейку: %w", err)
		}
		freshColumnNumber, exists := freshColumnNumbers.correspondingColumn(parsedTable.RequiredColumnNumbers, key.columnNumber)
		if !exists {
			return MergeResult{}, fmt.Errorf("не удалось сопоставить столбец %d со свежей таблицей", key.columnNumber)
		}
		freshCell, err := excelize.CoordinatesToCellName(freshColumnNumber, freshRowNumber)
		if err != nil {
			return MergeResult{}, fmt.Errorf("не удалось определить свежую ячейку: %w", err)
		}

		originalState, err := readCellState(originalFile, sheetName, originalCell, originalComments)
		if err != nil {
			return MergeResult{}, err
		}
		freshState, err := readCellState(freshFile, sheetName, freshCell, freshComments)
		if err != nil {
			return MergeResult{}, err
		}
		desiredState, err := desiredCellState(originalState, change)
		if err != nil {
			return MergeResult{}, err
		}

		if !reflect.DeepEqual(freshState, originalState) {
			conflicts = append(conflicts, fmt.Sprintf(
				"student_id %d, столбец %d: ячейка изменена после начала проверки",
				key.studentID,
				key.columnNumber,
			))
			continue
		}
		if reflect.DeepEqual(originalState, desiredState) {
			continue
		}

		if change.value != nil {
			if err := setHomeworkValue(freshFile, sheetName, freshCell, change.value); err != nil {
				return MergeResult{}, err
			}
		}
		if change.updateLink {
			linkType := "External"
			if change.link == "" {
				linkType = "None"
			}
			if err := freshFile.SetCellHyperLink(sheetName, freshCell, change.link, linkType); err != nil {
				return MergeResult{}, fmt.Errorf("не удалось записать гиперссылку в ячейку %s: %w", freshCell, err)
			}
		}
		if change.comment != nil {
			comment := *change.comment
			comment.Cell = freshCell
			freshComments[freshCell] = comment
			commentsChanged = true
		} else if change.removeComment {
			delete(freshComments, freshCell)
			commentsChanged = true
		}
		if freshState.value != desiredState.value {
			for homeworkNumber, columnNumber := range parsedTable.RequiredColumnNumbers.Homeworks {
				if columnNumber == key.columnNumber {
					slog.Info(
						"изменено значение ДЗ в файле",
						"student_id", key.studentID, "homework", homeworkNumber,
						"old_value", freshState.value, "new_value", desiredState.value,
					)
					break
				}
			}
		}
		hasChanges = true
	}

	// validate student_id again in the fresh table because an invalid ID cannot be used as a merge key
	for _, issue := range freshTable.CellIssues {
		if issue.ColumnNumber != freshColumnNumbers.StudentID {
			continue
		}

		cell, err := excelize.CoordinatesToCellName(issue.ColumnNumber, issue.RowNumber)
		if err != nil {
			return MergeResult{}, fmt.Errorf("не удалось определить ячейку student_id: %w", err)
		}
		comment := excelize.Comment{Author: commentAuthor, Cell: cell, Text: issue.Comment}
		if existing, exists := freshComments[cell]; exists && existing.Author == comment.Author && existing.Text == comment.Text {
			continue
		}
		freshComments[cell] = comment
		commentsChanged = true
		hasChanges = true
	}

	for cell, comment := range freshComments {
		if comment.Author != commentAuthor {
			continue
		}
		_, rowNumber, err := excelize.CellNameToCoordinates(cell)
		if err != nil {
			return MergeResult{}, fmt.Errorf("не удалось определить строку комментария в ячейке %s: %w", cell, err)
		}
		emptyRow := rowNumber > len(freshRows) || strings.TrimSpace(strings.Join(freshRows[rowNumber-1], "")) == ""
		if !emptyRow {
			continue
		}
		delete(freshComments, cell)
		commentsChanged = true
		hasChanges = true
	}

	if !hasChanges {
		return MergeResult{Data: freshData, Conflicts: conflicts}, nil
	}

	if commentsChanged {
		if err := replaceComments(freshFile, sheetName, freshComments); err != nil {
			return MergeResult{}, err
		}
	}

	buffer, err := freshFile.WriteToBuffer()
	if err != nil {
		return MergeResult{}, fmt.Errorf("не удалось сформировать объединённый файл Excel: %w", err)
	}

	return MergeResult{Data: buffer.Bytes(), HasChanges: true, Conflicts: conflicts}, nil
}

func buildStudentRowMaps(originalRows [][]string, freshRows [][]string, originalStudentIDColumn int, freshStudentIDColumn int) (map[int]int, map[int]int) {
	originalRowToStudentID := make(map[int]int)
	for rowIndex := 1; rowIndex < len(originalRows); rowIndex++ {
		cells := originalRows[rowIndex]
		if len(cells) < originalStudentIDColumn {
			continue
		}
		studentID, err := strconv.Atoi(strings.TrimSpace(cells[originalStudentIDColumn-1]))
		if err != nil || studentID <= 0 {
			continue
		}
		originalRowToStudentID[rowIndex+1] = studentID
	}

	freshStudentIDToRow := make(map[int]int)
	for rowIndex := 1; rowIndex < len(freshRows); rowIndex++ {
		cells := freshRows[rowIndex]
		if len(cells) < freshStudentIDColumn {
			continue
		}
		studentID, err := strconv.Atoi(strings.TrimSpace(cells[freshStudentIDColumn-1]))
		if err != nil || studentID <= 0 {
			continue
		}
		freshStudentIDToRow[studentID] = rowIndex + 1
	}

	return originalRowToStudentID, freshStudentIDToRow
}

// maps cell to its comment
// "C2": {Text: "..."}
func cellToComments(file *excelize.File, sheetName string) (map[string]excelize.Comment, bool, error) {
	comments, err := file.GetComments(sheetName)
	if err != nil {
		return nil, false, err
	}
	normalized := false
	result := make(map[string]excelize.Comment, len(comments))
	for _, comment := range comments {
		originalText := strings.TrimSpace(comment.Text)
		wasThreaded := strings.HasPrefix(originalText, "[Threaded comment]") || strings.HasPrefix(comment.Author, "tc={")
		comment.Text = cleanCommentText(originalText)
		if comment.Text != originalText {
			normalized = true
		}
		if comment.Text == "" {
			continue
		}
		if wasThreaded && comment.Author != commentAuthor {
			comment.Author = commentAuthor
			normalized = true
		}
		result[comment.Cell] = comment
	}
	return result, normalized, nil
}

func cleanCommentText(text string) string {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "[Threaded comment]") {
		return text
	}

	const commentMarker = "\nComment:\n"
	commentStart := strings.Index(text, commentMarker)
	if commentStart == -1 {
		return ""
	}
	text = text[commentStart+len(commentMarker):]
	if replyStart := strings.Index(text, "\nReply:\n"); replyStart != -1 {
		text = text[:replyStart]
	}

	return strings.TrimSpace(text)
}

func readCellState(file *excelize.File, sheetName string, cell string, comments map[string]excelize.Comment) (cellState, error) {
	value, err := file.GetCellValue(sheetName, cell)
	if err != nil {
		return cellState{}, fmt.Errorf("не удалось прочитать значение ячейки %s: %w", cell, err)
	}
	hasLink, link, err := file.GetCellHyperLink(sheetName, cell)
	if err != nil {
		return cellState{}, fmt.Errorf("не удалось прочитать гиперссылку ячейки %s: %w", cell, err)
	}

	state := cellState{value: value, hasLink: hasLink, link: link}
	if comment, exists := comments[cell]; exists {
		comment.Cell = ""
		state.comment = &comment
	}
	return state, nil
}

func desiredCellState(original cellState, change *cellChange) (cellState, error) {
	desired := original
	if change.value != nil {
		value, err := homeworkValueString(change.value)
		if err != nil {
			return cellState{}, err
		}
		desired.value = value
	}
	if change.updateLink {
		desired.link = change.link
		desired.hasLink = change.link != ""
	}
	if change.comment != nil {
		desired.comment = change.comment
	} else if change.removeComment {
		desired.comment = nil
	}
	return desired, nil
}

func homeworkValueString(value HomeworkValue) (string, error) {
	switch value := value.(type) {
	case TextValue:
		return string(value), nil
	case GradeValue:
		return strconv.Itoa(int(value)), nil
	default:
		return "", fmt.Errorf("неподдерживаемый тип значения ДЗ %T", value)
	}
}

func setHomeworkValue(file *excelize.File, sheetName, cell string, value HomeworkValue) error {
	var err error
	switch value := value.(type) {
	case TextValue:
		err = file.SetCellValue(sheetName, cell, string(value))
	case GradeValue:
		err = file.SetCellValue(sheetName, cell, int(value))
	default:
		return fmt.Errorf("неподдерживаемый тип значения ДЗ %T", value)
	}
	if err != nil {
		return fmt.Errorf("не удалось записать значение в ячейку %s: %w", cell, err)
	}
	return nil
}

func repositoryCellUnchanged(originalFile *excelize.File, freshFile *excelize.File, sheetName string, originalRowNumber int, freshRowNumber int, originalRepositoryColumn int, freshRepositoryColumn int) (bool, error) {
	originalCell, err := excelize.CoordinatesToCellName(originalRepositoryColumn, originalRowNumber)
	if err != nil {
		return false, fmt.Errorf("не удалось определить исходную ячейку репозитория: %w", err)
	}
	freshCell, err := excelize.CoordinatesToCellName(freshRepositoryColumn, freshRowNumber)
	if err != nil {
		return false, fmt.Errorf("не удалось определить свежую ячейку репозитория: %w", err)
	}
	originalValue, err := originalFile.GetCellValue(sheetName, originalCell)
	if err != nil {
		return false, fmt.Errorf("не удалось прочитать исходную ссылку на репозиторий: %w", err)
	}
	freshValue, err := freshFile.GetCellValue(sheetName, freshCell)
	if err != nil {
		return false, fmt.Errorf("не удалось прочитать свежую ссылку на репозиторий: %w", err)
	}
	originalHasLink, originalLink, err := originalFile.GetCellHyperLink(sheetName, originalCell)
	if err != nil {
		return false, fmt.Errorf("не удалось прочитать исходную гиперссылку репозитория: %w", err)
	}
	freshHasLink, freshLink, err := freshFile.GetCellHyperLink(sheetName, freshCell)
	if err != nil {
		return false, fmt.Errorf("не удалось прочитать свежую гиперссылку репозитория: %w", err)
	}
	return originalValue == freshValue && originalHasLink == freshHasLink && originalLink == freshLink, nil
}

func replaceComments(file *excelize.File, sheetName string, comments map[string]excelize.Comment) error {
	commentsBySheet := make(map[string][]excelize.Comment)
	for _, currentSheetName := range file.GetSheetList() {
		existingComments, err := file.GetComments(currentSheetName)
		if err != nil {
			return fmt.Errorf("не удалось получить комментарии с листа %q: %w", currentSheetName, err)
		}
		for _, comment := range existingComments {
			if err := file.DeleteComment(currentSheetName, comment.Cell); err != nil {
				return fmt.Errorf("не удалось удалить старый комментарий из ячейки %s: %w", comment.Cell, err)
			}
		}
		if currentSheetName == sheetName {
			existingComments = existingComments[:0]
			for _, comment := range comments {
				existingComments = append(existingComments, comment)
			}
		}
		commentsBySheet[currentSheetName] = existingComments
	}

	// remove empty comment parts so comments are visible in LibreOffice
	for path := range file.Comments {
		delete(file.Comments, path)
		file.Pkg.Delete(path)
	}

	for currentSheetName, sheetComments := range commentsBySheet {
		sort.Slice(sheetComments, func(i, j int) bool {
			return sheetComments[i].Cell < sheetComments[j].Cell
		})
		for _, comment := range sheetComments {
			if err := file.AddComment(currentSheetName, comment); err != nil {
				return fmt.Errorf("не удалось добавить комментарий в ячейку %s: %w", comment.Cell, err)
			}
		}
	}
	return nil
}

func removeThreadedCommentParts(file *excelize.File) bool {
	removed := false

	file.Pkg.Range(func(key, value any) bool {
		path := key.(string)
		content := value.([]byte)

		if strings.HasPrefix(path, "xl/threadedComments/") || strings.HasPrefix(path, "xl/persons/") {
			file.Pkg.Delete(path)
			removed = true
			return true
		}

		if strings.HasSuffix(path, ".rels") {
			updatedContent := relationshipTagPattern.ReplaceAllFunc(content, func(tag []byte) []byte {
				if bytes.Contains(tag, []byte("relationships/threadedComment")) || bytes.Contains(tag, []byte("relationships/person")) {
					return nil
				}
				return tag
			})
			if !bytes.Equal(content, updatedContent) {
				file.Pkg.Store(path, updatedContent)
				file.Relationships.Delete(path)
				removed = true
			}
		}

		if path == "[Content_Types].xml" {
			updatedContent := contentTypeOverridePattern.ReplaceAllFunc(content, func(tag []byte) []byte {
				if bytes.Contains(tag, []byte("threadedcomments+xml")) || bytes.Contains(tag, []byte("person+xml")) {
					return nil
				}
				return tag
			})
			if !bytes.Equal(content, updatedContent) {
				file.Pkg.Store(path, updatedContent)
				file.ContentTypes = nil
				removed = true
			}
		}

		return true
	})

	return removed
}
