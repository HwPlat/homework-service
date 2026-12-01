package usecase

import (
	"context"

	"github.com/HwPlat/homework-service/internal/dto"
)

type ReviewSender interface {
	SendReviewRequest(ctx context.Context, request dto.ReviewRequest) error
}
