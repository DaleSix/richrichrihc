package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeLLMBaseURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "gptsapi host without v1",
			in:   "https://api.gptsapi.net",
			want: "https://api.gptsapi.net/v1",
		},
		{
			name: "gptsapi with v1",
			in:   "https://api.gptsapi.net/v1",
			want: "https://api.gptsapi.net/v1",
		},
		{
			name: "full chat completions path",
			in:   "https://api.gptsapi.net/v1/chat/completions",
			want: "https://api.gptsapi.net/v1",
		},
		{
			name: "trailing slash",
			in:   "https://api.gptsapi.net/v1/",
			want: "https://api.gptsapi.net/v1",
		},
		{
			name: "deepseek",
			in:   "https://api.deepseek.com/v1",
			want: "https://api.deepseek.com/v1",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := NormalizeLLMBaseURL(tt.in); got != tt.want {
				t.Fatalf("NormalizeLLMBaseURL(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestLoad_LLMTemperatureOptional(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := []byte(`
llm:
  base_url: "https://api.gptsapi.net/v1"
  api_key: "test-key"
  model: "gpt-5.4"
`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LLM.Temperature != nil {
		t.Fatalf("expected nil temperature, got %v", *cfg.LLM.Temperature)
	}
}
