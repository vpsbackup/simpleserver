package main

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

// LLMProxyConfig is an OpenAI-compatible gateway that swaps the caller's key
// for a real upstream key. It is disabled unless enabled is true.
//
// Upstream is the base URL of the real API, without /v1. Put any provider
// path segment in it: for OpenCode Go use
// https://opencode.ai/inference/go/openai, and the proxy appends
// /v1/chat/completions or /v1/responses.
type LLMProxyConfig struct {
	Enabled       bool              `json:"enabled"`
	Upstream      string            `json:"upstream"`
	UpstreamKey   string            `json:"upstream_key"`
	ClientKeys    []string          `json:"client_keys"`
	AllowedModels []string          `json:"allowed_models"`
	UserAgent     string            `json:"user_agent"`
	ExtraHeaders  map[string]string `json:"extra_headers"`
	TimeoutS      int               `json:"timeout_s"`
}

func defaultLLMProxyConfig() LLMProxyConfig {
	return LLMProxyConfig{
		Enabled:       false,
		UserAgent:     "simpleserver-llmproxy/1.0",
		AllowedModels: []string{"deepseek-v4.1-flash"},
		TimeoutS:      600,
	}
}

const (
	LLMChatPath      = "/v1/chat/completions"
	LLMResponsesPath = "/v1/responses"
	LLMModelsPath    = "/v1/models"
	// llmMaxBodyBytes caps the JSON request body we buffer to validate model.
	llmMaxBodyBytes = 64 << 20
)

func isLLMProxyPath(path string) bool {
	switch path {
	case LLMChatPath, LLMResponsesPath, LLMModelsPath:
		return true
	default:
		return false
	}
}

