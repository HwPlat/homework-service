package usecase

import (
	"context"
)

type ReviewReceiver interface {
	ReadReviewResults(ctx context.Context) (ReviewBatch, error)
}
