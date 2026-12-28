package scraper

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"novels-go/internal/config"
	"novels-go/internal/db"
	"novels-go/internal/model"
	"novels-go/internal/output"
)

var reNextData = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)

// apolloState はカクヨムの __NEXT_DATA__ 内の __APOLLO_STATE__ を柔軟に扱うマップ
type apolloState map[string]map[string]any

func (a apolloState) getString(key, field string) string {
	obj, ok := a[key]
	if !ok {
		return ""
	}
	val, ok := obj[field].(string)
	if !ok {
		return ""
	}
	return val
}

func (a apolloState) getRef(key, field string) string {
	obj, ok := a[key]
	if !ok {
		return ""
	}
	refObj, ok := obj[field].(map[string]any)
	if !ok {
		return ""
	}
	ref, _ := refObj["__ref"].(string)
	return ref
}

func (a apolloState) getRefSlice(key, field string) []string {
	obj, ok := a[key]
	if !ok {
		return nil
	}
	rawSlice, ok := obj[field].([]any)
	if !ok {
		return nil
	}
	var refs []string
	for _, item := range rawSlice {
		if m, ok := item.(map[string]any); ok {
			if ref, ok := m["__ref"].(string); ok {
				refs = append(refs, ref)
			}
		}
	}
	return refs
}

// formatKakuyomuDate は ISO8601形式 ("2026-12-06T13:08:00Z") を JST の "2026年12月06日 22:08" に変換する
func formatKakuyomuDate(isoStr string) string {
	if isoStr == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, isoStr)
	if err != nil {
		// ミリ秒付きなど別フォーマットのフォールバック
		t, err = time.Parse("2006-01-02T15:04:05.000Z", isoStr)
		if err != nil {
			return isoStr
		}
	}
	jst := time.FixedZone("Asia/Tokyo", 9*60*60)
	return t.In(jst).Format("2006年01月02日 15:04")
}

