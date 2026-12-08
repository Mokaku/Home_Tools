package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"novels-go/internal/config"
	"novels-go/internal/db"
	"novels-go/internal/output"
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
	fmt.Println("  db list [--site narou|kakuyomu|hameln]  登録作品の一覧を表示")
	fmt.Println("  bookmark                                w3m用ブックマークHTMLを生成")
	fmt.Println("  render <site> <json_path>               保存済みJSONから目次HTMLを再生成")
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
		fmt.Println("使い方: novels db <list>")
		os.Exit(1)
	}

	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("db list", flag.ExitOnError)
		site := fs.String("site", "", "サイト種別で絞り込み (narou / kakuyomu / hameln)")
		_ = fs.Parse(args[1:])

		repo, err := db.Open(cfg.DBPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
			os.Exit(1)
		}
		defer repo.Close()

		records, err := repo.ListNovels(*site)
		if err != nil {
			fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
			os.Exit(1)
		}

		printNovelTable(records)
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

