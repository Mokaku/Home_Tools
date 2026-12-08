package output

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"novels-go/internal/config"
	"novels-go/internal/db"
)

var (
	reNarouDate    = regexp.MustCompile(`\d{4}/\d{2}/\d{2} \d{2}:\d{2}`)
	reJpDate       = regexp.MustCompile(`\d{4}年\d{2}月\d{2}日 \d{2}:\d{2}`)
	reParentheses  = regexp.MustCompile(`\(.*?\)`)
)

type bookmarkItem struct {
	ID    string
	Title string
	IsNew bool
}

// parseLastUpdate は各サイトの更新日時文字列を time.Time に変換する
func parseLastUpdate(dateStr string, siteType string) (time.Time, bool) {
	clean := strings.TrimSpace(dateStr)
	if clean == "" {
		return time.Time{}, false
	}

	// ローカルタイムゾーン（JST）で解釈する
	loc := time.Local

	switch siteType {
	case "narou":
		if m := reNarouDate.FindString(clean); m != "" {
			if t, err := time.ParseInLocation("2006/01/02 15:04", m, loc); err == nil {
				return t, true
			}
		}
	case "kakuyomu":
		if m := reJpDate.FindString(clean); m != "" {
			if t, err := time.ParseInLocation("2006年01月02日 15:04", m, loc); err == nil {
				return t, true
			}
		}
	case "hameln":
		clean = reParentheses.ReplaceAllString(clean, "")
		clean = strings.ReplaceAll(clean, "(改)", "")
		clean = strings.ReplaceAll(clean, "（改）", "")
		clean = strings.TrimSpace(clean)
		if m := reJpDate.FindString(clean); m != "" {
			if t, err := time.ParseInLocation("2006年01月02日 15:04", m, loc); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

func toFileURI(absPath string) string {
	u := url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(absPath),
	}
	return u.String()
}

// GenerateBookmarks は DB の有効レコードから w3m 用ブックマークHTMLを出力する
func GenerateBookmarks(cfg *config.AppConfig, records []db.NovelRecord) error {
	// novelsBySite[site][author][series] = []bookmarkItem
	novelsBySite := map[string]map[string]map[string][]bookmarkItem{
		"narou":    {},
		"kakuyomu": {},
		"hameln":   {},
	}

	now := time.Now()
	maxAge := time.Duration(cfg.NewMarkDays) * 24 * time.Hour

	for _, r := range records {
		if r.Flag != 1 {
			continue
		}
		siteMap, ok := novelsBySite[r.SiteType]
		if !ok {
			continue
		}

		author := r.AuthorName
		if author == "" {
			author = "不明な作者"
		}
		series := r.SeriesName
		if series == "" {
			series = "N/A"
		}

		isNew := false
		if dt, parsed := parseLastUpdate(r.LastUpdate, r.SiteType); parsed {
			if now.Sub(dt) <= maxAge {
				isNew = true
			}
		}

		if _, exists := siteMap[author]; !exists {
			siteMap[author] = map[string][]bookmarkItem{}
		}
		siteMap[author][series] = append(siteMap[author][series], bookmarkItem{
			ID:    r.NovelID,
			Title: r.Title,
			IsNew: isNew,
		})
	}

	absHTMLDir, err := filepath.Abs(cfg.OutputHTMLDir)
	if err != nil {
		return fmt.Errorf("HTMLベースディレクトリ解決エラー: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(cfg.BookmarkPath), 0755); err != nil {
		return fmt.Errorf("ブックマーク出力ディレクトリ作成エラー: %w", err)
	}

	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=ja>\n<head>\n<meta charset=\"utf-8\">\n<title>Web小説 ブックマーク</title>\n</head>\n<body>\n")
	b.WriteString("<h1>Web小説 更新リスト</h1>\n")

	siteOrder := []struct {
		key   string
		label string
	}{
		{"narou", "小説家になろう"},
		{"kakuyomu", "カクヨム"},
		{"hameln", "ハーメルン"},
	}

	for _, site := range siteOrder {
		authorsDict := novelsBySite[site.key]
		if len(authorsDict) == 0 {
			continue
		}

		fmt.Fprintf(&b, "<h2>%s</h2>\n<ul>\n", site.label)

		authors := make([]string, 0, len(authorsDict))
		for a := range authorsDict {
			authors = append(authors, a)
		}
		sort.Strings(authors)

		for _, author := range authors {
			seriesDict := authorsDict[author]
			authorHasNew := false
			for _, list := range seriesDict {
				for _, item := range list {
					if item.IsNew {
						authorHasNew = true
						break
					}
				}
			}
			aPrefix := ""
			if authorHasNew {
				aPrefix = "[更新] "
			}

			fmt.Fprintf(&b, "  <li><b>%s%s</b>\n    <ul>\n", aPrefix, html.EscapeString(author))

			seriesNames := make([]string, 0, len(seriesDict))
			for s := range seriesDict {
				seriesNames = append(seriesNames, s)
			}
			sort.Strings(seriesNames)

			for _, series := range seriesNames {
				novelsList := seriesDict[series]
				hasSeries := series != "" && series != "N/A" && series != "シリーズなし"

				seriesHasNew := false
				for _, item := range novelsList {
					if item.IsNew {
						seriesHasNew = true
						break
					}
				}
				sPrefix := ""
				if seriesHasNew {
					sPrefix = "[更新] "
				}

				indent := "      "
				if hasSeries {
					fmt.Fprintf(&b, "      <li><i>【%s%s】</i>\n        <ul>\n", sPrefix, html.EscapeString(series))
					indent = "          "
				}

				for _, novel := range novelsList {
					nPrefix := ""
					if novel.IsNew {
						nPrefix = "[更新] "
					}
					htmlFile := filepath.Join(absHTMLDir, site.key, fmt.Sprintf("%s_%s.html", site.key, novel.ID))
					fileURI := toFileURI(htmlFile)
					fmt.Fprintf(&b, "%s<li><a href=\"%s\">%s%s</a></li>\n", indent, fileURI, nPrefix, html.EscapeString(novel.Title))
				}

				if hasSeries {
					b.WriteString("        </ul>\n      </li>\n")
				}
			}
			b.WriteString("    </ul>\n  </li>\n")
		}
		b.WriteString("</ul>\n")
	}

	b.WriteString("</body>\n</html>\n")

	if err := os.WriteFile(cfg.BookmarkPath, []byte(b.String()), 0644); err != nil {
		return fmt.Errorf("ブックマーク書き込みエラー: %w", err)
	}
	return nil
}
