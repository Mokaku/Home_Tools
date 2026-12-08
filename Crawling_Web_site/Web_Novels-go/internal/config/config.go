package config

import (
	"fmt"
	"path/filepath"

	"gopkg.in/ini.v1"
)

// AppConfig は config.ini の設定値を保持する構造体
type AppConfig struct {
	DefaultMode   string
	NewMarkDays   int
	DBPath        string
	ListDir       string
	OutputHTMLDir string
	OutputJSONDir string
	BookmarkPath  string
	UserAgents    map[string]string
	HamelnOver18  string
}

// Load は指定されたパスから config.ini を読み込む
func Load(configPath string) (*AppConfig, error) {
	cfgFile, err := ini.Load(configPath)
	if err != nil {
		return nil, fmt.Errorf("設定ファイルの読み込みに失敗しました (%s): %w", configPath, err)
	}

	baseDir := filepath.Dir(configPath)
	general := cfgFile.Section("general")
	paths := cfgFile.Section("paths")
	httpSec := cfgFile.Section("http")
	hamelnSec := cfgFile.Section("hameln")

	appCfg := &AppConfig{
		DefaultMode:   general.Key("default_mode").MustString("sqlite"),
		NewMarkDays:   general.Key("new_mark_days").MustInt(3),
		DBPath:        filepath.Join(baseDir, paths.Key("db_path").MustString("data/novels.db")),
		ListDir:       filepath.Join(baseDir, paths.Key("list_dir").MustString("data/lists")),
		OutputHTMLDir: filepath.Join(baseDir, paths.Key("output_html_dir").MustString("output/html")),
		OutputJSONDir: filepath.Join(baseDir, paths.Key("output_json_dir").MustString("output/json")),
		BookmarkPath:  filepath.Join(baseDir, paths.Key("bookmark_path").MustString("output/bookmark.html")),
		UserAgents: map[string]string{
			"narou":    httpSec.Key("ua_narou").String(),
			"kakuyomu": httpSec.Key("ua_kakuyomu").String(),
			"hameln":   httpSec.Key("ua_hameln").String(),
		},
		HamelnOver18: hamelnSec.Key("over18").MustString("off"),
	}

	return appCfg, nil
}

