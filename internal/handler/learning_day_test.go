package handler

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"mathtrainer/internal/ai"
	"mathtrainer/internal/config"
	appdb "mathtrainer/internal/db"
	"mathtrainer/internal/model"
)

// covers: A1
func TestLearningDayChineseReviewSchedule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, err := appdb.Open(filepath.Join(t.TempDir(), "day.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	h := NewChinese(database, nil)
	// Beijing 2026-12-25 07:30.
	now := time.Date(2026, 12, 24, 23, 30, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	router := gin.New()
	h.Register(router.Group("/api/v1"))

	scheduleMark(t, router, "房", "literacy-unknown")
	expectSchedule(t, database, "房", 0, "2026-12-26")

	queued := func() bool {
		rec := readingJSONRequest(t, router, http.MethodGet, "/api/v1/chinese/review/queue", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("queue code=%d body=%s", rec.Code, rec.Body.String())
		}
		return strings.Contains(rec.Body.String(), "房")
	}
	now = time.Date(2026, 12, 25, 15, 59, 0, 0, time.UTC)
	if queued() {
		t.Fatal("queued before Beijing midnight")
	}
	now = time.Date(2026, 12, 25, 16, 0, 0, 0, time.UTC)
	if !queued() {
		t.Fatal("not queued at Beijing midnight")
	}
}

// covers: A2
func TestLearningDayReadingDefaults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, err := appdb.Open(filepath.Join(t.TempDir(), "day.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	h := NewReading(database, nil, config.ReadingConfig{ContentDir: t.TempDir()})
	// Beijing 2026-12-25 07:30.
	now := time.Date(2026, 12, 24, 23, 30, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	router := gin.New()
	h.Register(router.Group("/api/v1"))
	request := func(method, path, body string, wantCode int) string {
		t.Helper()
		rec := readingJSONRequest(t, router, method, "/api/v1/reading/"+path, body)
		if rec.Code != wantCode {
			t.Fatalf("%s %s code=%d body=%s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	request(http.MethodPost, "books", `{"title":"Charlotte's Web"}`, http.StatusCreated)
	request(http.MethodPost, "sessions", `{"profileId":"learner","bookId":1}`, http.StatusCreated)
	if got := request(http.MethodGet, "sessions?profileId=learner", "", http.StatusOK); !strings.Contains(got, `"sessionDate":"2026-12-25"`) {
		t.Errorf("session date is not the Beijing day: %s", got)
	}

	// Beijing Monday 2026-12-28 07:30, still Sunday in UTC.
	now = time.Date(2026, 12, 27, 23, 30, 0, 0, time.UTC)
	request(http.MethodPut, "weekly-review", `{"profileId":"learner","reflection":"new week"}`, http.StatusOK)
	got := request(http.MethodGet, "weekly-review?profileId=learner", "", http.StatusOK)
	if !strings.Contains(got, `"weekStart":"2026-12-28"`) {
		t.Errorf("default week is not the Beijing week: %s", got)
	}
	got = request(http.MethodGet, "weekly-review?profileId=learner&weekStart=2026-12-28", "", http.StatusOK)
	if !strings.Contains(got, `"reflection":"new week"`) {
		t.Errorf("review was not saved under the Beijing week: %s", got)
	}
}

// covers: A3
func TestLearningDayEnglishWeek(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, err := appdb.Open(filepath.Join(t.TempDir(), "day.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	h := NewEnglish(database, ai.NewChain([]ai.Provider{overlappingStoryProvider{}}))
	// Beijing Monday 2026-12-28 07:30, still Sunday in UTC.
	h.now = func() time.Time { return time.Date(2026, 12, 27, 23, 30, 0, 0, time.UTC) }
	router := gin.New()
	h.Register(router.Group("/api/v1"))

	rec := readingJSONRequest(t, router, http.MethodPost, "/api/v1/english/weeks/generate/text", `{"words":["horrible","continue"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	var week model.WeekData
	if err := json.Unmarshal(rec.Body.Bytes(), &week); err != nil {
		t.Fatal(err)
	}
	if week.WeekID != "2026-W53" || week.Label != "Week of Dec 28, 2026" {
		t.Fatalf("week id=%q label=%q", week.WeekID, week.Label)
	}
}

// covers: A4
func TestLearningDayFoundationChecks(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, err := appdb.Open(filepath.Join(t.TempDir(), "day.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	router := gin.New()
	NewMathFoundations(database).Register(router.Group("/api/v1"))

	// Stored in UTC: Beijing 2026-12-24 23:00 and 2026-12-25 00:30.
	for set, createdAt := range map[string]string{"check-1": "2026-12-24 15:00:00", "check-2": "2026-12-24 16:30:00"} {
		for _, item := range []string{"a", "b", "c", "d", "e"} {
			if _, err := database.Exec(`INSERT INTO math_foundation_attempts(skill_key,item_key,set_key,mode,correct,hint_used,elapsed_seconds,created_at) VALUES('even-odd-pairing',?,?,'check',1,0,1,?)`, item, set, createdAt); err != nil {
				t.Fatal(err)
			}
		}
	}
	rec := readingJSONRequest(t, router, http.MethodGet, "/api/v1/math/foundations/overview", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"bridge_ready"`) {
		t.Fatalf("two Beijing days should be bridge_ready: %d %s", rec.Code, rec.Body.String())
	}
}
