package config

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestGetToken_Precedence(t *testing.T) {
	t.Run("env overrides file", func(t *testing.T) {
		t.Setenv("COORD_TOKEN", "env-token")
		c := &Config{TokenFile: "/nonexistent"}
		got, err := c.GetToken()
		if err != nil || got != "env-token" {
			t.Fatalf("got %q, err %v", got, err)
		}
	})

	t.Run("valid cached file", func(t *testing.T) {
		t.Setenv("COORD_TOKEN", "")
		f := filepath.Join(t.TempDir(), "tok")
		exp := time.Now().Unix() + 1000
		os.WriteFile(f, []byte("cached-token\n"+strconv.FormatInt(exp, 10)+"\n"), 0600)
		c := &Config{TokenFile: f}
		got, err := c.GetToken()
		if err != nil || got != "cached-token" {
			t.Fatalf("got %q, err %v", got, err)
		}
	})

	t.Run("expired cached file returns empty (re-mint)", func(t *testing.T) {
		t.Setenv("COORD_TOKEN", "")
		f := filepath.Join(t.TempDir(), "tok")
		exp := time.Now().Unix() - 10
		os.WriteFile(f, []byte("old-token\n"+strconv.FormatInt(exp, 10)+"\n"), 0600)
		c := &Config{TokenFile: f}
		got, err := c.GetToken()
		if err != nil || got != "" {
			t.Fatalf("expected empty+nil for expired, got %q err %v", got, err)
		}
	})

	t.Run("no file + creds present → empty, no error", func(t *testing.T) {
		t.Setenv("COORD_TOKEN", "")
		c := &Config{TokenFile: "/nonexistent", ClientID: "a", ClientSecret: "b"}
		got, err := c.GetToken()
		if err != nil || got != "" {
			t.Fatalf("got %q err %v, want empty+nil", got, err)
		}
	})

	t.Run("no file + no creds → error", func(t *testing.T) {
		t.Setenv("COORD_TOKEN", "")
		c := &Config{TokenFile: "/nonexistent"}
		_, err := c.GetToken()
		if err == nil {
			t.Fatal("expected error when no token and no creds")
		}
	})
}

func TestSaveTokenRoundTrip(t *testing.T) {
	t.Setenv("COORD_TOKEN", "")
	f := filepath.Join(t.TempDir(), "tok")
	c := &Config{TokenFile: f}
	if err := c.SaveToken("rt-token", 3600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(f)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("token file mode = %v, want 0600 (contains a credential)", info.Mode().Perm())
	}
	got, err := c.GetToken()
	if err != nil || got != "rt-token" {
		t.Fatalf("round-trip got %q err %v", got, err)
	}
}

func TestHasClientCreds(t *testing.T) {
	t.Parallel()
	if (&Config{}).HasClientCreds() {
		t.Error("empty config should not have creds")
	}
	if (&Config{ClientID: "a"}).HasClientCreds() {
		t.Error("id without secret should not count")
	}
	if !(&Config{ClientID: "a", ClientSecret: "b"}).HasClientCreds() {
		t.Error("id+secret should count")
	}
}

func TestLoadDefaults(t *testing.T) {
	// Clear the env vars Load reads so defaults apply.
	for _, k := range []string{"COORD_AUTH_URL", "COORD_BASE_URL", "COORD_GUIA_PATH", "COORD_CODIGO_PAIS", "COORD_FUENTE"} {
		t.Setenv(k, "")
	}
	c := Load()
	if c.AuthBaseURL != DefaultAuthBaseURL {
		t.Errorf("AuthBaseURL = %q", c.AuthBaseURL)
	}
	if c.APIBaseURL != DefaultAPIBaseURL {
		t.Errorf("APIBaseURL = %q", c.APIBaseURL)
	}
	if c.GuiaPath != DefaultGuiaPath {
		t.Errorf("GuiaPath = %q", c.GuiaPath)
	}
	if c.CodigoPais != 484 {
		t.Errorf("CodigoPais default = %d, want 484 (Mexico)", c.CodigoPais)
	}
	if c.Fuente != "integracion" {
		t.Errorf("Fuente default = %q", c.Fuente)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	base := func() *Config {
		return &Config{
			AuthBaseURL:  "https://api-test.coordinadora.tech",
			APIBaseURL:   "https://apiv2-test.coordinadora.com",
			TokenPath:    "/oauth/token",
			GuiaPath:     "/guias/cm-guias-ms/guia",
			ConsultaPath: "/guias/cm-guias-consultas-ms/guia",
			TokenFile:    "/home/u/.coord_token",
		}
	}
	tests := []struct {
		name   string
		mutate func(*Config)
		ok     bool
	}{
		{"clean", func(c *Config) {}, true},
		{"auth url no scheme", func(c *Config) { c.AuthBaseURL = "api-test.coordinadora.tech" }, false},
		{"base url control char", func(c *Config) { c.APIBaseURL = "https://x\x01y" }, false},
		{"guia path no leading slash", func(c *Config) { c.GuiaPath = "guias/cm-guias-ms/guia" }, false},
		{"consulta path traversal", func(c *Config) { c.ConsultaPath = "/guias/../admin" }, false},
		{"token path control char", func(c *Config) { c.TokenPath = "/oauth/\x07token" }, false},
		{"token file control char", func(c *Config) { c.TokenFile = "/home/\x00/.t" }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := base()
			tt.mutate(c)
			err := c.Validate()
			if (err == nil) != tt.ok {
				t.Errorf("Validate() err = %v, want ok=%v", err, tt.ok)
			}
		})
	}
}

func TestLoadTrimsTrailingSlash(t *testing.T) {
	t.Setenv("COORD_BASE_URL", "https://example.com/")
	c := Load()
	if c.APIBaseURL != "https://example.com" {
		t.Errorf("APIBaseURL = %q, want trailing slash trimmed", c.APIBaseURL)
	}
}
