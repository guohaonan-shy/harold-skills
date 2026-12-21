package research

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultTimeout is the default single-request and async-poll timeout.
const DefaultTimeout = 45 * time.Second

var retryBackoffs = []time.Duration{1 * time.Second, 3 * time.Second}

const defaultPollInterval = 1 * time.Second

// Client calls the Monid HTTP API with bearer authentication and retry support.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
	timeout    time.Duration
	sleep      func(time.Duration)
	now        func() time.Time
}

// NewClient constructs a Monid API client.
func NewClient(baseURL, apiKey string, httpClient *http.Client, timeout time.Duration, sleep func(time.Duration), now func() time.Time) *Client {
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if sleep == nil {
		sleep = time.Sleep
	}
	if now == nil {
		now = time.Now
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		httpClient: httpClient,
		timeout:    timeout,
		sleep:      sleep,
		now:        now,
	}
}

// Balance fetches the live workspace wallet balance from GET /v1/wallet/balance.
func (c *Client) Balance(ctx context.Context) (json.RawMessage, error) {
	body, _, err := c.doJSON(ctx, http.MethodGet, "/v1/wallet/balance", nil)
	return body, err
}

// Discover searches the Monid endpoint catalog via POST /v1/discover/endpoints.
// When freeOnly is true, the request restricts results to endpoints tagged "free".
func (c *Client) Discover(ctx context.Context, query string, freeOnly bool, limit int) (json.RawMessage, error) {
	req := map[string]any{"q": query}
	if freeOnly {
		req["tags"] = []string{"free"}
	}
	if limit > 0 {
		req["limit"] = limit
	}
	body, _, err := c.doJSON(ctx, http.MethodPost, "/v1/discover/endpoints", req)
	return body, err
}

// Inspect fetches an endpoint's input schema, tags, and price via POST /v1/inspect.
func (c *Client) Inspect(ctx context.Context, provider, endpoint string) (json.RawMessage, error) {
	req := map[string]string{
		"provider": provider,
		"endpoint": endpoint,
	}
	body, _, err := c.doJSON(ctx, http.MethodPost, "/v1/inspect", req)
	return body, err
}

// RunFree verifies via live POST /v1/inspect that an endpoint is free before invoking POST /v1/run.
func (c *Client) RunFree(ctx context.Context, provider, endpoint string, input json.RawMessage) (json.RawMessage, error) {
	inspectRaw, err := c.Inspect(ctx, provider, endpoint)
	if err != nil {
		return nil, fmt.Errorf("校验端点免费资格失败（未发出执行请求）：%w", err)
	}
	if ok, reason := IsFreeInspect(inspectRaw); !ok {
		return nil, fmt.Errorf("拒绝执行 %s %s：%s；当前版本仅开放免费层（$0 / free 标签端点），不消耗余额", provider, endpoint, reason)
	}
	return c.RunTrustedFree(ctx, provider, endpoint, input)
}

// RunTrustedFree executes an endpoint already known to be free with maxCost=0,
// automatically polling GET /v1/runs/{runId} when Monid responds with HTTP 202.
func (c *Client) RunTrustedFree(ctx context.Context, provider, endpoint string, input json.RawMessage) (json.RawMessage, error) {
	zero := 0.0
	req := map[string]any{
		"provider": provider,
		"endpoint": endpoint,
		"maxCost":  zero,
	}
	if len(bytes.TrimSpace(input)) > 0 {
		req["input"] = input
	}
	body, status, err := c.doJSON(ctx, http.MethodPost, "/v1/run", req)
	if err != nil {
		return nil, err
	}
	if status == http.StatusAccepted {
		return c.pollRun(ctx, body)
	}
	if err := checkTerminalRunError(body); err != nil {
		return nil, err
	}
	return body, nil
}