// LLMProxy handles /v1/chat/completions, /v1/responses and /v1/models.
// It authenticates the caller with a local key, then forwards the request to
// the configured upstream with the real upstream key.
func LLMProxy(w http.ResponseWriter, r *http.Request) {
	cfg := Cfg.LLMProxy
	if !cfg.Enabled {
		http.NotFound(w, r)
		return
	}

	start := time.Now()
	sw := &llmStatusWriter{ResponseWriter: w}
	w = sw

	var (
		model          string
		stream         bool
		reqBytes       int
		upstreamHost   string
		upstreamStatus int
		rejectReason   string
	)
	defer func() {
		status := sw.status
		if status == 0 {
			status = http.StatusOK
		}
		log.Printf("llmproxy: %s %s model=%q stream=%t req_bytes=%d status=%d dur_ms=%d upstream=%s upstream_status=%d req_id=%q conv=%q ip=%q err=%q",
			r.Method, r.URL.Path, model, stream, reqBytes, status,
			time.Since(start).Milliseconds(), upstreamHost, upstreamStatus,
			r.Header.Get("X-Request-Id"), r.Header.Get("X-Conversation-Id"),
			llmClientAddr(r), rejectReason)
	}()

	setCORS(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if !llmProxyAuthorized(r) {
		rejectReason = "invalid_key"
		writeLLMError(w, http.StatusUnauthorized, "invalid or missing API key", "authentication_error", "invalid_api_key")
		return
	}

	switch r.URL.Path {
	case LLMModelsPath:
		if r.Method != http.MethodGet {
			rejectReason = "method_not_allowed"
			writeLLMError(w, http.StatusMethodNotAllowed, "method not allowed", "invalid_request_error", "method_not_allowed")
			return
		}
		llmProxyServeModels(w)
		return
	case LLMChatPath, LLMResponsesPath:
		if r.Method != http.MethodPost {
			rejectReason = "method_not_allowed"
			writeLLMError(w, http.StatusMethodNotAllowed, "method not allowed", "invalid_request_error", "method_not_allowed")
			return
		}
	default:
		http.NotFound(w, r)
		return
	}

	body, err := llmProxyReadBody(r)
	if err != nil {
		rejectReason = "bad_body"
		writeLLMError(w, http.StatusBadRequest, err.Error(), "invalid_request_error", "invalid_body")
		return
	}
	reqBytes = len(body)
	if model, stream, err = llmProxyValidateModel(body); err != nil {
		rejectReason = "model_not_allowed"
		writeLLMError(w, http.StatusBadRequest, err.Error(), "invalid_request_error", "model_not_allowed")
		return
	}

	up, err := llmProxyUpstreamURL(cfg, r.URL.Path)
	if err != nil {
		rejectReason = "upstream_misconfigured"
		log.Printf("llmproxy upstream config error: %v", err)
		writeLLMError(w, http.StatusInternalServerError, "upstream misconfigured", "server_error", "upstream_misconfigured")
		return
	}
	upstreamHost = up.Host

	// Replace the body we consumed during model validation.
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	r.TransferEncoding = nil
	r.Header.Del("Content-Length")

	proxy := &httputil.ReverseProxy{
		Transport: llmProxyGetTransport(),
		// -1 flushes every write, so SSE tokens reach the client immediately.
		FlushInterval: -1,
		ModifyResponse: func(resp *http.Response) error {
			upstreamStatus = resp.StatusCode
			return nil
		},
		Director: func(req *http.Request) {
			req.URL.Scheme = up.Scheme
			req.URL.Host = up.Host
			req.URL.Path = up.Path
			req.URL.RawPath = ""
			req.Host = up.Host

			// Never let the caller's credentials reach the upstream.
			req.Header.Del("Authorization")
			req.Header.Del("X-Api-Key")
			req.Header.Del("Api-Key")
			req.Header.Del("X-Goog-Api-Key")
			req.Header.Del("X-Site-Token")
			req.Header.Del("Cookie")

			req.Header.Set("Authorization", "Bearer "+cfg.UpstreamKey)

			if cfg.UserAgent != "" {
				req.Header.Set("User-Agent", cfg.UserAgent)
			}
			// Extra headers are defaults: keep a value the caller already sent,
			// so e.g. a client-supplied x-opencode-session wins over ours.
			for k, v := range cfg.ExtraHeaders {
				if req.Header.Get(k) == "" {
					req.Header.Set(k, v)
				}
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			rejectReason = "upstream_error"
			log.Printf("llmproxy upstream error: %v", err)
			writeLLMError(w, http.StatusBadGateway, "upstream error", "upstream_error", "bad_gateway")
		},
	}
	proxy.ServeHTTP(w, r)
}

// llmStatusWriter captures the response status for the request log.
type llmStatusWriter struct {
	http.ResponseWriter
	status int
}

func (w *llmStatusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *llmStatusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *llmStatusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *llmStatusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func llmClientAddr(r *http.Request) string {
	if ip := r.Header.Get("X-Real-Ip"); ip != "" {
		return ip
	}
	return r.RemoteAddr
}

func llmProxyAuthorized(r *http.Request) bool {
	keys := Cfg.LLMProxy.ClientKeys
	if len(keys) == 0 {
		return false
	}
	got := llmProxyRequestKey(r)
	if got == "" {
		return false
	}
	ok := false
	for _, k := range keys {
		if k != "" && subtle.ConstantTimeCompare([]byte(got), []byte(k)) == 1 {
			ok = true
		}
	}
	return ok
}

func llmProxyRequestKey(r *http.Request) string {
	if h := strings.TrimSpace(r.Header.Get("Authorization")); h != "" {
		if len(h) >= 7 && strings.EqualFold(h[:7], "Bearer ") {
			return strings.TrimSpace(h[7:])
		}
		return h
	}
	return strings.TrimSpace(r.Header.Get("X-Api-Key"))
}

func llmProxyReadBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, errors.New("empty request body")
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, llmMaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read request body: %w", err)
	}
	if len(b) > llmMaxBodyBytes {
		return nil, fmt.Errorf("request body too large (max %d bytes)", llmMaxBodyBytes)
	}
	return b, nil
}

func llmProxyValidateModel(body []byte) (string, bool, error) {
	if len(body) == 0 {
		return "", false, errors.New("empty request body")
	}
	var probe struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return "", false, errors.New("request body is not valid JSON")
	}
	if probe.Model == "" {
		return "", probe.Stream, errors.New("missing model")
	}
	if !llmProxyModelAllowed(probe.Model) {
		return probe.Model, probe.Stream, fmt.Errorf("model %q is not allowed; allowed: %s", probe.Model, strings.Join(Cfg.LLMProxy.AllowedModels, ", "))
	}
	return probe.Model, probe.Stream, nil
}

