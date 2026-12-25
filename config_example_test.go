package mathtrainer

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"mathtrainer/internal/config"
)

// covers: A1
func TestExampleConfigEnvNamesWork(t *testing.T) {
	example, err := os.ReadFile("config.example.yaml")
	if err != nil {
		t.Fatalf("read example config: %v", err)
	}

	providerRE := regexp.MustCompile(`^    ([a-z]+):\s*$`)
	envRE := regexp.MustCompile(`#.*env: ([A-Z0-9_]+)`)
	names := map[string]string{} // provider -> env name in its comment
	provider := ""
	for _, line := range strings.Split(string(example), "\n") {
		if m := providerRE.FindStringSubmatch(line); m != nil {
			provider = m[1]
		}
		if m := envRE.FindStringSubmatch(line); m != nil {
			names[provider] = m[1]
		}
	}
	if len(names) != 4 {
		t.Fatalf("found %d 'env: NAME' comments %v, want 4", len(names), names)
	}

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, example, 0o600); err != nil {
		t.Fatalf("copy example config: %v", err)
	}

	for provider, name := range names {
		t.Run(provider, func(t *testing.T) {
			// The short form overrides the long one, so keep the host's value out.
			t.Setenv("MATHTRAINER_"+strings.ToUpper(provider)+"_API_KEY", "")
			t.Setenv(name, "dummy-value")
			cfg, err := config.Load(path)
			if err != nil {
				t.Fatalf("load config: %v", err)
			}
			if got := cfg.AI.Providers[provider].APIKey; got != "dummy-value" {
				t.Errorf("%s set: %s api_key = %q, want %q", name, provider, got, "dummy-value")
			}
		})
	}
}
