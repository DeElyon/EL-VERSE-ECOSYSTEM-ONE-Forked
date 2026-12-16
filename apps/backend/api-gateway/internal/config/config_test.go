package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigReadsAllowedOriginsFromEnvironment(t *testing.T) {
	const origins = "https://one.example,https://two.example"
	t.Setenv("ALLOWED_ORIGINS", origins)

	config, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.AllowedOrigins != origins {
		t.Fatalf("AllowedOrigins = %q, want %q", config.AllowedOrigins, origins)
	}
}

func TestLoadConfigDoesNotUseHardcodedAllowedOrigins(t *testing.T) {
	t.Setenv("ALLOWED_ORIGINS", "")
	t.Setenv("PORT", "10000")

	config, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.AllowedOrigins != "" {
		t.Fatalf("AllowedOrigins = %q, want empty when env is unset", config.AllowedOrigins)
	}
}

func TestReadDotEnvValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	want := "https://one.example,https://two.example"
	content := "# gateway config\nPORT=10000\nALLOWED_ORIGINS=\"" + want + "\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := readDotEnvValue(path, "ALLOWED_ORIGINS")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("readDotEnvValue() = %q, want %q", got, want)
	}
}
