package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func withLLMProxy(t *testing.T, cfg LLMProxyConfig) {
	t.Helper()
	oldCfg := Cfg
	oldTransport := llmProxyTransport

	Cfg.LLMProxy = cfg
	Cfg.LLMProxy.Enabled = true
	llmProxyTransport = http.DefaultTransport

	t.Cleanup(func() {
		Cfg = oldCfg
		llmProxyTransport = oldTransport
	})
}

type capturedUpstream struct {
	path    string
	auth    string
	apiKey  string
	session string
	ua      string
	extra   string
	body    []byte
	hits    atomic.Int32
}

func newCapturedUpstream(t *testing.T) (*httptest.Server, *capturedUpstream) {
	t.Helper()
	cap := &capturedUpstream{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.hits.Add(1)
		cap.path = r.URL.Path
		cap.auth = r.Header.Get("Authorization")
		cap.apiKey = r.Header.Get("X-Api-Key")
		cap.session = r.Header.Get("x-opencode-session")
		cap.ua = r.Header.Get("User-Agent")
		cap.extra = r.Header.Get("X-Extra")
		cap.body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(srv.Close)
	return srv, cap
}

func TestLLMProxyForwardsWithUpstreamKey(t *testing.T) {
	upstream, cap := newCapturedUpstream(t)
	withLLMProxy(t, LLMProxyConfig{
		Upstream:      upstream.URL + "/openai",
		UpstreamKey:   "real-upstream-key",
		ClientKeys:    []string{"client-key"},
		AllowedModels: []string{"deepseek-v4.1-flash"},
		UserAgent:     "simpleserver-test/1.0",
		ExtraHeaders: map[string]string{
			"X-Extra":            "extra-value",
			"x-opencode-session": "ses_test",
		},
		TimeoutS: 30,
	})

	body := `{"model":"deepseek-v4.1-flash","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer client-key")
	req.Header.Set("X-Api-Key", "client-key")
	rr := httptest.NewRecorder()
	LLMProxy(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rr.Code, rr.Body.String())
	}
	if cap.path != "/openai/v1/chat/completions" {
		t.Fatalf("upstream path=%q", cap.path)
	}
	if cap.auth != "Bearer real-upstream-key" {
		t.Fatalf("upstream auth=%q", cap.auth)
	}
	if cap.apiKey != "" {
		t.Fatalf("caller api key leaked upstream: %q", cap.apiKey)
	}
	if cap.session != "ses_test" {
		t.Fatalf("session=%q", cap.session)
	}
	if cap.ua != "simpleserver-test/1.0" {
		t.Fatalf("ua=%q", cap.ua)
	}
	if cap.extra != "extra-value" {
		t.Fatalf("extra header=%q", cap.extra)
	}
	if string(cap.body) != body {
		t.Fatalf("body=%q", cap.body)
	}
}

func TestLLMProxyRejectsBadKey(t *testing.T) {
	upstream, cap := newCapturedUpstream(t)
	withLLMProxy(t, LLMProxyConfig{
		Upstream:      upstream.URL,
		UpstreamKey:   "real-upstream-key",
		ClientKeys:    []string{"client-key"},
		AllowedModels: []string{"deepseek-v4.1-flash"},
		TimeoutS:      30,
	})

	for _, auth := range []string{"", "Bearer wrong-key", "wrong-key"} {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"deepseek-v4.1-flash"}`))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rr := httptest.NewRecorder()
		LLMProxy(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("auth=%q status=%d", auth, rr.Code)
		}
		if !strings.Contains(rr.Body.String(), "invalid_api_key") {
			t.Fatalf("auth=%q body=%q", auth, rr.Body.String())
		}
	}
	if cap.hits.Load() != 0 {
		t.Fatalf("upstream should not be called, hits=%d", cap.hits.Load())
	}
}

