package scraper

import (
	"fmt"
	"os"
	"sync"
	"time"

	"novels-go/internal/config"
	"novels-go/internal/db"
	"novels-go/internal/output"
)

// BatchOptions は一括バッチ実行時のオプション
type BatchOptions struct {
	SiteFilter string // 空文字の場合は narou と kakuyomu を並行実行
	Force      bool
	Interval   time.Duration
}

// RunBatch は有効な登録作品を一括スクレイピングし、最後にブックマークを更新する
func RunBatch(cfg *config.AppConfig, repo *db.Repository, client *HTTPClient, opts BatchOptions) error {
	startTime := time.Now()

	records, err := repo.ListNovels(opts.SiteFilter)
	if err != nil {
		return err
	}

	// サイト別に有効(flag==1)な作品を振り分け
	tasksBySite := map[string][]db.NovelRecord{}
	for _, r := range records {
		if r.Flag != 1 {
			continue
		}
		// サイト指定がない場合、Cloudflare影響のある hameln はスキップ
		if opts.SiteFilter == "" && r.SiteType == "hameln" {
			continue
		}
		tasksBySite[r.SiteType] = append(tasksBySite[r.SiteType], r)
	}

	if len(tasksBySite) == 0 {
		fmt.Println("実行対象の有効な作品がありません。")
		return nil
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	totalSuccess := 0
	totalErrors := 0

	// サイトごとに goroutine を起動し、サイト間は並行・サイト内は直列で実行
	for site, siteRecords := range tasksBySite {
		wg.Add(1)
		go func(siteName string, list []db.NovelRecord) {
			defer wg.Done()
			fmt.Printf("=== [%s] バッチ開始 (対象: %d 件) ===\n", siteName, len(list))

			for i, rec := range list {
				if i > 0 && opts.Interval > 0 {
					time.Sleep(opts.Interval)
				}

				var scrapeErr error
				switch siteName {
				case "narou":
					scrapeErr = ScrapeNarou(cfg, repo, client, rec.NovelID, opts.Force)
				case "kakuyomu":
					scrapeErr = ScrapeKakuyomu(cfg, repo, client, rec.NovelID, opts.Force)
				case "hameln":
					scrapeErr = ScrapeHameln(cfg, repo, client, rec.NovelID, opts.Force)
				default:
					scrapeErr = fmt.Errorf("未対応サイト: %s", siteName)
				}

				mu.Lock()
				if scrapeErr != nil {
					fmt.Fprintf(os.Stderr, "[%s] エラー (%s): %v\n", siteName, rec.NovelID, scrapeErr)
					totalErrors++
				} else {
					totalSuccess++
				}
				mu.Unlock()
			}

			fmt.Printf("=== [%s] バッチ完了 ===\n", siteName)
		}(site, siteRecords)
	}

	wg.Wait()

	// 全件取得後に最新のDB状態からブックマークHTMLを再生成
	fmt.Println("ブックマークHTMLを更新しています...")
	allRecords, err := repo.ListNovels("")
	if err != nil {
		return err
	}
	if err := output.GenerateBookmarks(cfg, allRecords); err != nil {
		return err
	}

	elapsed := time.Since(startTime).Round(time.Millisecond)
	fmt.Printf("\n全バッチ処理完了 (成功: %d 件, エラー: %d 件, 所要時間: %s)\n", totalSuccess, totalErrors, elapsed)
	return nil
}
