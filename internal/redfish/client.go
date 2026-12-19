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
	"net/http/cookiejar"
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
	Method          string            `json:"method"`
	URL             string            `json:"url"`
	FinalURL        string            `json:"finalUrl,omitempty"`
	RequestHeaders  map[string]string `json:"requestHeaders"`
	RequestBody     string            `json:"requestBody,omitempty"`
	StatusCode      int               `json:"statusCode"`
	Status          string            `json:"status"`
	ResponseHeaders map[string]string `json:"responseHeaders"`
	ResponseBody    string            `json:"responseBody"`
	DurationMs      int64             `json:"durationMs"`
	Error           string            `json:"error,omitempty"`
	Warning         string            `json:"warning,omitempty"`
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

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, nil, fmt.Errorf("cookie jar: %w", err)
	}
	c := &Client{
		base: base,
		http: &http.Client{
			Timeout: opt.Timeout,
			Jar:     jar, // Session login often sets cookies required by Systems/Chassis
			Transport: &http.Transport{
				TLSClientConfig: bmcTLSConfig(opt.InsecureSkipVerify),
			},
		},
		username:           opt.Username,
		password:           opt.Password,
		auth:               opt.Auth,
		insecureSkipVerify: opt.InsecureSkipVerify,
	}

	if opt.Auth == AuthSession {
		if err := c.createSession(ctx); err != nil {
			// SessionService missing/disabled → fall back to Basic (same TLS stack).
			if isSessionServiceUnavailable(err) {
				c.auth = AuthBasic
				c.sessionToken = ""
				c.sessionLocation = ""
			} else if isTLSHandshakeError(err) {
				return nil, nil, fmt.Errorf("%w\n提示：BMC TLS 握手失败常见于过旧固件套件；已启用兼容模式。请确认已勾选「忽略 TLS 证书错误」，或改用 Basic 再试", err)
			} else {
				return nil, nil, err
			}
		}
	}

	root, err := c.GetRoot(ctx)
	// Inspur and similar OEMs often ignore HTTP Basic on /redfish/v1/ (return a
	// public stub) but accept SessionService login with the same credentials.
	if err != nil && c.auth == AuthBasic && isAuthFailure(err) {
		if sessErr := c.createSession(ctx); sessErr == nil {
			c.auth = AuthSession
			root, err = c.GetRoot(ctx)
		} else {
			err = fmt.Errorf("%w；改用 Session 也失败: %v", err, sessErr)
		}
	}
	if err != nil {
		_ = c.Close(ctx)
		if isTLSHandshakeError(err) {
			err = fmt.Errorf("%w\n提示：请勾选「忽略 TLS 证书错误」；若仍失败，BMC 可能只支持更旧的 TLS/密码套件", err)
		}
		return nil, nil, err
	}
	return c, root, nil
}

// bmcTLSConfig loosens Go defaults for old BMC stacks (RSA key exchange, CBC, TLS1.0/1.1).
func bmcTLSConfig(insecureSkipVerify bool) *tls.Config {
	return &tls.Config{
		InsecureSkipVerify: insecureSkipVerify, //nolint:gosec // BMC labs often use self-signed certs
		MinVersion:         tls.VersionTLS10,
		// Prefer classical curves first — some BMC TLS stacks mishandle X25519.
		CurvePreferences: []tls.CurveID{
			tls.CurveP256,
			tls.CurveP384,
			tls.CurveP521,
			tls.X25519,
		},
		CipherSuites: []uint16{
			tls.TLS_AES_128_GCM_SHA256,
			tls.TLS_AES_256_GCM_SHA384,
			tls.TLS_CHACHA20_POLY1305_SHA256,
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
			tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA,
			tls.TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA,
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_CBC_SHA,
			tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA256,
			// Legacy RSA key-exchange suites still common on BMC OpenSSL.
			tls.TLS_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_RSA_WITH_AES_128_CBC_SHA,
			tls.TLS_RSA_WITH_AES_256_CBC_SHA,
			tls.TLS_RSA_WITH_AES_128_CBC_SHA256,
		},
	}
}

func isTLSHandshakeError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "handshake failure") ||
		strings.Contains(msg, "tls: protocol") ||
		strings.Contains(msg, "tls: no cipher") ||
		strings.Contains(msg, "certificate") ||
		strings.Contains(msg, "x509:")
}

func isSessionServiceUnavailable(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "404") ||
		strings.Contains(msg, "405") ||
		strings.Contains(msg, "501") ||
		strings.Contains(msg, "not found") ||
		strings.Contains(msg, "not implemented")
}

// Auth returns the effective authentication mode after Connect.
func (c *Client) Auth() AuthMode {
	return c.auth
}

func isAuthFailure(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "unauthenticated stub") ||
		strings.Contains(msg, "占位") ||
		strings.Contains(msg, "认证未生效")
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

