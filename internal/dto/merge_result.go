package dto

type MergeResult struct {
	Data       []byte
	HasChanges bool
	Conflicts  []string
}