func TestLLMProxyRejectsDisallowedModel(t *testing.T) {
	upstream, cap := newCapturedUpstream(t)
	withLLMProxy(t, LLMProxyConfig{
		Upstream:      upstream.URL,
		UpstreamKey:   "real-upstream-key",
		ClientKeys:    []string{"client-key"},
		AllowedModels: []string{"deepseek-v4.1-flash"},
		TimeoutS:      30,
	})

	cases := []string{
		`{"model":"gpt-4o"}`,
		`{"model":""}`,
		`{}`,
		`not-json`,
	}
	for _, body := range cases {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer client-key")
		rr := httptest.NewRecorder()
		LLMProxy(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("body=%q status=%d", body, rr.Code)
		}
	}
	if cap.hits.Load() != 0 {
		t.Fatalf("upstream should not be called, hits=%d", cap.hits.Load())
	}
}

func TestLLMProxyResponsesPath(t *testing.T) {
	upstream, cap := newCapturedUpstream(t)
	withLLMProxy(t, LLMProxyConfig{
		Upstream:      upstream.URL + "/openai",
		UpstreamKey:   "real-upstream-key",
		ClientKeys:    []string{"client-key"},
		AllowedModels: []string{"deepseek-v4.1-flash"},
		TimeoutS:      30,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"deepseek-v4.1-flash","input":"hi"}`))
	req.Header.Set("Authorization", "Bearer client-key")
	rr := httptest.NewRecorder()
	LLMProxy(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rr.Code, rr.Body.String())
	}
	if cap.path != "/openai/v1/responses" {
		t.Fatalf("path=%q", cap.path)
	}
}

func TestLLMProxyKeepsCallerSession(t *testing.T) {
	upstream, cap := newCapturedUpstream(t)
	withLLMProxy(t, LLMProxyConfig{
		Upstream:      upstream.URL,
		UpstreamKey:   "real-upstream-key",
		ClientKeys:    []string{"client-key"},
		AllowedModels: []string{"deepseek-v4.1-flash"},
		ExtraHeaders:  map[string]string{"x-opencode-session": "ses_default"},
		TimeoutS:      30,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"deepseek-v4.1-flash"}`))
	req.Header.Set("Authorization", "Bearer client-key")
	req.Header.Set("x-opencode-session", "ses_caller")
	rr := httptest.NewRecorder()
	LLMProxy(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rr.Code, rr.Body.String())
	}
	if cap.session != "ses_caller" {
		t.Fatalf("session=%q want caller value", cap.session)
	}
}

