package usecase

import (
	"context"

	"github.com/HwPlat/homework-service/internal/dto"
)

type ReviewBatch interface {
	Results() []dto.ReviewResult
	Commit(ctx context.Context) error
}