func (c *Client) pollRun(ctx context.Context, initial json.RawMessage) (json.RawMessage, error) {
	var accepted struct {
		RunID  string `json:"runId"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(initial, &accepted); err != nil || strings.TrimSpace(accepted.RunID) == "" {
		return nil, fmt.Errorf("异步运行返回 HTTP 202 但缺少 runId：%s", strings.TrimSpace(string(initial)))
	}
	if isTerminalStatus(accepted.Status) {
		if err := checkTerminalRunError(initial); err != nil {
			return nil, err
		}
		return initial, nil
	}

	deadline := c.now().Add(c.timeout)
	pollPath := "/v1/runs/" + url.PathEscape(accepted.RunID)
	for {
		if !c.now().Before(deadline) {
			return nil, fmt.Errorf("异步运行轮询超时（runId=%s，超过 %s）", accepted.RunID, c.timeout)
		}
		c.sleep(defaultPollInterval)
		body, _, err := c.doJSON(ctx, http.MethodGet, pollPath, nil)
		if err != nil {
			return nil, fmt.Errorf("轮询异步运行 %s 失败：%w", accepted.RunID, err)
		}
		var state struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(body, &state); err != nil {
			return nil, fmt.Errorf("解析异步运行 %s 状态失败：%w", accepted.RunID, err)
		}
		if isTerminalStatus(state.Status) {
			if err := checkTerminalRunError(body); err != nil {
				return nil, err
			}
			return body, nil
		}
	}
}

func isTerminalStatus(status string) bool {
	switch status {
	case "COMPLETED", "FAILED", "BLOCKED", "STOPPED", "TIMED_OUT":
		return true
	default:
		return false
	}
}

func checkTerminalRunError(raw []byte) error {
	var state struct {
		RunID  string `json:"runId"`
		Status string `json:"status"`
		Reason string `json:"reason"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil
	}
	switch state.Status {
	case "FAILED", "BLOCKED", "TIMED_OUT":
		detail := strings.TrimSpace(state.Reason)
		if detail == "" {
			detail = strings.TrimSpace(state.Error)
		}
		if detail != "" {
			return fmt.Errorf("Monid 运行终止（status=%s，runId=%s）：%s", state.Status, state.RunID, detail)
		}
		return fmt.Errorf("Monid 运行终止（status=%s，runId=%s）", state.Status, state.RunID)
	default:
		return nil
	}
}

func isRetryableStatus(status int) bool {
	return status == http.StatusBadGateway ||
		status == http.StatusServiceUnavailable ||
		status == http.StatusGatewayTimeout
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any) (json.RawMessage, int, error) {
	var payload []byte
	if reqBody != nil {
		var err error
		payload, err = json.Marshal(reqBody)
		if err != nil {
			return nil, 0, fmt.Errorf("编码请求失败：%w", err)
		}
	}

	var lastErr error
	var lastStatus int
	for attempt := 0; attempt <= len(retryBackoffs); attempt++ {
		if attempt > 0 {
			c.sleep(retryBackoffs[attempt-1])
		}
		raw, status, retryable, err := c.doOnce(ctx, method, path, payload)
		if err == nil {
			return raw, status, nil
		}
		lastErr = err
		lastStatus = status
		if !retryable || ctx.Err() != nil {
			break
		}
	}
	return nil, lastStatus, lastErr
}

func (c *Client) doOnce(ctx context.Context, method, path string, payload []byte) (json.RawMessage, int, bool, error) {
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var bodyReader io.Reader
	if payload != nil {
		bodyReader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(reqCtx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, 0, false, fmt.Errorf("构造请求失败：%w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, true, fmt.Errorf("请求 Monid 失败：%w", err)
	}
	defer resp.Body.Close()

	raw, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return nil, resp.StatusCode, true, fmt.Errorf("读取 Monid 响应失败：%w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, isRetryableStatus(resp.StatusCode), formatAPIError(resp.StatusCode, resp.Header, raw)
	}
	return json.RawMessage(raw), resp.StatusCode, false, nil
}

func formatAPIError(status int, header http.Header, raw []byte) error {
	var apiErr struct {
		Code      string `json:"code"`
		ErrorCode string `json:"errorCode"`
		Message   string `json:"message"`
		Error     string `json:"error"`
	}
	_ = json.Unmarshal(raw, &apiErr)

	detail := strings.TrimSpace(apiErr.Message)
	if detail == "" {
		detail = strings.TrimSpace(apiErr.Error)
	}
	if detail == "" {
		detail = strings.TrimSpace(string(raw))
	}
	code := apiErr.ErrorCode
	if code == "" {
		code = apiErr.Code
	}
	if status == http.StatusTooManyRequests {
		retryAfter := strings.TrimSpace(header.Get("Retry-After"))
		hint := "Monid 免费额度限流（HTTP 429，免费层限额 50 次/小时、200 次/天）"
		if retryAfter != "" {
			hint += fmt.Sprintf("，请 %s 秒后重试", retryAfter)
		}
		if detail != "" {
			hint += "：" + detail
		}
		return fmt.Errorf("%s", hint)
	}
	if code != "" && detail != "" {
		return fmt.Errorf("Monid API 错误（HTTP %d，%s）：%s", status, code, detail)
	}
	if detail != "" {
		return fmt.Errorf("Monid API 错误（HTTP %d）：%s", status, detail)
	}
	return fmt.Errorf("Monid API 错误（HTTP %d）", status)
}
