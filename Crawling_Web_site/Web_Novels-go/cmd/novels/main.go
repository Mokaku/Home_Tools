package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"novels-go/internal/config"
	"novels-go/internal/db"
	"novels-go/internal/output"
	"novels-go/internal/scraper"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cfg, err := config.Load("config.ini")
	if err != nil {
		fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
		os.Exit(1)
	}

	subcommand := os.Args[1]
	switch subcommand {
	case "batch":
		runBatchCommand(cfg, os.Args[2:])
	case "scrape":
		runScrapeCommand(cfg, os.Args[2:])
	case "db":
		runDBCommand(cfg, os.Args[2:])
	case "bookmark":
		runBookmarkCommand(cfg)
	case "render":
		runRenderCommand(cfg, os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "不明なサブコマンドです: %s\n\n", subcommand)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("使い方: novels <サブコマンド> [オプション]")
	fmt.Println("  batch [--site narou|kakuyomu] [--force]  有効作品を一括取得しブックマーク更新")
	fmt.Println("  scrape <site> <novel_id> [--force]       指定サイトの1作品を取得・更新")
	fmt.Println("  db list [--site narou|kakuyomu|hameln]   登録作品の一覧を表示")
	fmt.Println("  db add <site> <novel_id>                 新規作品をDBに登録 (ON状態)")
	fmt.Println("  db enable <novel_id>                     指定作品の監視をONにする")
	fmt.Println("  db disable <novel_id>                    指定作品の監視をOFFにする")
	fmt.Println("  bookmark                                 w3m用ブックマークHTMLを生成")
	fmt.Println("  render <site> <json_path>                保存済みJSONから目次HTMLを再生成")
}

func runBatchCommand(cfg *config.AppConfig, args []string) {
	fs := flag.NewFlagSet("batch", flag.ExitOnError)
	site := fs.String("site", "", "特定サイトのみ実行 (narou / kakuyomu / hameln)")
	force := fs.Bool("force", false, "更新日時が変わっていなくても全件HTML/JSONを再出力")
	intervalMs := fs.Int("interval", 500, "同一サイト内のリクエスト間隔(ミリ秒)")
	_ = fs.Parse(args)

	repo, err := db.Open(cfg.DBPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
		os.Exit(1)
	}
	defer repo.Close()

	client := scraper.NewHTTPClient(15 * time.Second)
	opts := scraper.BatchOptions{
		SiteFilter: *site,
		Force:      *force,
		Interval:   time.Duration(*intervalMs) * time.Millisecond,
	}

	if err := scraper.RunBatch(cfg, repo, client, opts); err != nil {
		fmt.Fprintf(os.Stderr, "バッチ実行エラー: %v\n", err)
		os.Exit(1)
	}
}

func runScrapeCommand(cfg *config.AppConfig, args []string) {
	if len(args) < 2 {
		fmt.Println("使い方: novels scrape <narou|kakuyomu|hameln> <novel_id> [--force]")
		os.Exit(1)
	}

	siteType := args[0]
	novelID := args[1]

	fs := flag.NewFlagSet("scrape", flag.ExitOnError)
	force := fs.Bool("force", false, "更新日時が変わっていなくても強制出力する")
	_ = fs.Parse(args[2:])

	repo, err := db.Open(cfg.DBPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
		os.Exit(1)
	}
	defer repo.Close()

	client := scraper.NewHTTPClient(15 * time.Second)

	switch siteType {
	case "narou":
		err = scraper.ScrapeNarou(cfg, repo, client, novelID, *force)
	case "kakuyomu":
		err = scraper.ScrapeKakuyomu(cfg, repo, client, novelID, *force)
	case "hameln":
		err = scraper.ScrapeHameln(cfg, repo, client, novelID, *force)
	default:
		fmt.Fprintf(os.Stderr, "未対応のサイト種別です: %s\n", siteType)
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "スクレイピングエラー: %v\n", err)
		os.Exit(1)
	}
}

