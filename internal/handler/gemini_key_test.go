package handler

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"mathtrainer/internal/ai"
	appdb "mathtrainer/internal/db"
)

func TestSentenceCheckNeverExposesGeminiKey(t *testing.T) {
	// covers: A3
	const key = "dummy-gemini-key"
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	gemini := ai.NewGemini(key, "test-model", srv.URL)
	var prompts []string
	backup := scriptedProvider{name: "backup", prompts: &prompts, replies: []string{`{"ok":true,"feedback":"Good."}`}}

	cases := []struct {
		name      string
		providers []ai.Provider
		status    int
	}{
		{"gemini alone", []ai.Provider{gemini}, http.StatusInternalServerError},
		{"backup answers", []ai.Provider{gemini, backup}, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			database, err := appdb.Open(filepath.Join(t.TempDir(), "sentence.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { database.Close() })
			router := gin.New()
			NewEnglish(database, ai.NewChain(tc.providers)).Register(router.Group("/api/v1"))
			var logs bytes.Buffer
			log.SetOutput(&logs)
			t.Cleanup(func() { log.SetOutput(os.Stderr) })

			rec := readingJSONRequest(t, router, http.MethodPost, "/api/v1/english/sentence-check", `{"word":"cat","sentence":"I see a cat."}`)
			if rec.Code != tc.status {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
			}
			if strings.Contains(rec.Body.String(), key) {
				t.Errorf("response holds the key: %s", rec.Body)
			}
			if strings.Contains(logs.String(), key) {
				t.Errorf("log holds the key: %s", logs.String())
			}
			if !strings.Contains(logs.String(), "provider gemini failed") {
				t.Errorf("log does not say gemini failed: %s", logs.String())
			}
		})
	}
}
