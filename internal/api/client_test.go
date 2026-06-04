package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/scastillo/coord-cli/internal/config"
)

// newTestClient wires a Client at a mock server. Both the auth host and the
// API host point at the same test server (routing is by path), matching the
// real two-host split logically without two listeners.
func newTestClient(t *testing.T, h http.Handler) (*Client, *config.Config) {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	cfg := &config.Config{
		AuthBaseURL:  ts.URL,
		APIBaseURL:   ts.URL,
		TokenPath:    "/oauth/token",
		GuiaPath:     "/guias/cm-guias-ms/guia",
		ConsultaPath: "/guias/cm-guias-consultas-ms/guia",
		TokenFile:    filepath.Join(t.TempDir(), "token"),
		ClientID:     "cid",
		ClientSecret: "csecret",
	}
	return New(cfg), cfg
}

func TestFetchToken_Success(t *testing.T) {
	t.Parallel()
	var gotAuth, gotCT, gotQuery, gotBody string
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotCT = r.Header.Get("Content-Type")
		gotQuery = r.URL.RawQuery
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		json.NewEncoder(w).Encode(map[string]any{"access_token": "jwt-abc", "token_type": "Bearer", "expires_in": 3600})
	}))

	tr, err := c.FetchToken(context.Background())
	if err != nil {
		t.Fatalf("FetchToken err: %v", err)
	}
	if tr.AccessToken != "jwt-abc" {
		t.Errorf("access_token = %q", tr.AccessToken)
	}
	if !strings.HasPrefix(gotAuth, "Basic ") {
		t.Errorf("expected Basic auth, got %q", gotAuth)
	}
	if gotCT != "application/x-www-form-urlencoded" {
		t.Errorf("content-type = %q", gotCT)
	}
	if gotQuery != "grant_type=client_credentials" {
		t.Errorf("query = %q", gotQuery)
	}
	if !strings.Contains(gotBody, "grant_type=client_credentials") {
		t.Errorf("body = %q", gotBody)
	}
}

func TestFetchToken_Rejected(t *testing.T) {
	t.Parallel()
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte(`{"fault":{"faultstring":"Invalid credentials"}}`))
	}))
	_, err := c.FetchToken(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if code := err.(*APIError).Code; code != ErrCodeAuthFailed {
		t.Errorf("code = %q, want %q", code, ErrCodeAuthFailed)
	}
}

func TestFetchToken_NoCreds(t *testing.T) {
	t.Parallel()
	c := New(&config.Config{AuthBaseURL: "http://unused", TokenPath: "/oauth/token"})
	_, err := c.FetchToken(context.Background())
	if err == nil || err.(*APIError).Code != ErrCodeNotAuthenticated {
		t.Errorf("want not_authenticated, got %v", err)
	}
}

func TestCreateGuia_SendsBearerAndBody(t *testing.T) {
	t.Parallel()
	var gotAuth, gotPath string
	var gotBody map[string]any
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		json.NewDecoder(r.Body).Decode(&gotBody)
		json.NewEncoder(w).Encode(map[string]any{"numeroGuia": "780012345", "estado": "CREADA"})
	}))
	c.SetToken("preset-token") // skip the grant

	resp, err := c.CreateGuia(context.Background(), map[string]any{"nivelServicio": 1, "contenido": "X"})
	if err != nil {
		t.Fatalf("CreateGuia err: %v", err)
	}
	if gotAuth != "Bearer preset-token" {
		t.Errorf("auth header = %q", gotAuth)
	}
	if gotPath != "/guias/cm-guias-ms/guia" {
		t.Errorf("path = %q", gotPath)
	}
	if gotBody["contenido"] != "X" {
		t.Errorf("body not forwarded: %v", gotBody)
	}
	var out map[string]any
	json.Unmarshal(resp, &out)
	if out["numeroGuia"] != "780012345" {
		t.Errorf("response = %v", out)
	}
}

func TestCreateGuia_BackendError(t *testing.T) {
	t.Parallel()
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		w.Write([]byte(`{"error":"valoracion requerida"}`))
	}))
	c.SetToken("t")
	_, err := c.CreateGuia(context.Background(), map[string]any{})
	if err == nil {
		t.Fatal("expected error")
	}
	ae := err.(*APIError)
	if ae.Code != "http_400" || ae.Status != 400 {
		t.Errorf("code=%q status=%d, want http_400/400", ae.Code, ae.Status)
	}
	if !strings.Contains(ae.Message, "valoracion requerida") {
		t.Errorf("message lost backend detail: %q", ae.Message)
	}
}

// TestEnsureAuth_MintsAndCaches exercises the full headless flow: no token in
// memory or cache, but client_credentials present → mint at the token endpoint,
// then use the bearer on the API call, and persist the token to the cache file.
func TestEnsureAuth_MintsAndCaches(t *testing.T) {
	// No t.Parallel(): this test uses t.Setenv, which is incompatible with it.
	mux := http.NewServeMux()
	tokenHits := 0
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		tokenHits++
		json.NewEncoder(w).Encode(map[string]any{"access_token": "minted-jwt", "token_type": "Bearer", "expires_in": 3600})
	})
	var apiAuth string
	mux.HandleFunc("/guias/cm-guias-ms/guia", func(w http.ResponseWriter, r *http.Request) {
		apiAuth = r.Header.Get("Authorization")
		json.NewEncoder(w).Encode(map[string]any{"numeroGuia": "1"})
	})
	c, cfg := newTestClient(t, mux)
	t.Setenv("COORD_TOKEN", "") // ensure env override absent

	if _, err := c.CreateGuia(context.Background(), map[string]any{"nivelServicio": 1}); err != nil {
		t.Fatalf("CreateGuia err: %v", err)
	}
	if tokenHits != 1 {
		t.Errorf("expected exactly 1 token mint, got %d", tokenHits)
	}
	if apiAuth != "Bearer minted-jwt" {
		t.Errorf("api auth = %q", apiAuth)
	}
	// Token must have been cached for reuse.
	tok, err := cfg.GetToken()
	if err != nil || tok != "minted-jwt" {
		t.Errorf("cached token = %q, err = %v", tok, err)
	}
}

func TestConsultarGuia_Path(t *testing.T) {
	t.Parallel()
	var gotPath string
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		json.NewEncoder(w).Encode(map[string]any{"estado": "EN_TRANSITO"})
	}))
	c.SetToken("t")
	if _, err := c.ConsultarGuia(context.Background(), "780012345"); err != nil {
		t.Fatalf("ConsultarGuia err: %v", err)
	}
	if gotPath != "/guias/cm-guias-consultas-ms/guia/780012345" {
		t.Errorf("path = %q", gotPath)
	}
}
