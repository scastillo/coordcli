// Package config loads runtime configuration from the environment.
//
// Agentic-CLI principle (PRA10): credentials are injected via environment
// variables and a file-backed token cache — no browser/OAuth-consent flow —
// so the binary runs headless in CI or a fresh agent sandbox. Every value has
// a documented env override (see `coord schema`).
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Coordinadora exposes auth and the guides API on TWO different hosts in the
// TEST environment (verified against the official OpenAPI spec and multiple
// open-source integrations):
//
//   - OAuth2 token  → api-test.coordinadora.tech   (the Apigee gateway, ".tech")
//   - Guides API    → apiv2-test.coordinadora.com   (cm-guias-ms, ".com")
//
// Both are overridable for the production hosts once credentials are
// provisioned (production requires Coordinadora certification).
const (
	DefaultAuthBaseURL = "https://api-test.coordinadora.tech"
	DefaultAPIBaseURL  = "https://apiv2-test.coordinadora.com"
	DefaultTokenPath   = "/oauth/token"
	// DefaultGuiaPath — create a guide (Estándar nivelServicio 1 and RCE
	// nivelServicio 22 share this single path; the body's nivelServicio selects
	// the type). Confirmed across 4+ open-source Coordinadora integrations.
	DefaultGuiaPath = "/guias/cm-guias-ms/guia"
	// DefaultConsultaPath — track/consult a guide by number: {path}/{numeroGuia}.
	DefaultConsultaPath = "/guias/cm-guias-consultas-ms/guia"
)

type Config struct {
	AuthBaseURL  string // token endpoint host
	APIBaseURL   string // guides API host
	TokenPath    string
	GuiaPath     string
	ConsultaPath string
	TokenFile    string

	// client_credentials grant: ClientID is the "usuario", ClientSecret the
	// "contraseña" issued by Coordinadora. Used as HTTP Basic Auth against the
	// token endpoint. Never logged.
	ClientID     string
	ClientSecret string

	// Guide-identity defaults, applied to any create-guide payload that does
	// not already carry them. All overridable per-request via flags/--json.
	Identificacion  string // RFC (Mexico) / NIT (Colombia) of the contract holder
	IDProceso       int    // internal logistics process id (provided by Coordinadora)
	DivisionCliente string // division/branch code (provided by Coordinadora)
	CodigoPais      int    // ISO-3166 numeric: 484 = Mexico, 170 = Colombia
	TipoCuenta      int    // billing modality (1, or per contract)
	Usuario         string // email of the requesting user
	Fuente          string // origin system identifier (e.g. "envios", "integracion")
}

func Load() *Config {
	return &Config{
		AuthBaseURL:     strings.TrimRight(envOr("COORD_AUTH_URL", DefaultAuthBaseURL), "/"),
		APIBaseURL:      strings.TrimRight(envOr("COORD_BASE_URL", DefaultAPIBaseURL), "/"),
		TokenPath:       envOr("COORD_TOKEN_PATH", DefaultTokenPath),
		GuiaPath:        envOr("COORD_GUIA_PATH", DefaultGuiaPath),
		ConsultaPath:    envOr("COORD_CONSULTA_PATH", DefaultConsultaPath),
		TokenFile:       envOr("COORD_TOKEN_FILE", os.Getenv("HOME")+"/.coord_token"),
		ClientID:        os.Getenv("COORD_CLIENT_ID"),
		ClientSecret:    os.Getenv("COORD_CLIENT_SECRET"),
		Identificacion:  os.Getenv("COORD_IDENTIFICACION"),
		IDProceso:       envOrInt("COORD_ID_PROCESO", 0),
		DivisionCliente: envOr("COORD_DIVISION_CLIENTE", "01"),
		CodigoPais:      envOrInt("COORD_CODIGO_PAIS", 484),
		TipoCuenta:      envOrInt("COORD_TIPO_CUENTA", 1),
		Usuario:         os.Getenv("COORD_USUARIO"),
		Fuente:          envOr("COORD_FUENTE", "integracion"),
	}
}

// HasClientCreds reports whether client_credentials are available to mint a
// fresh token.
func (c *Config) HasClientCreds() bool {
	return c.ClientID != "" && c.ClientSecret != ""
}

// Validate sanity-checks the env-provided URLs and paths so a typo fails fast
// with a clear message instead of producing a malformed request. Returns a
// plain error; the caller assigns a stable code (defense in depth — these come
// from operator config, not agent input). Returns nil when all values are sane.
func (c *Config) Validate() error {
	for _, u := range []struct{ name, val string }{
		{"COORD_AUTH_URL", c.AuthBaseURL},
		{"COORD_BASE_URL", c.APIBaseURL},
	} {
		if hasControlBytes(u.val) {
			return fmt.Errorf("%s contains control characters", u.name)
		}
		if !strings.HasPrefix(u.val, "http://") && !strings.HasPrefix(u.val, "https://") {
			return fmt.Errorf("%s must start with http:// or https:// (got %q)", u.name, u.val)
		}
	}
	for _, p := range []struct{ name, val string }{
		{"COORD_TOKEN_PATH", c.TokenPath},
		{"COORD_GUIA_PATH", c.GuiaPath},
		{"COORD_CONSULTA_PATH", c.ConsultaPath},
	} {
		if hasControlBytes(p.val) || strings.Contains(p.val, "..") {
			return fmt.Errorf("%s is invalid (control chars or %q)", p.name, "..")
		}
		if !strings.HasPrefix(p.val, "/") {
			return fmt.Errorf("%s must start with / (got %q)", p.name, p.val)
		}
	}
	if hasControlBytes(c.TokenFile) {
		return fmt.Errorf("COORD_TOKEN_FILE contains control characters")
	}
	return nil
}

func hasControlBytes(s string) bool {
	for _, r := range s {
		if r < 0x20 {
			return true
		}
	}
	return false
}

// GetToken returns a usable bearer token without performing network I/O.
// Precedence (documented for agents in the skill file):
//  1. COORD_TOKEN env var (pre-minted bearer — highest priority, headless/CI)
//  2. cached token file (~/.coord_token), if not expired
//
// Returns an empty string + nil error when no token is available but
// client_credentials are present (the caller should mint one). Returns a
// coded error when neither a token nor credentials exist.
func (c *Config) GetToken() (string, error) {
	if tok := os.Getenv("COORD_TOKEN"); tok != "" {
		return tok, nil
	}
	data, err := os.ReadFile(c.TokenFile)
	if err != nil {
		if c.HasClientCreds() {
			return "", nil // caller mints via client_credentials
		}
		return "", fmt.Errorf("not authenticated — set COORD_CLIENT_ID/COORD_CLIENT_SECRET or COORD_TOKEN, or run: coord login")
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 2 {
		return "", nil // malformed cache — treat as absent, let caller re-mint
	}
	token := lines[0]
	expires, _ := strconv.ParseInt(lines[1], 10, 64)
	// Refresh slightly early (30s skew) to avoid using a token that expires
	// mid-request. Token TTL is ~1 hour per the integration docs.
	if time.Now().Unix() >= expires-30 {
		return "", nil // expired — let caller re-mint
	}
	return token, nil
}

// SaveToken persists a token with its absolute expiry (unix seconds).
// File mode 0600 — it contains a bearer credential.
func (c *Config) SaveToken(token string, expiresIn int64) error {
	expiresAt := time.Now().Unix() + expiresIn
	content := fmt.Sprintf("%s\n%d\n", token, expiresAt)
	return os.WriteFile(c.TokenFile, []byte(content), 0600)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envOrInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}
