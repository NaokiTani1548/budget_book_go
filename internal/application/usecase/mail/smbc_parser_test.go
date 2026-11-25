package mail

import (
	"testing"
	"time"
)

func TestParseSMBCUsageMail(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []SMBCUsage
	}{
		{
			name: "コロン区切り・1件",
			body: `山田太郎　様

いつも三井住友カードをご利用頂きありがとうございます。
お客様のカードご利用内容をお知らせいたします。

ご利用カード：三井住友カード（ＮＬ）

◇利用日：2026/11/01 12:34
◇利用先：ＡＭＡＺＯＮ．ＣＯ．ＪＰ
◇利用取引：買物
◇利用金額：1,980円
`,
			want: []SMBCUsage{
				{Date: time.Date(2026, 11, 1, 0, 0, 0, 0, jst), Merchant: "AMAZON.CO.JP", Amount: 1980},
			},
		},
		{
			name: "複数件・CRLF",
			body: "◇利用日：2026/11/02 08:00\r\n◇利用先：セブン－イレブン\r\n◇利用金額：３５０円\r\n\r\n" +
				"◇利用日：2026/11/02 19:10\r\n◇利用先：ｽｰﾊﾟｰ\r\n◇利用金額：12,345円\r\n",
			want: []SMBCUsage{
				{Date: time.Date(2026, 11, 2, 0, 0, 0, 0, jst), Merchant: "セブン-イレブン", Amount: 350},
				{Date: time.Date(2026, 11, 2, 0, 0, 0, 0, jst), Merchant: "スーパー", Amount: 12345},
			},
		},
		{
			name: "値が次の行にある形式",
			body: "■利用日\n2026/11/03 10:00\n■利用先\nカフェ\n■利用金額\n500円\n",
			want: []SMBCUsage{
				{Date: time.Date(2026, 11, 3, 0, 0, 0, 0, jst), Merchant: "カフェ", Amount: 500},
			},
		},
		{
			name: "Gmailから手動転送したメール",
			body: `---------- Forwarded message ---------
From: 三井住友カード <statement@vpass.ne.jp>
Date: 2026年11月4日(水) 21:15
Subject: ご利用のお知らせ【三井住友カード】
To: <xxx@gmail.com>


いつも三井住友カードをご利用頂きありがとうございます。

◇利用日：2026/11/04 21:10
◇利用先：ローソン
◇利用取引：買物
◇利用金額：648円
`,
			want: []SMBCUsage{
				{Date: time.Date(2026, 11, 4, 0, 0, 0, 0, jst), Merchant: "ローソン", Amount: 648},
			},
		},
		{
			name: "引用記号付きで転送されたメール",
			body: "> ◇利用日：2026/11/05 08:00\n> ◇利用先：カフェ\n> ◇利用金額：480円\n",
			want: []SMBCUsage{
				{Date: time.Date(2026, 11, 5, 0, 0, 0, 0, jst), Merchant: "カフェ", Amount: 480},
			},
		},
		{
			name: "利用内容がない",
			body: "ご利用日から3日以内にお知らせします。",
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseSMBCUsageMail(tt.body)
			if len(got) != len(tt.want) {
				t.Fatalf("件数: got %d, want %d (%+v)", len(got), len(tt.want), got)
			}
			for i := range got {
				if !got[i].Date.Equal(tt.want[i].Date) || got[i].Merchant != tt.want[i].Merchant || got[i].Amount != tt.want[i].Amount {
					t.Errorf("[%d] got %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}
