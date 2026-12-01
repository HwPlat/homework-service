package domain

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
