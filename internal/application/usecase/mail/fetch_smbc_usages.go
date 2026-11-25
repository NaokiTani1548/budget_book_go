package mail

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"budget-book-go/internal/application/dto"
	domainerror "budget-book-go/internal/domain/error"
	"budget-book-go/internal/domain/repository"
	"budget-book-go/internal/infrastructure/msgraph"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
)

// ErrMicrosoftNotLinked Microsoft未連携、またはリフレッシュトークン失効で再連携が必要
var ErrMicrosoftNotLinked = errors.New("Microsoftアカウントが連携されていません。再連携してください")

const (
	smbcSubjectKeyword = "ご利用のお知らせ"
	// 他社カードも同じ件名を使うため本文でも判定する
	smbcBodyKeyword = "三井住友カード"
)

// FetchSMBCUsagesUseCase 三井住友カード「ご利用のお知らせ」メールから支出候補を作る
type FetchSMBCUsagesUseCase struct {
	tokenRepo   repository.MicrosoftTokenRepository
	oauthConfig *oauth2.Config
}

func NewFetchSMBCUsagesUseCase(
	tokenRepo repository.MicrosoftTokenRepository,
	oauthConfig *oauth2.Config,
) *FetchSMBCUsagesUseCase {
	return &FetchSMBCUsagesUseCase{tokenRepo: tokenRepo, oauthConfig: oauthConfig}
}

// Execute start〜end(両端含む, JST)に受信したメールを対象に支出候補を返す
// 手動転送したメールの場合は「転送した日」が受信日になる点に注意
func (uc *FetchSMBCUsagesUseCase) Execute(ctx context.Context, userID uuid.UUID, start, end time.Time) (*dto.OCRResult, error) {
	httpClient, err := uc.graphHTTPClient(ctx, userID)
	if err != nil {
		return nil, err
	}

	from := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, jst)
	to := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, jst).AddDate(0, 0, 1)

	messages, err := msgraph.NewMailClient(httpClient).ListMessages(ctx, from, to)
	if err != nil {
		return nil, err
	}

	items := make([]dto.OCRItem, 0)
	for _, msg := range messages {
		if !strings.Contains(msg.Subject, smbcSubjectKeyword) {
			continue
		}
		body := msg.TextBody()
		if !strings.Contains(body, smbcBodyKeyword) {
			continue
		}
		for _, u := range ParseSMBCUsageMail(body) {
			description := u.Merchant
			if description == "" {
				description = "三井住友カード利用"
			}
			items = append(items, dto.OCRItem{
				Description:   description,
				Amount:        u.Amount,
				ExpenseDate:   u.Date.Format("2006-01-02"),
				PaymentMethod: "CREDIT_CARD",
			})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].ExpenseDate < items[j].ExpenseDate })

	return &dto.OCRResult{Items: items}, nil
}

// DebugMail 解析確認用: パーサーに渡している本文と解析結果
type DebugMail struct {
	Subject          string    `json:"subject"`
	ReceivedDateTime time.Time `json:"receivedDateTime"`
	ContentType      string    `json:"contentType"`
	HasBodyKeyword   bool      `json:"hasBodyKeyword"`
	ParsedCount      int       `json:"parsedCount"`
	TextBody         string    `json:"textBody"`
}

// Debug 件名に「ご利用のお知らせ」を含むメールの本文(テキスト化後)と解析件数を返す。
// 本文の書式確認用の一時的な機能。
func (uc *FetchSMBCUsagesUseCase) Debug(ctx context.Context, userID uuid.UUID, start, end time.Time) ([]DebugMail, error) {
	httpClient, err := uc.graphHTTPClient(ctx, userID)
	if err != nil {
		return nil, err
	}
	from := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, jst)
	to := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, jst).AddDate(0, 0, 1)

	messages, err := msgraph.NewMailClient(httpClient).ListMessages(ctx, from, to)
	if err != nil {
		return nil, err
	}

	result := make([]DebugMail, 0)
	for _, msg := range messages {
		if !strings.Contains(msg.Subject, smbcSubjectKeyword) {
			continue
		}
		body := msg.TextBody()
		result = append(result, DebugMail{
			Subject:          msg.Subject,
			ReceivedDateTime: msg.ReceivedDateTime,
			ContentType:      msg.Body.ContentType,
			HasBodyKeyword:   strings.Contains(body, smbcBodyKeyword),
			ParsedCount:      len(ParseSMBCUsageMail(body)),
			TextBody:         body,
		})
	}
	return result, nil
}

// graphHTTPClient 保存済みリフレッシュトークンからアクセストークンを取得し、
// Graph API呼び出し用のHTTPクライアントを返す
func (uc *FetchSMBCUsagesUseCase) graphHTTPClient(ctx context.Context, userID uuid.UUID) (*http.Client, error) {
	refreshToken, err := uc.tokenRepo.FindRefreshToken(ctx, userID)
	if err != nil {
		var de *domainerror.DomainError
		if errors.As(err, &de) && de.Code == domainerror.ErrNotFound {
			return nil, ErrMicrosoftNotLinked
		}
		return nil, fmt.Errorf("Microsoft連携情報の取得に失敗しました: %w", err)
	}

	token, err := uc.oauthConfig.TokenSource(ctx, &oauth2.Token{RefreshToken: refreshToken}).Token()
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) && re.ErrorCode == "invalid_grant" {
			// 90日間未使用・パスワード変更・アクセス取り消しなどで失効
			return nil, ErrMicrosoftNotLinked
		}
		return nil, fmt.Errorf("Microsoftのアクセストークン取得に失敗しました: %w", err)
	}

	// Microsoftはリフレッシュ時に新しいリフレッシュトークンを返すことがあるので保存し直す
	if token.RefreshToken != "" && token.RefreshToken != refreshToken {
		if err := uc.tokenRepo.SaveRefreshToken(ctx, userID, token.RefreshToken); err != nil {
			return nil, fmt.Errorf("リフレッシュトークンの更新に失敗しました: %w", err)
		}
	}

	return oauth2.NewClient(ctx, oauth2.StaticTokenSource(token)), nil
}
