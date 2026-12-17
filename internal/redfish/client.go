package redfish

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AuthMode selects how credentials are applied.
type AuthMode string

const (
	AuthBasic   AuthMode = "basic"
	AuthSession AuthMode = "session"
)

// ConnectOptions are used to open a BMC Redfish endpoint.
type ConnectOptions struct {
	BaseURL            string
	Username           string
	Password           string
	InsecureSkipVerify bool
	Timeout            time.Duration
	Auth               AuthMode
}

// Client talks to a single Redfish service.
type Client struct {
	base               *url.URL
	http               *http.Client
	username           string
	password           string
	auth               AuthMode
	sessionToken       string
	sessionLocation    string
	insecureSkipVerify bool
}

// Exchange is a debug-friendly request/response capture.
type Exchange struct {
	Method         string            `json:"method"`
	URL            string            `json:"url"`
	RequestHeaders map[string]string `json:"requestHeaders"`
	RequestBody    string            `json:"requestBody,omitempty"`
	StatusCode     int               `json:"statusCode"`
	Status         string            `json:"status"`
	ResponseHeaders map[string]string `json:"responseHeaders"`
	ResponseBody   string            `json:"responseBody"`
	DurationMs     int64             `json:"durationMs"`
	Error          string            `json:"error,omitempty"`
}

// RootInfo is a trimmed view of /redfish/v1.
type RootInfo struct {
	RedfishVersion string `json:"redfishVersion,omitempty"`
	UUID           string `json:"uuid,omitempty"`
	Name           string `json:"name,omitempty"`
	Product        string `json:"product,omitempty"`
	Vendor         string `json:"vendor,omitempty"`
	Raw            any    `json:"raw,omitempty"`
}

// Connect validates BaseURL and optionally establishes a Redfish session.
func Connect(ctx context.Context, opt ConnectOptions) (*Client, *RootInfo, error) {
	if opt.Timeout <= 0 {
		opt.Timeout = 30 * time.Second
	}
	if opt.Auth == "" {
		opt.Auth = AuthBasic
	}
	base, err := normalizeBaseURL(opt.BaseURL)
	if err != nil {
		return nil, nil, err
	}

	c := &Client{
		base: base,
		http: &http.Client{
			Timeout: opt.Timeout,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: opt.InsecureSkipVerify}, //nolint:gosec // BMC labs often use self-signed certs
			},
		},
		username:           opt.Username,
		password:           opt.Password,
		auth:               opt.Auth,
		insecureSkipVerify: opt.InsecureSkipVerify,
	}

	if opt.Auth == AuthSession {
		if err := c.createSession(ctx); err != nil {
			return nil, nil, err
		}
	}

	root, err := c.GetRoot(ctx)
	if err != nil {
		_ = c.Close(ctx)
		return nil, nil, err
	}
	return c, root, nil
}

func normalizeBaseURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("base URL is required")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("base URL scheme must be http or https")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u, nil
}

// BaseURL returns the normalized BMC base URL.
func (c *Client) BaseURL() string {
	return c.base.String()
}

