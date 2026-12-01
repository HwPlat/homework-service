package usecase

type FileWriter interface {
	Save(filename string, data []byte) error
}
