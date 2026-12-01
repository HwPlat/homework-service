package usecase

import "context"

type TableStorage interface {
	Download(ctx context.Context, tablePath string) ([]byte, error)
	Upload(ctx context.Context, path string, data []byte, overwrite bool) error
}
