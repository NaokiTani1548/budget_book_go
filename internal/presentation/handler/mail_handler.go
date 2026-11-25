package handler

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	usecasemail "budget-book-go/internal/application/usecase/mail"

	"github.com/gin-gonic/gin"
)

// 取得期間の上限（Graph APIの呼び出し件数を抑えるため）
const maxMailRangeDays = 366

type MailHandler struct {
	linkUC  *usecasemail.MicrosoftLinkUseCase
	fetchUC *usecasemail.FetchSMBCUsagesUseCase
}

func NewMailHandler(linkUC *usecasemail.MicrosoftLinkUseCase, fetchUC *usecasemail.FetchSMBCUsagesUseCase) *MailHandler {
	return &MailHandler{linkUC: linkUC, fetchUC: fetchUC}
}

// GET /api/microsoft/auth/url  (要JWT)
// フロントはレスポンスのurlへブラウザ遷移させる
func (h *MailHandler) GetMicrosoftAuthURL(c *gin.Context) {
	userID, err := extractUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "ユーザーIDが取得できません"})
		return
	}
	authURL, err := h.linkUC.GetAuthURL(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": authURL})
}

// GET /api/auth/microsoft/callback?code=xxx&state=xxx  (認証不要: Microsoftからのリダイレクト)
func (h *MailHandler) MicrosoftCallback(c *gin.Context) {
	if msErr := c.Query("error"); msErr != "" {
		log.Printf("Microsoft連携エラー: %s %s", msErr, c.Query("error_description"))
		redirectMicrosoftResult(c, "error", msErr)
		return
	}
	code, state := c.Query("code"), c.Query("state")
	if code == "" || state == "" {
		redirectMicrosoftResult(c, "error", "missing_code")
		return
	}
	if err := h.linkUC.Link(c.Request.Context(), code, state); err != nil {
		log.Printf("Microsoft連携エラー: %v", err)
		redirectMicrosoftResult(c, "error", "link_failed")
		return
	}
	redirectMicrosoftResult(c, "success", "")
}

// GET /api/mail/smbc-usages?start=2026-11-01&end=2026-11-30  (要JWT)
// レスポンスは OCR (/api/ocr/analyze) と同じ形式
func (h *MailHandler) GetSMBCUsages(c *gin.Context) {
	userID, err := extractUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "ユーザーIDが取得できません"})
		return
	}

	start, end, ok := parseMailRange(c)
	if !ok {
		return
	}

	result, err := h.fetchUC.Execute(c.Request.Context(), userID, start, end)
	if err != nil {
		respondMailError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// GET /api/mail/smbc-usages/debug?start=2026-11-01&end=2026-11-30  (要JWT)
// 一時的な確認用: パーサーに渡している本文と解析件数を返す
func (h *MailHandler) DebugSMBCUsages(c *gin.Context) {
	userID, err := extractUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "ユーザーIDが取得できません"})
		return
	}
	start, end, ok := parseMailRange(c)
	if !ok {
		return
	}
	result, err := h.fetchUC.Debug(c.Request.Context(), userID, start, end)
	if err != nil {
		respondMailError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"mails": result})
}

func parseMailRange(c *gin.Context) (time.Time, time.Time, bool) {
	start, err := time.Parse("2006-01-02", c.Query("start"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "startの形式が不正です（例: 2026-11-01）"})
		return time.Time{}, time.Time{}, false
	}
	end, err := time.Parse("2006-01-02", c.Query("end"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "endの形式が不正です（例: 2026-11-30）"})
		return time.Time{}, time.Time{}, false
	}
	if end.Before(start) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "endはstart以降の日付を指定してください"})
		return time.Time{}, time.Time{}, false
	}
	if end.Sub(start) > maxMailRangeDays*24*time.Hour {
		c.JSON(http.StatusBadRequest, gin.H{"error": "期間は366日以内で指定してください"})
		return time.Time{}, time.Time{}, false
	}
	return start, end, true
}

func respondMailError(c *gin.Context, err error) {
	if errors.Is(err, usecasemail.ErrMicrosoftNotLinked) {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "code": "MICROSOFT_NOT_LINKED"})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}

func redirectMicrosoftResult(c *gin.Context, status, reason string) {
	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = "http://localhost:3000"
	}
	q := url.Values{}
	q.Set("status", status)
	if reason != "" {
		q.Set("reason", reason)
	}
	c.Redirect(http.StatusFound, frontendURL+"/microsoft/callback?"+q.Encode())
}
