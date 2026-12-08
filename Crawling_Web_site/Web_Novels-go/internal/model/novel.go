package model

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Episode は各話の情報を表す構造体
type Episode struct {
	TypeName    string `json:"__typename"`
	EpNum       int    `json:"ep_num"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	PublishedAt string `json:"publishedAt"`
}

// Chapter は章（目次グループ）を表す構造体
type Chapter struct {
	TypeName    string    `json:"__typename"`
	ChpNum      any       `json:"chp_num"` // 数値または空文字 "" を許容
	ChapterName string    `json:"ChapterName"`
	Episodes    []Episode `json:"Episode"`
}

// Story は作品全体の統一データモデル
type Story struct {
	TypeName   string    `json:"__typename"`
	ID         string    `json:"id"`
	Series     string    `json:"series"`
	Title      string    `json:"title"`
	AuthorName string    `json:"AuthorName"`
	AuthorURL  string    `json:"AuthorUrl,omitempty"`
	LastUpdate string    `json:"LastUpdate,omitempty"`
	Chapters   []Chapter `json:"-"` // 動的キー(Chapters_1等)として個別に変換
}

// MarshalJSON は Python版互換の "Chapters_1", "Chapters_2"... 形式でJSON出力する
func (s Story) MarshalJSON() ([]byte, error) {
	rawMap := map[string]any{
		"__typename": s.TypeName,
		"id":         s.ID,
		"series":     s.Series,
		"title":      s.Title,
		"AuthorName": s.AuthorName,
	}
	if s.AuthorURL != "" {
		rawMap["AuthorUrl"] = s.AuthorURL
	}
	if s.LastUpdate != "" {
		rawMap["LastUpdate"] = s.LastUpdate
	}

	for i, ch := range s.Chapters {
		key := fmt.Sprintf("Chapters_%d", i+1)
		rawMap[key] = ch
	}

	return json.MarshalIndent(rawMap, "", "    ")
}

// UnmarshalJSON は Python版が出力した既存JSON ("Chapters_1"等) を Story 構造体へ読み込む
func (s *Story) UnmarshalJSON(data []byte) error {
	// 基本フィールドの読み込み用エイリアス
	type storyAlias struct {
		TypeName   string `json:"__typename"`
		ID         string `json:"id"`
		Series     string `json:"series"`
		Title      string `json:"title"`
		AuthorName string `json:"AuthorName"`
		AuthorURL  string `json:"AuthorUrl"`
		LastUpdate string `json:"LastUpdate"`
	}

	var alias storyAlias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}

	s.TypeName = alias.TypeName
	s.ID = alias.ID
	s.Series = alias.Series
	s.Title = alias.Title
	s.AuthorName = alias.AuthorName
	s.AuthorURL = alias.AuthorURL
	s.LastUpdate = alias.LastUpdate

	// 動的キー (Chapters_N) を抽出して番号順にソート
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawMap); err != nil {
		return err
	}

	type indexedChapter struct {
		index int
		data  json.RawMessage
	}
	var found []indexedChapter

	for k, v := range rawMap {
		if strings.HasPrefix(k, "Chapters_") {
			numStr := strings.TrimPrefix(k, "Chapters_")
			idx, err := strconv.Atoi(numStr)
			if err != nil {
				idx = 9999
			}
			found = append(found, indexedChapter{index: idx, data: v})
		}
	}

	sort.Slice(found, func(i, j int) bool {
		return found[i].index < found[j].index
	})

	s.Chapters = nil
	for _, item := range found {
		var ch Chapter
		if err := json.Unmarshal(item.data, &ch); err != nil {
			return err
		}
		s.Chapters = append(s.Chapters, ch)
	}

	return nil
}

