package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/scastillo/coord-cli/internal/config"
)

type Client struct {
	cfg   *config.Config
	http  *http.Client
	token string
}

func New(cfg *config.Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: 30 * time.Second},
	}
}

// SetToken injects a bearer token directly (used by tests and by `coord login`
// after a fresh mint).
func (c *Client) SetToken(token string) { c.token = token }

// Token returns the currently held in-memory token (may be empty).
func (c *Client) Token() string { return c.token }

// TokenResponse is the OAuth2 client_credentials grant response.
type TokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

// FetchToken performs the OAuth2 client_credentials grant: HTTP Basic Auth
// (ClientID:ClientSecret) against the token endpoint, urlencoded body
// grant_type=client_credentials. It does NOT cache — callers decide whether to
// persist. Returns a coded auth_failed error on a non-2xx response.
func (c *Client) FetchToken(ctx context.Context) (*TokenResponse, error) {
	if !c.cfg.HasClientCreds() {
		return nil, NewValidationError(ErrCodeNotAuthenticated,
			"missing client_credentials — set COORD_CLIENT_ID and COORD_CLIENT_SECRET")
	}

	endpoint := c.cfg.AuthBaseURL + c.cfg.TokenPath + "?grant_type=client_credentials"
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, &APIError{Code: ErrCodeNetwork, Message: err.Error(), Wrap: err}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	// Basic Auth header is set from the credentials and never logged.
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &APIError{Code: ErrCodeNetwork, Message: err.Error(), Wrap: err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &APIError{Code: ErrCodeNetwork, Message: err.Error(), Wrap: err}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body := string(data)
		if len(body) > 500 {
			body = body[:500] + "..."
		}
		return nil, &APIError{Code: ErrCodeAuthFailed, Message: "token request rejected: " + body, Status: resp.StatusCode}
	}

	var tr TokenResponse
	if err := json.Unmarshal(data, &tr); err != nil {
		return nil, &APIError{Code: ErrCodeParseResponse, Message: "could not parse token response", Wrap: err}
	}
	if tr.AccessToken == "" {
		return nil, &APIError{Code: ErrCodeAuthFailed, Message: "token response had no access_token"}
	}
	if tr.ExpiresIn == 0 {
		tr.ExpiresIn = 3600 // PDF: tokens last ~1 hour
	}
	return &tr, nil
}

// EnsureAuth guarantees c.token is a usable bearer. Resolution order:
//  1. token already held in memory
//  2. COORD_TOKEN env / non-expired cached file (config.GetToken)
//  3. mint a fresh token via client_credentials and cache it
func (c *Client) EnsureAuth(ctx context.Context) error {
	if c.token != "" {
		return nil
	}
	tok, err := c.cfg.GetToken()
	if err != nil {
		// config returns a plain error; give it a stable code (PRA8) so the
		// agent can branch on not_authenticated rather than parse prose.
		return &APIError{Code: ErrCodeNotAuthenticated, Message: err.Error(), Wrap: err}
	}
	if tok != "" {
		c.token = tok
		return nil
	}
	// No usable token — mint one if we have credentials.
	if !c.cfg.HasClientCreds() {
		return NewValidationError(ErrCodeNotAuthenticated,
			"not authenticated — set COORD_CLIENT_ID/COORD_CLIENT_SECRET or COORD_TOKEN, or run: coord login")
	}
	tr, err := c.FetchToken(ctx)
	if err != nil {
		return err
	}
	c.token = tr.AccessToken
	_ = c.cfg.SaveToken(tr.AccessToken, tr.ExpiresIn) // best-effort cache
	return nil
}

// do issues an authenticated JSON request and returns the raw body, status,
// and a coded error for non-2xx responses.
func (c *Client) do(ctx context.Context, method, path string, body any) (json.RawMessage, int, error) {
	var reqBody io.Reader
	if body != nil {
		var b []byte
		switch v := body.(type) {
		case json.RawMessage:
			b = v
		case []byte:
			b = v
		default:
			var err error
			b, err = json.Marshal(v)
			if err != nil {
				return nil, 0, &APIError{Code: ErrCodeInvalidInput, Message: err.Error(), Wrap: err}
			}
		}
		reqBody = bytes.NewReader(b)
	}

	if err := c.EnsureAuth(ctx); err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequestWithContext(ctx, method, c.cfg.APIBaseURL+path, reqBody)
	if err != nil {
		return nil, 0, &APIError{Code: ErrCodeNetwork, Message: err.Error(), Wrap: err}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, &APIError{Code: ErrCodeNetwork, Message: err.Error(), Wrap: err}
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, &APIError{Code: ErrCodeNetwork, Message: err.Error(), Wrap: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, NewHTTPError(resp.StatusCode, string(data))
	}
	return json.RawMessage(data), resp.StatusCode, nil
}

func (c *Client) Get(ctx context.Context, path string) (json.RawMessage, error) {
	data, _, err := c.do(ctx, "GET", path, nil)
	return data, err
}

func (c *Client) Post(ctx context.Context, path string, body any) (json.RawMessage, error) {
	data, _, err := c.do(ctx, "POST", path, body)
	return data, err
}
