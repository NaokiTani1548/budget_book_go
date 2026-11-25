package msgraph

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const messagesEndpoint = "https://graph.microsoft.com/v1.0/me/messages"

type Message struct {
	ID               string    `json:"id"`
	Subject          string    `json:"subject"`
	ReceivedDateTime time.Time `json:"receivedDateTime"`
	Body             struct {
		ContentType string `json:"contentType"`
		Content     string `json:"content"`
	} `json:"body"`
}

// TextBody 本文をプレーンテキストで返す（HTMLが返ってきた場合はタグを除去する）
func (m Message) TextBody() string {
	if strings.EqualFold(m.Body.ContentType, "html") {
		return htmlToText(m.Body.Content)
	}
	return m.Body.Content
}

type messageListResponse struct {
	Value    []Message `json:"value"`
	NextLink string    `json:"@odata.nextLink"`
}

// MailClient Microsoft Graph のメールAPIクライアント
// httpClient はアクセストークンを付与する oauth2.Client を想定
type MailClient struct {
	httpClient *http.Client
}

func NewMailClient(httpClient *http.Client) *MailClient {
	return &MailClient{httpClient: httpClient}
}

// ListMessagesFrom 指定送信元から [start, end) に受信したメールを全件取得する
func (c *MailClient) ListMessagesFrom(ctx context.Context, sender string, start, end time.Time) ([]Message, error) {
	filter := fmt.Sprintf(
		"receivedDateTime ge %s and receivedDateTime lt %s and from/emailAddress/address eq '%s'",
		start.UTC().Format(time.RFC3339),
		end.UTC().Format(time.RFC3339),
		strings.ReplaceAll(sender, "'", "''"),
	)
	q := url.Values{}
	q.Set("$filter", filter)
	q.Set("$select", "id,subject,receivedDateTime,body")
	q.Set("$top", "50")
	next := messagesEndpoint + "?" + q.Encode()

	var messages []Message
	for next != "" {
		page, err := c.get(ctx, next)
		if err != nil {
			return nil, err
		}
		messages = append(messages, page.Value...)
		next = page.NextLink
	}
	return messages, nil
}

func (c *MailClient) get(ctx context.Context, rawURL string) (*messageListResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	// 本文をテキスト形式で受け取る
	req.Header.Set("Prefer", `outlook.body-content-type="text"`)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Graph APIの呼び出しに失敗しました: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("Graph APIのレスポンス読み取りに失敗しました: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Graph APIがエラーを返しました (status=%d): %s", resp.StatusCode, body)
	}

	var page messageListResponse
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, fmt.Errorf("Graph APIのレスポンスをパースできません: %w", err)
	}
	return &page, nil
}

var (
	brRe  = regexp.MustCompile(`(?i)<br\s*/?>|</p>|</div>|</tr>`)
	tagRe = regexp.MustCompile(`<[^>]+>`)
)

func htmlToText(html string) string {
	s := brRe.ReplaceAllString(html, "\n")
	s = tagRe.ReplaceAllString(s, "")
	r := strings.NewReplacer("&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'")
	return r.Replace(s)
}