func runBookmarkCommand(cfg *config.AppConfig) {
	fmt.Println("w3m用階層型ブックマークを生成しています...")
	repo, err := db.Open(cfg.DBPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
		os.Exit(1)
	}
	defer repo.Close()

	records, err := repo.ListNovels("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
		os.Exit(1)
	}

	if err := output.GenerateBookmarks(cfg, records); err != nil {
		fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("完了: %s に出力しました。\n", cfg.BookmarkPath)
}

func runRenderCommand(cfg *config.AppConfig, args []string) {
	if len(args) < 2 {
		fmt.Println("使い方: novels render <narou|kakuyomu|hameln> <json_path>")
		os.Exit(1)
	}
	siteType := args[0]
	jsonPath := args[1]

	if err := output.RenderFromJSONFile(cfg, siteType, jsonPath); err != nil {
		fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("HTMLを再生成しました: %s\n", filepath.Base(jsonPath))
}

func runDBCommand(cfg *config.AppConfig, args []string) {
	if len(args) < 1 {
		fmt.Println("使い方: novels db <list|add|enable|disable>")
		os.Exit(1)
	}

	repo, err := db.Open(cfg.DBPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
		os.Exit(1)
	}
	defer repo.Close()

	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("db list", flag.ExitOnError)
		site := fs.String("site", "", "サイト種別で絞り込み (narou / kakuyomu / hameln)")
		_ = fs.Parse(args[1:])

		records, err := repo.ListNovels(*site)
		if err != nil {
			fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
			os.Exit(1)
		}
		printNovelTable(records)

	case "add":
		if len(args) < 3 {
			fmt.Println("使い方: novels db add <narou|kakuyomu|hameln> <novel_id>")
			os.Exit(1)
		}
		if err := repo.AddNovel(args[1], args[2]); err != nil {
			fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("登録完了: [%s] %s (ON)\n", args[1], args[2])

	case "enable":
		if len(args) < 2 {
			fmt.Println("使い方: novels db enable <novel_id>")
			os.Exit(1)
		}
		affected, err := repo.SetFlag(args[1], 1)
		if err != nil {
			fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
			os.Exit(1)
		}
		if affected == 0 {
			fmt.Printf("対象IDが見つかりません: %s\n", args[1])
		} else {
			fmt.Printf("監視をONにしました: %s\n", args[1])
		}

	case "disable":
		if len(args) < 2 {
			fmt.Println("使い方: novels db disable <novel_id>")
			os.Exit(1)
		}
		affected, err := repo.SetFlag(args[1], 0)
		if err != nil {
			fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
			os.Exit(1)
		}
		if affected == 0 {
			fmt.Printf("対象IDが見つかりません: %s\n", args[1])
		} else {
			fmt.Printf("監視をOFFにしました: %s\n", args[1])
		}

	default:
		fmt.Fprintf(os.Stderr, "不明な db サブコマンドです: %s\n", args[0])
		os.Exit(1)
	}
}

func printNovelTable(records []db.NovelRecord) {
	if len(records) == 0 {
		fmt.Println("登録されているデータがありません。")
		return
	}

	fmt.Printf("%-10s | %-22s | %-4s | %-20s | %s\n", "SITE", "ID", "FLAG", "LAST_UPDATE", "TITLE")
	fmt.Println(strings.Repeat("-", 95))

	for _, r := range records {
		status := "OFF"
		if r.Flag == 1 {
			status = "ON "
		}
		upd := r.LastUpdate
		if upd == "" {
			upd = "-"
		}
		title := r.Title
		if title == "" {
			title = "(未取得)"
		}
		runes := []rune(title)
		if len(runes) > 35 {
			title = string(runes[:35]) + "..."
		}

		fmt.Printf("%-10s | %-22s | %-4s | %-20s | %s\n", r.SiteType, r.NovelID, status, upd, title)
	}
	fmt.Printf("\n合計: %d 件\n", len(records))
}
