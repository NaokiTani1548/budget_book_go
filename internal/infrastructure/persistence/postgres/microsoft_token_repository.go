package postgres

import (
	"context"
	"errors"

	domainerror "budget-book-go/internal/domain/error"
	"budget-book-go/internal/domain/repository"
	dbsqlc "budget-book-go/internal/infrastructure/persistence/sqlc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type microsoftTokenRepository struct {
	queries *dbsqlc.Queries
}

func NewMicrosoftTokenRepository(db *pgxpool.Pool) repository.MicrosoftTokenRepository {
	return &microsoftTokenRepository{queries: dbsqlc.New(db)}
}

func (r *microsoftTokenRepository) FindRefreshToken(ctx context.Context, userID uuid.UUID) (string, error) {
	token, err := r.queries.GetMicrosoftRefreshToken(ctx, uuidToPgtype(userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domainerror.NewNotFoundError("Microsoft連携情報")
	}
	if err != nil {
		return "", err
	}
	return token, nil
}

func (r *microsoftTokenRepository) SaveRefreshToken(ctx context.Context, userID uuid.UUID, refreshToken string) error {
	return r.queries.UpsertMicrosoftRefreshToken(ctx, dbsqlc.UpsertMicrosoftRefreshTokenParams{
		UserID:       uuidToPgtype(userID),
		RefreshToken: refreshToken,
	})
}
