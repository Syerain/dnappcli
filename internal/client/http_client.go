package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client 是 dnappcli 发起 HTTP 请求的封装。
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// Option 用于定制底层 *http.Client（如 TLS 校验选项）。
type Option func(*http.Client)

// WithInsecureSkipVerify 跳过 TLS 证书校验，仅用于本地自签证书调试。
// 生产环境不要使用。
func WithInsecureSkipVerify() Option {
	return func(c *http.Client) {
		tr, ok := http.DefaultTransport.(*http.Transport)
		var clone *http.Transport
		if ok {
			clone = tr.Clone()
		} else {
			clone = &http.Transport{}
		}
		if clone.TLSClientConfig == nil {
			clone.TLSClientConfig = &tls.Config{}
		}
		clone.TLSClientConfig.InsecureSkipVerify = true
		c.Transport = clone
	}
}

// New 构造一个 HTTP 客户端，baseURL 形如 "http://127.0.0.1:4703"
// 或 "https://127.0.0.1:4703"（server 开启 TLS 时），可选传入 Option。
func New(baseURL string, opts ...Option) *Client {
	c := &Client{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
	for _, opt := range opts {
		opt(c.httpClient)
	}
	return c
}

// DoJSON 是通用请求入口：method 为 http.MethodGet/Post 等；
// path 如 "/api/v1/user/me"；token 非空时自动带 Authorization: Bearer <token>；
// body 为 nil 时不带请求体，否则序列化为 JSON。
// 返回 HTTP 状态码与原始响应体字节。
func (c *Client) DoJSON(ctx context.Context, method, path, token string, body any) (statusCode int, respBody []byte, err error) {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return 0, nil, fmt.Errorf("marshal request body: %w", err)
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return 0, nil, fmt.Errorf("build request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read response body: %w", err)
	}

	return resp.StatusCode, data, nil
}

// PostJSON 向 path 发送带可选 token 的 JSON POST 请求。
func (c *Client) PostJSON(ctx context.Context, path, token string, body any) (statusCode int, respBody []byte, err error) {
	return c.DoJSON(ctx, http.MethodPost, path, token, body)
}

// PutJSON 向 path 发送带可选 token 的 JSON PUT 请求。
func (c *Client) PutJSON(ctx context.Context, path, token string, body any) (statusCode int, respBody []byte, err error) {
	return c.DoJSON(ctx, http.MethodPut, path, token, body)
}

// DeleteJSON 向 path 发送带可选 token 的 DELETE 请求。
func (c *Client) DeleteJSON(ctx context.Context, path, token string) (statusCode int, respBody []byte, err error) {
	return c.DoJSON(ctx, http.MethodDelete, path, token, nil)
}

// GetJSON 向 path 发送带可选 token 的 GET 请求。
func (c *Client) GetJSON(ctx context.Context, path, token string) (statusCode int, respBody []byte, err error) {
	return c.DoJSON(ctx, http.MethodGet, path, token, nil)
}

// GetJSONWithBody 向 path 发送带 JSON 请求体的 GET 请求。
// server 的通知读取接口（/api/v1/public/notif/get/*）以 JSON body 传参，
// 因此这里显式携带 body（Go 的 net/http 允许 GET 携带 body）。
func (c *Client) GetJSONWithBody(ctx context.Context, path, token string, body any) (statusCode int, respBody []byte, err error) {
	return c.DoJSON(ctx, http.MethodGet, path, token, body)
}
