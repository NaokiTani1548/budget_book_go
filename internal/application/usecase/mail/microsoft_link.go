package mail

import (
	"context"
	"errors"
	"fmt"
	"time"

	"budget-book-go/internal/domain/repository"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
)

const linkStatePurpose = "microsoft_link"

// MicrosoftLinkUseCase ユーザーのMicrosoftアカウント連携(OAuth認可コードフロー)
type MicrosoftLinkUseCase struct {
	tokenRepo   repository.MicrosoftTokenRepository
	oauthConfig *oauth2.Config
	jwtSecret   string
}

func NewMicrosoftLinkUseCase(
	tokenRepo repository.MicrosoftTokenRepository,
	oauthConfig *oauth2.Config,
	jwtSecret string,
) *MicrosoftLinkUseCase {
	return &MicrosoftLinkUseCase{tokenRepo: tokenRepo, oauthConfig: oauthConfig, jwtSecret: jwtSecret}
}

// GetAuthURL Microsoftのログイン画面URLを返す。
// コールバックはブラウザのリダイレクトで呼ばれAuthorizationヘッダーが無いため、
// stateにユーザーIDを含む署名付き短命JWTを入れて連携先ユーザーを特定する。
func (uc *MicrosoftLinkUseCase) GetAuthURL(userID uuid.UUID) (string, error) {
	claims := jwt.MapClaims{
		"userId":  userID.String(),
		"purpose": linkStatePurpose,
		"exp":     time.Now().Add(10 * time.Minute).Unix(),
		"iat":     time.Now().Unix(),
	}
	state, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(uc.jwtSecret))
	if err != nil {
		return "", fmt.Errorf("stateの生成に失敗しました: %w", err)
	}
	return uc.oauthConfig.AuthCodeURL(state, oauth2.SetAuthURLParam("prompt", "select_account")), nil
}

// Link 認可コードをトークンに交換し、リフレッシュトークンを保存する
func (uc *MicrosoftLinkUseCase) Link(ctx context.Context, code, state string) error {
	userID, err := uc.parseState(state)
	if err != nil {
		return err
	}

	token, err := uc.oauthConfig.Exchange(ctx, code)
	if err != nil {
		return fmt.Errorf("認証コードの交換に失敗しました: %w", err)
	}
	if token.RefreshToken == "" {
		return errors.New("リフレッシュトークンが取得できませんでした（offline_accessスコープを確認してください）")
	}

	if err := uc.tokenRepo.SaveRefreshToken(ctx, userID, token.RefreshToken); err != nil {
		return fmt.Errorf("トークンの保存に失敗しました: %w", err)
	}
	return nil
}

func (uc *MicrosoftLinkUseCase) parseState(state string) (uuid.UUID, error) {
	token, err := jwt.Parse(state, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(uc.jwtSecret), nil
	})
	if err != nil || !token.Valid {
		return uuid.Nil, errors.New("stateが無効または期限切れです")
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || claims["purpose"] != linkStatePurpose {
		return uuid.Nil, errors.New("stateが不正です")
	}
	userIDStr, _ := claims["userId"].(string)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return uuid.Nil, errors.New("stateのユーザーIDが不正です")
	}
	return userID, nil
}
