package config

import (
	"os"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/microsoft"
)

// NewMicrosoftOAuthConfig 個人用Microsoftアカウント(outlook.com等)向けのOAuth設定
func NewMicrosoftOAuthConfig() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     os.Getenv("MICROSOFT_CLIENT_ID"),
		ClientSecret: os.Getenv("MICROSOFT_CLIENT_SECRET"),
		RedirectURL:  os.Getenv("MICROSOFT_REDIRECT_URL"),
		// offline_access: リフレッシュトークン取得に必要 / Mail.Read: メール読み取り
		Scopes:   []string{"offline_access", "Mail.Read"},
		Endpoint: microsoft.AzureADEndpoint("consumers"),
	}
}

// GetSMBCSenderAddress 三井住友カード「ご利用のお知らせ」メールの送信元アドレス
func GetSMBCSenderAddress() string {
	return getEnv("SMBC_SENDER_ADDRESS", "statement@vpass.ne.jp")
}