// Close deletes a Redfish session when using session auth.
func (c *Client) Close(ctx context.Context) error {
	if c.auth != AuthSession || c.sessionLocation == "" {
		return nil
	}
	loc := c.sessionLocation
	if strings.HasPrefix(loc, "/") {
		loc = c.base.Scheme + "://" + c.base.Host + loc
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, loc, nil)
	if err != nil {
		return err
	}
	if c.sessionToken != "" {
		req.Header.Set("X-Auth-Token", c.sessionToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	c.sessionToken = ""
	c.sessionLocation = ""
	return nil
}

// GetRoot fetches /redfish/v1.
func (c *Client) GetRoot(ctx context.Context) (*RootInfo, error) {
	ex, err := c.Do(ctx, http.MethodGet, "/redfish/v1", nil, nil)
	if err != nil {
		return nil, err
	}
	if ex.StatusCode < 200 || ex.StatusCode >= 300 {
		return nil, fmt.Errorf("redfish root returned %s", ex.Status)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(ex.ResponseBody), &raw); err != nil {
		return nil, fmt.Errorf("decode redfish root: %w", err)
	}
	info := &RootInfo{Raw: raw}
	if v, ok := raw["RedfishVersion"].(string); ok {
		info.RedfishVersion = v
	}
	if v, ok := raw["UUID"].(string); ok {
		info.UUID = v
	}
	if v, ok := raw["Name"].(string); ok {
		info.Name = v
	}
	if v, ok := raw["Product"].(string); ok {
		info.Product = v
	}
	if v, ok := raw["Vendor"].(string); ok {
		info.Vendor = v
	}
	return info, nil
}

// RequestOptions control a single debug call.
type RequestOptions struct {
	Method  string
	Path    string
	Headers map[string]string
	Body    string
}

// Do executes an arbitrary Redfish HTTP call and returns a full exchange.
func (c *Client) Do(ctx context.Context, method, path string, headers map[string]string, body []byte) (*Exchange, error) {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = http.MethodGet
	}
	full, err := c.resolve(path)
	if err != nil {
		return nil, err
	}

	var reader io.Reader
	reqBody := ""
	if body != nil {
		reader = bytes.NewReader(body)
		reqBody = string(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, full, reader)
	if err != nil {
		return nil, err
	}

	reqHeaders := map[string]string{}
	c.applyAuth(req)
	if len(body) > 0 && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for k, vals := range req.Header {
		reqHeaders[k] = strings.Join(vals, ", ")
	}

	start := time.Now()
	resp, err := c.http.Do(req)
	ex := &Exchange{
		Method:          method,
		URL:             full,
		RequestHeaders:  reqHeaders,
		RequestBody:     reqBody,
		DurationMs:      time.Since(start).Milliseconds(),
		ResponseHeaders: map[string]string{},
	}
	if err != nil {
		ex.Error = err.Error()
		return ex, err
	}
	defer resp.Body.Close()

	ex.StatusCode = resp.StatusCode
	ex.Status = resp.Status
	for k, vals := range resp.Header {
		ex.ResponseHeaders[k] = strings.Join(vals, ", ")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		ex.Error = err.Error()
		return ex, err
	}
	ex.ResponseBody = string(b)
	return ex, nil
}

// DoRequest is a convenience wrapper around Do for API handlers.
func (c *Client) DoRequest(ctx context.Context, opt RequestOptions) (*Exchange, error) {
	var body []byte
	if opt.Body != "" {
		body = []byte(opt.Body)
	}
	return c.Do(ctx, opt.Method, opt.Path, opt.Headers, body)
}

func (c *Client) resolve(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = "/redfish/v1"
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		u, err := url.Parse(path)
		if err != nil {
			return "", err
		}
		return u.String(), nil
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	ref, err := url.Parse(path)
	if err != nil {
		return "", err
	}
	return c.base.ResolveReference(ref).String(), nil
}

func (c *Client) applyAuth(req *http.Request) {
	switch c.auth {
	case AuthSession:
		if c.sessionToken != "" {
			req.Header.Set("X-Auth-Token", c.sessionToken)
		}
	default:
		if c.username != "" || c.password != "" {
			token := base64.StdEncoding.EncodeToString([]byte(c.username + ":" + c.password))
			req.Header.Set("Authorization", "Basic "+token)
		}
	}
}

func (c *Client) createSession(ctx context.Context) error {
	payload, _ := json.Marshal(map[string]string{
		"UserName": c.username,
		"Password": c.password,
	})
	// Session create itself uses no prior token; send JSON body only.
	full, err := c.resolve("/redfish/v1/SessionService/Sessions")
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, full, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// Some BMCs require basic on session create; others accept body only.
	if c.username != "" || c.password != "" {
		token := base64.StdEncoding.EncodeToString([]byte(c.username + ":" + c.password))
		req.Header.Set("Authorization", "Basic "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("create session failed: %s: %s", resp.Status, truncate(string(body), 512))
	}
	c.sessionToken = resp.Header.Get("X-Auth-Token")
	c.sessionLocation = resp.Header.Get("Location")
	if c.sessionToken == "" {
		return fmt.Errorf("create session: missing X-Auth-Token")
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