// GetRoot fetches the Redfish service root.
// Some OEM BMCs (e.g. Inspur) return HTTP 500 for /redfish/v1 without a trailing slash.
func (c *Client) GetRoot(ctx context.Context) (*RootInfo, error) {
	var lastErr error
	var sawStub bool
	for _, p := range []string{"/redfish/v1/", "/redfish/v1"} {
		ex, err := c.Do(ctx, http.MethodGet, p, nil, nil)
		if err != nil {
			lastErr = err
			continue
		}
		if ex.StatusCode < 200 || ex.StatusCode >= 300 {
			// Prefer an earlier auth-stub diagnosis over a misleading 500 on the no-slash path.
			if !sawStub {
				lastErr = fmt.Errorf("redfish root %s returned %s", p, ex.Status)
			}
			continue
		}
		if IsAuthStubBody(ex.ResponseBody) {
			sawStub = true
			lastErr = fmt.Errorf("认证未生效：BMC 返回占位 JSON {\"v1\":\"/redfish/v1/\"}。账号密码不对，或此机型需改用 Session")
			continue
		}
		var raw map[string]any
		if err := json.Unmarshal([]byte(ex.ResponseBody), &raw); err != nil {
			lastErr = fmt.Errorf("decode redfish root: %w", err)
			continue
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
		// Real service roots expose links or RedfishVersion; reject empty junk.
		if info.RedfishVersion == "" && info.UUID == "" && info.Name == "" && !hasODataID(raw) {
			lastErr = fmt.Errorf("redfish root %s: unexpected body", p)
			continue
		}
		return info, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("redfish root unavailable")
}

func hasODataID(raw map[string]any) bool {
	_, ok := raw["@odata.id"]
	return ok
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

	// GET/HEAD/DELETE must not carry a body — some BMCs return a bogus stub if they do.
	sendBody := len(body) > 0 && method != http.MethodGet && method != http.MethodHead && method != http.MethodDelete
	var reader io.Reader
	reqBody := ""
	if sendBody {
		reader = bytes.NewReader(body)
		reqBody = string(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, full, reader)
	if err != nil {
		return nil, err
	}

	reqHeaders := map[string]string{}
	c.applyAuth(req)
	if sendBody && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	// Required by many OEM BMCs (Inspur/H3C/etc.); without it some paths return a stub.
	if req.Header.Get("OData-Version") == "" {
		req.Header.Set("OData-Version", "4.0")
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

	if resp.Request != nil && resp.Request.URL != nil {
		ex.FinalURL = resp.Request.URL.String()
	}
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
	if IsAuthStubBody(ex.ResponseBody) {
		ex.Warning = "响应像未鉴权占位（仅含 v1 入口）。请确认 Session 仍有效，或断开后用 Session 重连"
	}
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
		// Prefer token + cookies from login. Sending Basic together can make some
		// OEM endpoints (Systems/Chassis) fall back to the public stub.
	default:
		c.setBasicAuth(req)
	}
}

func (c *Client) setBasicAuth(req *http.Request) {
	if c.username == "" && c.password == "" {
		return
	}
	token := base64.StdEncoding.EncodeToString([]byte(c.username + ":" + c.password))
	req.Header.Set("Authorization", "Basic "+token)
}

// IsAuthStubBody reports the common unauthenticated gateway stub seen on some BMCs:
// { "v1": "/redfish/v1/" }
func IsAuthStubBody(body string) bool {
	body = strings.TrimSpace(body)
	if body == "" {
		return false
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		return false
	}
	if len(raw) != 1 {
		return false
	}
	v, ok := raw["v1"].(string)
	if !ok {
		return false
	}
	return strings.Contains(v, "/redfish/v1")
}

func (c *Client) createSession(ctx context.Context) error {
	payload, _ := json.Marshal(map[string]string{
		"UserName": c.username,
		"Password": c.password,
	})
	var lastErr error
	for _, sp := range []string{
		"/redfish/v1/SessionService/Sessions",
		"/redfish/v1/SessionService/Sessions/",
	} {
		full, err := c.resolve(sp)
		if err != nil {
			lastErr = err
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, full, bytes.NewReader(payload))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("OData-Version", "4.0")
		// Some BMCs require basic on session create; others accept body only.
		c.setBasicAuth(req)
		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("create session: %w", err)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("create session failed: %s: %s", resp.Status, truncate(string(body), 512))
			continue
		}
		c.sessionToken = resp.Header.Get("X-Auth-Token")
		c.sessionLocation = resp.Header.Get("Location")
		if c.sessionToken == "" {
			// Some stacks only set a cookie; keep going if jar received one.
			if c.http.Jar == nil || len(c.http.Jar.Cookies(c.base)) == 0 {
				lastErr = fmt.Errorf("create session: missing X-Auth-Token")
				continue
			}
		}
		return nil
	}
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("create session failed")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
