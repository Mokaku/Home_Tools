package scraper

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"novels-go/internal/config"
	"novels-go/internal/db"
	"novels-go/internal/model"
	"novels-go/internal/output"
)

const hamelnBaseURL = "https://syosetu.org"

var reHamelnEpHref = regexp.MustCompile(`^\d+\.html`)

func parseHamelnBaseInfo(doc *goquery.Document) (seriesName, title, author string) {
	titleNode := doc.Find("title").First()
	rawTitle := strings.TrimSpace(titleNode.Text())
	if rawTitle != "" && !strings.Contains(rawTitle, "エラー") {
		title = strings.TrimSpace(strings.ReplaceAll(rawTitle, " - ハーメルン", ""))
	} else {
		title = "エラー"
	}

	author = "エラー"
	doc.Find("a").EachWithBreak(func(_ int, sel *goquery.Selection) bool {
		href, exists := sel.Attr("href")
		if exists && strings.Contains(href, "user") {
			author = strings.TrimSpace(sel.Text())
			return false
		}
		return true
	})

	return "N/A", title, author
}

// ScrapeHameln は指定IDのハーメルン作品を取得し、DB同期とHTML/JSON出力を行う
func ScrapeHameln(cfg *config.AppConfig, repo *db.Repository, client *HTTPClient, novelID string, force bool) error {
	siteType := "hameln"
	novelID = strings.TrimSpace(novelID)
	loadURL := fmt.Sprintf("%s/novel/%s/", hamelnBaseURL, novelID)
	fmt.Printf("[%s] 取得開始: %s\n", siteType, loadURL)

	cookies := map[string]string{
		"over18": cfg.HamelnOver18,
	}

	htmlText, err := client.FetchHTML(loadURL, cfg.UserAgents[siteType], cookies)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			fmt.Printf("[%s] 404 Not Found: %s (削除済みとしてDBフラグを0に更新します)\n", siteType, novelID)
			_, syncErr := repo.SyncNovelStatus(db.SyncParams{
				NovelID:   novelID,
				SiteType:  siteType,
				IsDeleted: true,
			})
			return syncErr
		}
		return err
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlText))
	if err != nil {
		return fmt.Errorf("[%s] HTMLパースエラー: %w", siteType, err)
	}

	seriesName, title, author := parseHamelnBaseInfo(doc)
	if title == "" || strings.Contains(title, "エラー") {
		return fmt.Errorf("[%s] 作品情報の取得に失敗しました (ID: %s)", siteType, novelID)
	}

	fmt.Printf("[%s] タイトル: %s / 作者: %s\n", siteType, title, author)

	var chapters []model.Chapter
	currentChapter := model.Chapter{
		TypeName:    "Chapter",
		ChpNum:      "",
		ChapterName: "",
	}
	chpSeq := 1
	epSeq := 1
	latestDate := ""

	table := doc.Find(`table[width="100%"]`).First()
	if table.Length() > 0 {
		table.Find("tr").Each(func(_ int, row *goquery.Selection) {
			chapterTag := row.Find("strong").First()
			linkTag := row.Find("a").First()

			if chapterTag.Length() > 0 && linkTag.Length() == 0 {
				if len(currentChapter.Episodes) > 0 || currentChapter.ChapterName != "" {
					chapters = append(chapters, currentChapter)
				}
				chTitle := strings.TrimSpace(chapterTag.Text())
				currentChapter = model.Chapter{
					TypeName:    "Chapter",
					ChpNum:      chpSeq,
					ChapterName: chTitle,
				}
				chpSeq++
			} else if linkTag.Length() > 0 {
				href, exists := linkTag.Attr("href")
				if exists && (strings.Contains(href, "./") || reHamelnEpHref.MatchString(href)) {
					tds := row.Find("td")
					if tds.Length() >= 2 {
						epTitle := strings.TrimSpace(linkTag.Text())
						cleanHref := strings.ReplaceAll(href, "./", "")
						epURL := fmt.Sprintf("%s/novel/%s/%s", hamelnBaseURL, novelID, cleanHref)

						pubAt := strings.TrimSpace(tds.Eq(1).Text())
						pubAt = strings.ReplaceAll(pubAt, "\n", "")
						pubAt = strings.Join(strings.Fields(pubAt), " ")

						if pubAt != "" {
							latestDate = pubAt
						}

						currentChapter.Episodes = append(currentChapter.Episodes, model.Episode{
							TypeName:    "Episode",
							EpNum:       epSeq,
							URL:         epURL,
							Title:       epTitle,
							PublishedAt: pubAt,
						})
						epSeq++
					}
				}
			}
		})
	}

	if len(currentChapter.Episodes) > 0 || currentChapter.ChapterName != "" {
		chapters = append(chapters, currentChapter)
	}

	story := model.Story{
		TypeName:   "Story",
		ID:         novelID,
		Series:     seriesName,
		Title:      title,
		AuthorName: author,
		AuthorURL:  loadURL,
		LastUpdate: latestDate,
		Chapters:   chapters,
	}

	isUpdated, err := repo.SyncNovelStatus(db.SyncParams{
		NovelID:    novelID,
		SiteType:   siteType,
		Title:      title,
		LastUpdate: latestDate,
		AuthorName: author,
		SeriesName: seriesName,
	})
	if err != nil {
		return err
	}

	if isUpdated || force {
		if err := output.SaveOutputs(cfg, siteType, story, loadURL); err != nil {
			return err
		}
		fmt.Printf("[%s] 保存完了: %s (最終更新: %s)\n", siteType, title, latestDate)
	} else {
		fmt.Printf("[%s] 更新なし: %s (最終更新: %s)\n", siteType, title, latestDate)
	}

	return nil
}
