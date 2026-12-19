package config

import (
	"os"
	"path/filepath"
	"testing"
)

// ------------------------------------------------------------------------------
// TestLoadEnvFromProjectAndAPI проверяет загрузку одного и того же .env из корня проекта и из cmd/api.
func TestLoadEnvFromProjectAndAPI(t *testing.T) {
	root := t.TempDir()
	api := filepath.Join(root, "cmd", "api")
	if err := os.MkdirAll(api, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("BAMBAM_TEST_SOURCE=root\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{root, api} {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Chdir(dir)
			t.Setenv("BAMBAM_TEST_SOURCE", "")
			if err := os.Unsetenv("BAMBAM_TEST_SOURCE"); err != nil {
				t.Fatal(err)
			}
			if err := loadEnv(); err != nil {
				t.Fatal(err)
			}
			if os.Getenv("BAMBAM_TEST_SOURCE") != "root" {
				t.Fatal("project .env not loaded")
			}
		})
	}
}
