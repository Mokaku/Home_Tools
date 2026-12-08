package scraper

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ErrNotFound は対象の作品ページが404（削除・非公開）だった場合に返されるエラー
var ErrNotFound = errors.New("対象ページが見つかりません (404 Not Found)")

// HTTPClient はスクレイピング用の共通HTTPクライアント
type HTTPClient struct {
	client *http.Client
}

// NewHTTPClient はタイムアウト付きのHTTPクライアントを生成する
func NewHTTPClient(timeout time.Duration) *HTTPClient {
	return &HTTPClient{
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

// FetchHTML は指定URLのHTML（またはテキスト）を取得して文字列で返す
func (c *HTTPClient) FetchHTML(targetURL string, userAgent string, cookies map[string]string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return "", fmt.Errorf("リクエスト生成エラー: %w", err)
	}

	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Language", "ja,en-US;q=0.9,en;q=0.8")

	for k, v := range cookies {
		if v != "" {
			req.AddCookie(&http.Cookie{
				Name:  k,
				Value: v,
			})
		}
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("HTTP通信エラー (%s): %w", targetURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("%w: %s", ErrNotFound, targetURL)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTPステータス異常 (%d): %s", resp.StatusCode, targetURL)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("レスポンス読み取りエラー: %w", err)
	}

	return string(bodyBytes), nil
}
