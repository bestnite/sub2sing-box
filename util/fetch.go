package util

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// bodySnippetLimit 限制回显的响应体长度，避免把整页错误 HTML 贴进终端。
const bodySnippetLimit = 200

// Fetch 以 GET 拉取 url 的响应体。
//
// 非 2xx 一律算失败，错误里带上 URL（敏感查询参数打码）、状态码和响应片段。
// 以前不看状态码直接返回响应体：抓模板时被反代/反爬规则拦下的 403 纯文本
// （例如 "Automated scraping is not allowed."）会被当成模板送去 JSON 解析，
// 最终只报出 "invalid character 'A' looking for beginning of value: row 1, column 1"，
// 既看不出是模板取不到，也看不出为什么。
//
// 状态码是确定的答复，不重试；只有网络错误和读响应体失败才重试。
func Fetch(rawURL string, maxRetryTimes int, userAgent string, header http.Header) (string, error) {
	if maxRetryTimes < 1 {
		maxRetryTimes = 1
	}
	var lastErr error
	for retryTime := 0; retryTime < maxRetryTimes; retryTime++ {
		req, err := http.NewRequest(http.MethodGet, rawURL, nil)
		if err != nil {
			return "", err
		}
		for key, values := range header {
			for _, value := range values {
				req.Header.Add(key, value)
			}
		}
		if userAgent != "" {
			req.Header.Set("User-Agent", userAgent)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", redactURL(rawURL), err)
			continue
		}
		data, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("%s: reading body: %w", redactURL(rawURL), readErr)
			continue
		}
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return "", fmt.Errorf(
				"%s: unexpected HTTP status %s: %s",
				redactURL(rawURL),
				resp.Status,
				bodySnippet(data),
			)
		}
		return string(data), nil
	}
	return "", lastErr
}

// HeaderFromMap 把配置里的 header 表转成 http.Header。
func HeaderFromMap(header map[string]string) http.Header {
	result := make(http.Header, len(header))
	for key, value := range header {
		result.Set(key, value)
	}
	return result
}

// bodySnippet 把响应体压成一行并截断，用来说明服务端到底回了什么。
func bodySnippet(data []byte) string {
	snippet := strings.Join(strings.Fields(string(data)), " ")
	if snippet == "" {
		return "(empty body)"
	}
	if utf8.RuneCountInString(snippet) > bodySnippetLimit {
		snippet = string([]rune(snippet)[:bodySnippetLimit]) + "…"
	}
	return snippet
}

// redactURL 给 URL 里的凭据类参数打码：报错经常写进终端、日志和 issue，
// 而订阅和私有仓库 raw 地址的 token 通常就挂在查询串上。
func redactURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	query := parsed.Query()
	redacted := false
	for key := range query {
		if !isSecretParam(key) {
			continue
		}
		query.Set(key, "REDACTED")
		redacted = true
	}
	if redacted {
		parsed.RawQuery = query.Encode()
	}
	if _, hasPassword := parsed.User.Password(); hasPassword {
		parsed.User = url.UserPassword(parsed.User.Username(), "***")
	}
	return parsed.String()
}

func isSecretParam(key string) bool {
	lower := strings.ToLower(key)
	for _, pattern := range []string{"token", "key", "secret", "password", "passwd", "sign"} {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}