func TestLLMProxyModelsOnlyListsAllowed(t *testing.T) {
	upstream, cap := newCapturedUpstream(t)
	withLLMProxy(t, LLMProxyConfig{
		Upstream:      upstream.URL,
		UpstreamKey:   "real-upstream-key",
		ClientKeys:    []string{"client-key"},
		AllowedModels: []string{"deepseek-v4.1-flash"},
		TimeoutS:      30,
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	req.Header.Set("Authorization", "Bearer client-key")
	rr := httptest.NewRecorder()
	LLMProxy(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rr.Code, rr.Body.String())
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Data) != 1 || out.Data[0].ID != "deepseek-v4.1-flash" {
		t.Fatalf("models=%+v", out.Data)
	}
	if cap.hits.Load() != 0 {
		t.Fatalf("upstream should not be called for /v1/models, hits=%d", cap.hits.Load())
	}
}

func TestLLMProxyOptionsNoAuth(t *testing.T) {
	withLLMProxy(t, LLMProxyConfig{
		Upstream:      "https://upstream.example",
		UpstreamKey:   "real",
		ClientKeys:    []string{"client-key"},
		AllowedModels: []string{"deepseek-v4.1-flash"},
		TimeoutS:      30,
	})
	req := httptest.NewRequest(http.MethodOptions, "/v1/chat/completions", nil)
	rr := httptest.NewRecorder()
	LLMProxy(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestLLMProxyDisabledNotFound(t *testing.T) {
	old := Cfg
	Cfg.LLMProxy.Enabled = false
	t.Cleanup(func() { Cfg = old })
	rr := httptest.NewRecorder()
	LLMProxy(rr, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{}`)))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestValidateLLMProxyConfig(t *testing.T) {
	valid := LLMProxyConfig{
		Upstream:      "https://opencode.ai/inference/go",
		UpstreamKey:   "oc_sk_real",
		ClientKeys:    []string{"local-key"},
		AllowedModels: []string{"deepseek-v4.1-flash"},
		TimeoutS:      600,
	}
	if err := validateLLMProxyConfig(valid); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*LLMProxyConfig)
	}{
		{"http upstream", func(c *LLMProxyConfig) { c.Upstream = "http://opencode.ai/inference/go" }},
		{"empty upstream", func(c *LLMProxyConfig) { c.Upstream = "" }},
		{"missing upstream key", func(c *LLMProxyConfig) { c.UpstreamKey = "" }},
		{"missing client keys", func(c *LLMProxyConfig) { c.ClientKeys = nil }},
		{"empty client key", func(c *LLMProxyConfig) { c.ClientKeys = []string{" "} }},
		{"missing models", func(c *LLMProxyConfig) { c.AllowedModels = nil }},
		{"bad timeout", func(c *LLMProxyConfig) { c.TimeoutS = 0 }},
		{"bad extra header", func(c *LLMProxyConfig) { c.ExtraHeaders = map[string]string{"x y": "v"} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := valid
			c.ExtraHeaders = map[string]string{}
			tc.mutate(&c)
			if err := validateLLMProxyConfig(c); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestLLMProxyStreamsSSE(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "data: one\n\n")
		w.(http.Flusher).Flush()
		io.WriteString(w, "data: two\n\n")
		w.(http.Flusher).Flush()
	}))
	t.Cleanup(upstream.Close)

	withLLMProxy(t, LLMProxyConfig{
		Upstream:      upstream.URL,
		UpstreamKey:   "real-upstream-key",
		ClientKeys:    []string{"client-key"},
		AllowedModels: []string{"deepseek-v4.1-flash"},
		TimeoutS:      30,
	})

	req := httptest.NewRequest(http.MethodPost, LLMChatPath, strings.NewReader(`{"model":"deepseek-v4.1-flash","stream":true}`))
	req.Header.Set("Authorization", "Bearer client-key")
	rr := httptest.NewRecorder()
	LLMProxy(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, "data: one") || !strings.Contains(body, "data: two") {
		t.Fatalf("SSE body incomplete: %q", body)
	}
}

func TestInitMuxRegistersLLMProxy(t *testing.T) {
	upstream, cap := newCapturedUpstream(t)
	old := Cfg
	oldTransport := llmProxyTransport
	t.Cleanup(func() {
		Cfg = old
		initAuth(Cfg)
		llmProxyTransport = oldTransport
	})

	Cfg = defaultConfig()
	Cfg.StaticDir = "./public"
	Cfg.Msg = false
	Cfg.Tcping = false
	Cfg.EnableView = false
	Cfg.Tracer = false
	Cfg.AuthPassword = "site-password"
	Cfg.CookiePass = "cookie-secret"
	Cfg.LLMProxy = LLMProxyConfig{
		Enabled:       true,
		Upstream:      upstream.URL,
		UpstreamKey:   "real-upstream-key",
		ClientKeys:    []string{"client-key"},
		AllowedModels: []string{"deepseek-v4.1-flash"},
		TimeoutS:      30,
	}
	initAuth(Cfg)
	llmProxyTransport = http.DefaultTransport

	mux, err := InitMux()
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, LLMChatPath, strings.NewReader(`{"model":"deepseek-v4.1-flash"}`))
	req.Header.Set("Authorization", "Bearer client-key")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rr.Code, rr.Body.String())
	}
	if cap.hits.Load() != 1 {
		t.Fatalf("upstream hits=%d", cap.hits.Load())
	}
	if cap.auth != "Bearer real-upstream-key" {
		t.Fatalf("upstream auth=%q", cap.auth)
	}
}

func TestNeedsAuthBypassesLLMProxy(t *testing.T) {
	old := Cfg
	t.Cleanup(func() { Cfg = old; initAuth(Cfg) })

	Cfg.AuthPassword = "site-password"
	Cfg.CookiePass = "cookie-secret"
	Cfg.LLMProxy.Enabled = true
	initAuth(Cfg)

	for _, path := range []string{LLMChatPath, LLMResponsesPath, LLMModelsPath} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		if needsAuth(req) {
			t.Fatalf("%s should be handled by the LLM proxy, not site auth", path)
		}
	}
}
