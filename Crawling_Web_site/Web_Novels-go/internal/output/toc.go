package output

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"

	"novels-go/internal/config"
	"novels-go/internal/model"
)

const tocHTMLTemplate = `<!DOCTYPE html>
<html lang="ja">
<head><meta charset="utf-8"><title>{{.Story.Title}}(id:{{.Story.ID}})</title></head>
<body>
<h1>目次</h1>
<h2> {{.Story.Title}} (id: {{.Story.ID}}) </h2>
<h2> by <a href="{{.AuthorURL}}">{{.Story.AuthorName}}</a>{{if .Story.LastUpdate}} ( 最終更新日：{{.Story.LastUpdate}} ){{end}} </h2>
{{range .Story.Chapters}}{{if .ChapterName}}<h3>{{if .ChpNum}}Chapter: {{.ChpNum}} {{end}}{{.ChapterName}}</h3>
{{end}}<ul>
{{range .Episodes}}<li>Episode:{{.EpNum}} <a href="{{.URL}}">{{.Title}}</a> /{{.PublishedAt}}</li>
{{end}}</ul>
{{end}}</body>
</html>
`

type tocTemplateData struct {
	Story     model.Story
	AuthorURL string
}

// RenderTocHTML は Story 構造体から目次HTMLファイルを書き出す
func RenderTocHTML(story model.Story, htmlPath string, fallbackAuthorURL string) error {
	if err := os.MkdirAll(filepath.Dir(htmlPath), 0755); err != nil {
		return fmt.Errorf("HTML出力ディレクトリ作成エラー: %w", err)
	}

	tmpl, err := template.New("toc").Parse(tocHTMLTemplate)
	if err != nil {
		return fmt.Errorf("HTMLテンプレート解析エラー: %w", err)
	}

	authorURL := story.AuthorURL
	if authorURL == "" {
		authorURL = fallbackAuthorURL
	}

	f, err := os.Create(htmlPath)
	if err != nil {
		return fmt.Errorf("HTMLファイル作成エラー: %w", err)
	}
	defer f.Close()

	data := tocTemplateData{
		Story:     story,
		AuthorURL: authorURL,
	}
	return tmpl.Execute(f, data)
}

// SaveOutputs は JSON と HTML の両方を所定のディレクトリへ保存する
func SaveOutputs(cfg *config.AppConfig, siteType string, story model.Story, fallbackAuthorURL string) error {
	prefix := siteType + "_"
	jsonPath := filepath.Join(cfg.OutputJSONDir, siteType, prefix+story.ID+".json")
	htmlPath := filepath.Join(cfg.OutputHTMLDir, siteType, prefix+story.ID+".html")

	if err := os.MkdirAll(filepath.Dir(jsonPath), 0755); err != nil {
		return fmt.Errorf("JSON出力ディレクトリ作成エラー: %w", err)
	}

	jsonBytes, err := json.Marshal(story)
	if err != nil {
		return fmt.Errorf("JSONシリアライズエラー: %w", err)
	}

	if err := os.WriteFile(jsonPath, append(jsonBytes, '\n'), 0644); err != nil {
		return fmt.Errorf("JSONファイル書き込みエラー: %w", err)
	}

	return RenderTocHTML(story, htmlPath, fallbackAuthorURL)
}

// RenderFromJSONFile は既存のJSONファイルを読み込み、HTMLを再生成する
func RenderFromJSONFile(cfg *config.AppConfig, siteType string, jsonPath string) error {
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		return fmt.Errorf("JSON読み込みエラー: %w", err)
	}

	var story model.Story
	if err := json.Unmarshal(raw, &story); err != nil {
		return fmt.Errorf("JSONパースエラー: %w", err)
	}

	htmlPath := filepath.Join(cfg.OutputHTMLDir, siteType, fmt.Sprintf("%s_%s.html", siteType, story.ID))
	return RenderTocHTML(story, htmlPath, "")
}