func llmProxyModelAllowed(model string) bool {
	for _, m := range Cfg.LLMProxy.AllowedModels {
		if model == m {
			return true
		}
	}
	return false
}

func llmProxyUpstreamURL(cfg LLMProxyConfig, path string) (*url.URL, error) {
	base, err := url.Parse(strings.TrimSpace(cfg.Upstream))
	if err != nil {
		return nil, err
	}
	if base.Scheme == "" || base.Host == "" {
		return nil, errors.New("invalid upstream URL")
	}
	u := *base
	u.Path = strings.TrimSuffix(base.Path, "/") + path
	u.RawPath = ""
	u.RawQuery = ""
	return &u, nil
}

func llmProxyServeModels(w http.ResponseWriter) {
	type modelObj struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Created int64  `json:"created"`
		OwnedBy string `json:"owned_by"`
	}
	data := make([]modelObj, 0, len(Cfg.LLMProxy.AllowedModels))
	for _, m := range Cfg.LLMProxy.AllowedModels {
		data = append(data, modelObj{ID: m, Object: "model", OwnedBy: "simpleserver"})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
}

func writeLLMError(w http.ResponseWriter, status int, message, typ, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"message": message,
			"type":    typ,
			"code":    code,
		},
	})
}

var (
	llmProxyTransport     http.RoundTripper
	llmProxyTransportOnce sync.Once
)

func llmProxyGetTransport() http.RoundTripper {
	if llmProxyTransport != nil {
		return llmProxyTransport
	}
	llmProxyTransportOnce.Do(func() {
		timeout := time.Duration(Cfg.LLMProxy.TimeoutS) * time.Second
		if timeout <= 0 {
			timeout = 10 * time.Minute
		}
		llmProxyTransport = &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: timeout,
			ExpectContinueTimeout: time.Second,
			IdleConnTimeout:       90 * time.Second,
			MaxIdleConns:          32,
			MaxIdleConnsPerHost:   16,
			ForceAttemptHTTP2:     true,
			// Keep SSE streams uncompressed end to end.
			DisableCompression: true,
		}
	})
	return llmProxyTransport
}

func validateLLMProxyConfig(c LLMProxyConfig) error {
	u, err := url.Parse(strings.TrimSpace(c.Upstream))
	if err != nil || u.Host == "" {
		return errors.New("llm_proxy.upstream must be a valid URL")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return errors.New("llm_proxy.upstream must use https")
	}
	if strings.TrimSpace(c.UpstreamKey) == "" {
		return errors.New("llm_proxy.upstream_key is required")
	}
	if len(c.ClientKeys) == 0 {
		return errors.New("llm_proxy.client_keys must not be empty")
	}
	for _, k := range c.ClientKeys {
		if strings.TrimSpace(k) == "" {
			return errors.New("llm_proxy.client_keys contains an empty key")
		}
	}
	if len(c.AllowedModels) == 0 {
		return errors.New("llm_proxy.allowed_models must not be empty")
	}
	if c.TimeoutS <= 0 {
		return errors.New("llm_proxy.timeout_s must be > 0")
	}
	for k := range c.ExtraHeaders {
		if strings.ContainsAny(k, " \t\r\n") {
			return fmt.Errorf("llm_proxy.extra_headers has invalid name %q", k)
		}
	}
	return nil
}
