package mail

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

var jst = time.FixedZone("JST", 9*60*60)

// SMBCUsage 「ご利用のお知らせ」メールに記載された1件分の利用内容
type SMBCUsage struct {
	Date     time.Time
	Merchant string
	Amount   float64
}

var (
	// 例: "◇利用日：2026/11/01 12:34" / "■利用金額" (値は次の行)
	labelRe  = regexp.MustCompile(`^[◇◆■□●・★【]?\s*(ご?利用日時?|ご?利用先|ご?利用金額|ご?利用取引)】?\s*(?::\s*(.*))?$`)
	dateRe   = regexp.MustCompile(`(\d{4})/(\d{1,2})/(\d{1,2})`)
	amountRe = regexp.MustCompile(`(\d[\d,]*)\s*円`)
	// 現行書式: 「ご利用日時：…」の次の行に「店名（取引種別） 金額円」
	// 例: "UMIE MOSAIC(買物) 2,968円" (NFKC正規化後)
	usageLineRe = regexp.MustCompile(`^(.+?)\s*\(([^()]*)\)\s*(\d[\d,]*)\s*円$`)
)

// ParseSMBCUsageMail メール本文から利用内容を抽出する。
// 1通に複数件記載されている場合（転送でまとめられた場合を含む）は
// 「利用日」の出現ごとに区切って全件返す。
//
// 対応書式:
//   - 現行: 「ご利用日時：2026/11/22 16:37」+ 次行「店名（買物） 2,968円」
//   - 旧形式: 「◇利用日：」「◇利用先：」「◇利用金額：」の各行
func ParseSMBCUsageMail(body string) []SMBCUsage {
	// NFKC正規化: 全角英数記号→半角、半角カナ→全角
	text := norm.NFKC.String(strings.ReplaceAll(body, "\r\n", "\n"))

	var (
		usages  []SMBCUsage
		cur     *SMBCUsage
		pending string // 値が次の行に書かれている形式用
	)
	flush := func() {
		if cur != nil && !cur.Date.IsZero() && cur.Amount > 0 {
			usages = append(usages, *cur)
		}
		cur = nil
	}
	set := func(label, value string) {
		if cur == nil {
			cur = &SMBCUsage{}
		}
		switch {
		case strings.Contains(label, "利用日"):
			if m := dateRe.FindStringSubmatch(value); m != nil {
				y, _ := strconv.Atoi(m[1])
				mo, _ := strconv.Atoi(m[2])
				d, _ := strconv.Atoi(m[3])
				cur.Date = time.Date(y, time.Month(mo), d, 0, 0, 0, 0, jst)
			}
		case strings.Contains(label, "利用先"):
			cur.Merchant = value
		case strings.Contains(label, "利用金額"):
			cur.Amount = parseAmount(value)
		}
	}

	for _, raw := range strings.Split(text, "\n") {
		// 転送・返信で付く引用記号 ">" を除去
		line := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(raw), ">"))
		if line == "" {
			continue
		}
		if m := labelRe.FindStringSubmatch(line); m != nil {
			label, value := m[1], strings.TrimSpace(m[2])
			if strings.Contains(label, "利用日") {
				flush()
			}
			if value == "" {
				pending = label
				continue
			}
			set(label, value)
			pending = ""
			continue
		}
		if pending != "" {
			set(pending, line)
			pending = ""
			continue
		}
		// 日時の直後にある「店名（取引種別） 金額円」の行
		if cur != nil && !cur.Date.IsZero() && cur.Amount == 0 {
			if m := usageLineRe.FindStringSubmatch(line); m != nil {
				cur.Merchant = strings.TrimSpace(m[1])
				cur.Amount = parseAmount(m[3])
			}
		}
	}
	flush()
	return usages
}

func parseAmount(s string) float64 {
	num := s
	if m := amountRe.FindStringSubmatch(s); m != nil {
		num = m[1]
	}
	num = strings.ReplaceAll(strings.TrimSpace(num), ",", "")
	v, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0
	}
	return v
}