// ScrapeKakuyomu は指定IDのカクヨム作品を取得し、DB同期とHTML/JSON出力を行う
func ScrapeKakuyomu(cfg *config.AppConfig, repo *db.Repository, client *HTTPClient, novelID string, force bool) error {
	siteType := "kakuyomu"
	workURL := fmt.Sprintf("https://kakuyomu.jp/works/%s", novelID)
	fmt.Printf("[%s] 取得開始: %s\n", siteType, workURL)

	htmlText, err := client.FetchHTML(workURL, cfg.UserAgents[siteType], nil)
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

	// <script id="__NEXT_DATA__"> の抽出
	matches := reNextData.FindStringSubmatch(htmlText)
	if len(matches) < 2 {
		return fmt.Errorf("[%s] __NEXT_DATA__ が見つかりませんでした: %s", siteType, novelID)
	}

	var nextData struct {
		Props struct {
			PageProps struct {
				ApolloState apolloState `json:"__APOLLO_STATE__"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(matches[1]), &nextData); err != nil {
		return fmt.Errorf("[%s] __NEXT_DATA__ のJSONパースに失敗: %w", siteType, err)
	}

	state := nextData.Props.PageProps.ApolloState
	workKey := "Work:" + novelID
	if _, exists := state[workKey]; !exists {
		return fmt.Errorf("[%s] Workオブジェクト(%s)が見つかりませんでした", siteType, workKey)
	}

	title := state.getString(workKey, "title")

	// 作者情報の取得
	authorName := "不明な作者"
	authorURL := ""
	if authorRef := state.getRef(workKey, "author"); authorRef != "" {
		if name := state.getString(authorRef, "activityName"); name != "" {
			authorName = name
		}
		if screenName := state.getString(authorRef, "name"); screenName != "" {
			authorURL = fmt.Sprintf("https://kakuyomu.jp/users/%s", screenName)
		}
	}

	// シリーズ情報の取得
	seriesName := "シリーズなし"
	if seriesRef := state.getRef(workKey, "series"); seriesRef != "" {
		if sTitle := state.getString(seriesRef, "title"); sTitle != "" {
			seriesName = sTitle
		}
	}

	// 目次（TableOfContentsChapter と Episode）の構築
	// 新仕様 (tableOfContentsV2) を優先し、存在しない場合は旧仕様 (tableOfContents) を参照する
	tocRefs := state.getRefSlice(workKey, "tableOfContentsV2")
	if len(tocRefs) == 0 {
		tocRefs = state.getRefSlice(workKey, "tableOfContents")
	}
	var chapters []model.Chapter
	epSeq := 1
	latestDate := ""

	if len(tocRefs) > 0 {
		for idx, tocRef := range tocRefs {
			chapterRef := state.getRef(tocRef, "chapter")
			chapterTitle := ""
			var chpNum any = ""
			if chapterRef != "" {
				chapterTitle = state.getString(chapterRef, "title")
				chpNum = idx + 1
			}

			epRefs := state.getRefSlice(tocRef, "episodeUnions")
			var episodes []model.Episode

			for _, epRef := range epRefs {
				if _, exists := state[epRef]; !exists {
					continue
				}
				epID := strings.TrimPrefix(epRef, "Episode:")
				epTitle := state.getString(epRef, "title")
				pubAt := formatKakuyomuDate(state.getString(epRef, "publishedAt"))
				if pubAt != "" {
					latestDate = pubAt
				}

				episodes = append(episodes, model.Episode{
					TypeName:    "Episode",
					EpNum:       epSeq,
					URL:         fmt.Sprintf("https://kakuyomu.jp/works/%s/episodes/%s", novelID, epID),
					Title:       epTitle,
					PublishedAt: pubAt,
				})
				epSeq++
			}

			if len(episodes) > 0 || chapterTitle != "" {
				chapters = append(chapters, model.Chapter{
					TypeName:    "Chapter",
					ChpNum:      chpNum,
					ChapterName: chapterTitle,
					Episodes:    episodes,
				})
			}
		}
	} else {
		// tableOfContents が空の場合は、__APOLLO_STATE__ 直下の "Episode:" キーを直接収集する
		var epKeys []string
		for k := range state {
			if strings.HasPrefix(k, "Episode:") {
				epKeys = append(epKeys, k)
			}
		}
		// Go の map は走査順がランダムなため、公開日時（ISO8601文字列）順で安定ソートする
		sort.Slice(epKeys, func(i, j int) bool {
			return state.getString(epKeys[i], "publishedAt") < state.getString(epKeys[j], "publishedAt")
		})

		var episodes []model.Episode
		for idx, epKey := range epKeys {
			epID := strings.TrimPrefix(epKey, "Episode:")
			epTitle := state.getString(epKey, "title")
			pubAt := formatKakuyomuDate(state.getString(epKey, "publishedAt"))
			if pubAt != "" {
				latestDate = pubAt
			}

			episodes = append(episodes, model.Episode{
				TypeName:    "Episode",
				EpNum:       idx + 1,
				URL:         fmt.Sprintf("https://kakuyomu.jp/works/%s/episodes/%s", novelID, epID),
				Title:       epTitle,
				PublishedAt: pubAt,
			})
		}

		if len(episodes) > 0 {
			chapters = append(chapters, model.Chapter{
				TypeName:    "Chapter",
				ChpNum:      "",
				ChapterName: "",
				Episodes:    episodes,
			})
		}
	}

	story := model.Story{
		TypeName:   "Work",
		ID:         novelID,
		Series:     seriesName,
		Title:      title,
		AuthorName: authorName,
		AuthorURL:  authorURL,
		LastUpdate: latestDate,
		Chapters:   chapters,
	}

	// DB同期と更新判定
	isUpdated, err := repo.SyncNovelStatus(db.SyncParams{
		NovelID:    novelID,
		SiteType:   siteType,
		Title:      title,
		LastUpdate: latestDate,
		AuthorName: authorName,
		SeriesName: seriesName,
	})
	if err != nil {
		return err
	}

	if isUpdated || force {
		if err := output.SaveOutputs(cfg, siteType, story, authorURL); err != nil {
			return err
		}
		fmt.Printf("[%s] 保存完了: %s (最終更新: %s)\n", siteType, title, latestDate)
	} else {
		fmt.Printf("[%s] 更新なし: %s (最終更新: %s)\n", siteType, title, latestDate)
	}

	return nil
}
