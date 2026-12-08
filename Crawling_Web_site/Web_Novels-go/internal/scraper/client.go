package scraper

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/imroc/req/v3"
)

// ErrNotFound は対象の作品ページが404（削除・非公開）だった場合に返されるエラー
var ErrNotFound = errors.New("対象ページが見つかりません (404 Not Found)")

// HTTPClient は Chrome ブラウザの TLS/HTTP2 フィンガープリントを再現して HTML を取得する共通クライアント
type HTTPClient struct {
	client *req.Client
}

// NewHTTPClient は指定タイムアウト付きのHTTPクライアントを生成する
func NewHTTPClient(timeout time.Duration) *HTTPClient {
	c := req.C().
		ImpersonateChrome().
		SetTimeout(timeout)

	return &HTTPClient{
		client: c,
	}
}

// FetchHTML は指定 URL から HTML 文字列を取得する
func (c *HTTPClient) FetchHTML(targetURL string, userAgent string, cookies map[string]string) (string, error) {
	r := c.client.R()

	if userAgent != "" {
		r.SetHeader("User-Agent", userAgent)
	}
	r.SetHeader("Accept-Language", "ja,en-US;q=0.9,en;q=0.8")

	for k, v := range cookies {
		if v != "" {
			r.SetCookies(&http.Cookie{Name: k, Value: v})
		}
	}

	resp, err := r.Get(targetURL)
	if err != nil {
		return "", fmt.Errorf("HTTP通信エラー (%s): %w", targetURL, err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("%w: %s", ErrNotFound, targetURL)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTPステータス異常 (%d): %s", resp.StatusCode, targetURL)
	}

	return resp.String(), nil
}
