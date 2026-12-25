package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	appdb "mathtrainer/internal/db"
)

func TestClientDisconnectDoesNotAbortWeekSave(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, err := appdb.Open(filepath.Join(t.TempDir(), "disconnect.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	router := gin.New()
	NewChinese(database, nil).Register(router.Group("/api/v1"))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/chinese/weeks", strings.NewReader(`{"label":"Week 1","items":[{"character":"放","pinyin":"fàng"}]}`))
	req.Header.Set("Content-Type", "application/json")
	created := httptest.NewRecorder()
	router.ServeHTTP(created, req)
	if created.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}

	weeks := readingJSONRequest(t, router, http.MethodGet, "/api/v1/chinese/weeks", "")
	if !strings.Contains(weeks.Body.String(), `"character":"放"`) {
		t.Fatalf("item was not stored: %s", weeks.Body.String())
	}
}

func TestTxContextIsDetachedFromRequest(t *testing.T) {
	// covers: A1
	gin.SetMode(gin.TestMode)
	requestCtx, cancel := context.WithCancel(context.Background())
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequestWithContext(requestCtx, http.MethodGet, "/", nil)

	ctx := txContext(c)
	cancel()

	if err := ctx.Err(); err != nil {
		t.Fatalf("Err() = %v after the request was cancelled, want nil", err)
	}
	// A gin.Context returns itself for this key.
	if got := ctx.Value(gin.ContextKey); got != nil {
		t.Fatalf("context still refers to the gin.Context: %T", got)
	}
}
