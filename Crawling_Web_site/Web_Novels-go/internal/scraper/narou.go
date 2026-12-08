package scraper

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"novels-go/internal/config"
	"novels-go/internal/db"
	"novels-go/internal/model"
	"novels-go/internal/output"
)

const narouBaseURL = "https://ncode.syosetu.com"

func parseNarouBaseInfo(doc *goquery.Document) (seriesName, title, author string) {
	seriesNode := doc.Find(".p-novel__series").First()
	if seriesNode.Length() == 0 {
		seriesName = "N/A"
	} else {
		seriesName = strings.TrimSpace(seriesNode.Text())
	}

	titleNode := doc.Find(".p-novel__title").First()
	if titleNode.Length() == 0 {
		title = "エラー"
	} else {
		title = strings.TrimSpace(titleNode.Text())
	}

	authorNode := doc.Find(".p-novel__author").First()
	if authorNode.Length() == 0 {
		author = "エラー"
	} else {
		rawAuthor := strings.TrimSpace(authorNode.Text())
		rawAuthor = strings.TrimPrefix(rawAuthor, "作者：")
		rawAuthor = strings.TrimPrefix(rawAuthor, "作者:")
		author = strings.TrimSpace(rawAuthor)
	}

	return seriesName, title, author
}

func parseNarouPageCount(doc *goquery.Document) int {
	pager := doc.Find("div.c-pager").First()
	if pager.Length() == 0 {
		return 1
	}
	lastLink := pager.Find("a.c-pager__item--last").First()
	href, exists := lastLink.Attr("href")
	if !exists || href == "" {
		return 1
	}
	parsedURL, err := url.Parse(href)
	if err != nil {
		return 1
	}
	pStr := parsedURL.Query().Get("p")
	if pNum, err := strconv.Atoi(pStr); err == nil && pNum > 0 {
		return pNum
	}
	return 1
}

// ScrapeNarou は指定IDの「小説家になろう」作品を取得し、DB同期とHTML/JSON出力を行う
func ScrapeNarou(cfg *config.AppConfig, repo *db.Repository, client *HTTPClient, novelID string, force bool) error {
	siteType := "narou"
	novelID = strings.ToLower(strings.TrimSpace(novelID))
	loadURL := fmt.Sprintf("%s/%s/", narouBaseURL, novelID)
	fmt.Printf("[%s] 取得開始: %s\n", siteType, loadURL)

	ua := cfg.UserAgents[siteType]
	firstHTML, err := client.FetchHTML(loadURL, ua, nil)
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

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(firstHTML))
	if err != nil {
		return fmt.Errorf("[%s] HTMLパースエラー: %w", siteType, err)
	}

	seriesName, title, author := parseNarouBaseInfo(doc)
	if title == "" || strings.Contains(title, "エラー") {
		return fmt.Errorf("[%s] 作品情報の取得に失敗しました (ID: %s)", siteType, novelID)
	}

	totalPages := parseNarouPageCount(doc)
	fmt.Printf("[%s] タイトル: %s / 作者: %s / 総ページ数: %d\n", siteType, title, author, totalPages)

	var chapters []model.Chapter
	currentChapter := model.Chapter{
		TypeName:    "Chapter",
		ChpNum:      "",
		ChapterName: "",
	}
	chpSeq := 1
	epSeq := 1
	latestDate := ""

	for page := 1; page <= totalPages; page++ {
		var pageDoc *goquery.Document
		if page == 1 {
			pageDoc = doc
		} else {
			time.Sleep(500 * time.Millisecond) // サーバー負荷軽減ウェイト
			pageURL := fmt.Sprintf("%s/%s/?p=%d", narouBaseURL, novelID, page)
			pageHTML, fetchErr := client.FetchHTML(pageURL, ua, nil)
			if fetchErr != nil {
				return fmt.Errorf("[%s] ページ%d取得エラー: %w", siteType, page, fetchErr)
			}
			pageDoc, err = goquery.NewDocumentFromReader(strings.NewReader(pageHTML))
			if err != nil {
				return fmt.Errorf("[%s] ページ%dパースエラー: %w", siteType, page, err)
			}
		}

		eplist := pageDoc.Find("div.p-eplist").First()
		if eplist.Length() == 0 {
			continue
		}

		eplist.Find(".p-eplist__chapter-title, .p-eplist__sublist").Each(func(_ int, sel *goquery.Selection) {
			subtitleLink := sel.Find(".p-eplist__subtitle").First()
			if subtitleLink.Length() == 0 {
				// 章見出しの場合：それまでにエピソードが溜まっていれば確定させる
				if len(currentChapter.Episodes) > 0 || currentChapter.ChapterName != "" {
					chapters = append(chapters, currentChapter)
				}
				chTitle := strings.TrimSpace(sel.Text())
				currentChapter = model.Chapter{
					TypeName:    "Chapter",
					ChpNum:      chpSeq,
					ChapterName: chTitle,
				}
				chpSeq++
			} else {
				// 各話エピソードの場合
				href, _ := subtitleLink.Attr("href")
				epTitle := strings.TrimSpace(subtitleLink.Text())
				updateNode := sel.Find(".p-eplist__update").First()

				// 改稿表記（<span title="2026/... 改稿">）があってもテキスト全体を取得
				pubAt := strings.TrimSpace(updateNode.Text())
				pubAt = strings.ReplaceAll(pubAt, "\n", "")
				pubAt = strings.Join(strings.Fields(pubAt), " ")

				if pubAt != "" {
					latestDate = pubAt
				}

				currentChapter.Episodes = append(currentChapter.Episodes, model.Episode{
					TypeName:    "Episode",
					EpNum:       epSeq,
					URL:         narouBaseURL + href,
					Title:       epTitle,
					PublishedAt: pubAt,
				})
				epSeq++
			}
		})
	}

	// 最後の章を追加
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
