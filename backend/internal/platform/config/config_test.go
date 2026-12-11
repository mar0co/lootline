package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadDotEnvDoesNotOverrideRealEnvironment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := "# comment\nLOOTLINE_TEST_A=from-file\nLOOTLINE_TEST_B=\"quoted\"\n\nLOOTLINE_TEST_C=from-file\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOOTLINE_TEST_C", "from-env")
	t.Cleanup(func() { os.Unsetenv("LOOTLINE_TEST_A"); os.Unsetenv("LOOTLINE_TEST_B") })

	LoadDotEnv(filepath.Join(dir, "missing.env"), path)

	if got := os.Getenv("LOOTLINE_TEST_A"); got != "from-file" {
		t.Errorf("A = %q, want from-file", got)
	}
	if got := os.Getenv("LOOTLINE_TEST_B"); got != "quoted" {
		t.Errorf("B = %q, want quotes stripped", got)
	}
	if got := os.Getenv("LOOTLINE_TEST_C"); got != "from-env" {
		t.Errorf("C = %q, real environment must win over .env", got)
	}
}

func TestFallbacks(t *testing.T) {
	t.Setenv("LOOTLINE_TEST_INT", "not-a-number")
	if got := Int("LOOTLINE_TEST_INT", 7); got != 7 {
		t.Errorf("Int fallback = %d, want 7", got)
	}
	if got := Duration("LOOTLINE_TEST_MISSING", time.Second); got != time.Second {
		t.Errorf("Duration fallback = %v", got)
	}
	if got := String("LOOTLINE_TEST_MISSING", "x"); got != "x" {
		t.Errorf("String fallback = %q", got)
	}
}
