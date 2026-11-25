package repository

import (
	"context"

	"github.com/google/uuid"
)

// MicrosoftTokenRepository Microsoft Graph API 用のリフレッシュトークンを永続化する
type MicrosoftTokenRepository interface {
	// FindRefreshToken 未連携の場合は domainerror の NotFound を返す
	FindRefreshToken(ctx context.Context, userID uuid.UUID) (string, error)
	SaveRefreshToken(ctx context.Context, userID uuid.UUID, refreshToken string) error
}
