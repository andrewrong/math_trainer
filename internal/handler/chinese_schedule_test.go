package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	appdb "mathtrainer/internal/db"
	"mathtrainer/internal/model"
)

// Fixed "today" for schedule tests: 2026-12-09.
var scheduleToday = time.Date(2026, 12, 9, 15, 0, 0, 0, learningZone)

func scheduleEnv(t *testing.T) (*sql.DB, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	database, err := appdb.Open(filepath.Join(t.TempDir(), "schedule.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	h := NewChinese(database, nil)
	h.now = func() time.Time { return scheduleToday }
	router := gin.New()
	h.Register(router.Group("/api/v1"))
	return database, router
}

func scheduleSeed(t *testing.T, db *sql.DB, ch string, level int, due string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO chinese_review_schedule(character,level,next_due) VALUES(?,?,?)`, ch, level, due); err != nil {
		t.Fatal(err)
	}
}

func scheduleMark(t *testing.T, router *gin.Engine, ch, kind string) {
	t.Helper()
	rec := readingJSONRequest(t, router, http.MethodPut, "/api/v1/chinese/review", `{"character":"`+ch+`","kind":"`+kind+`","correct":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("mark code=%d body=%s", rec.Code, rec.Body.String())
	}
}

// scheduleRow returns level, next_due and whether the row exists.
func scheduleRow(t *testing.T, db *sql.DB, ch string) (int, string, bool) {
	t.Helper()
	var level int
	var due string
	err := db.QueryRow(`SELECT level,next_due FROM chinese_review_schedule WHERE character=?`, ch).Scan(&level, &due)
	if err == sql.ErrNoRows {
		return 0, "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return level, due, true
}

func expectSchedule(t *testing.T, db *sql.DB, ch string, wantLevel int, wantDue string) {
	t.Helper()
	level, due, ok := scheduleRow(t, db, ch)
	if !ok || level != wantLevel || due != wantDue {
		t.Fatalf("got level=%d due=%q exists=%v, want level=%d due=%q", level, due, ok, wantLevel, wantDue)
	}
}

func TestChineseScheduleUnknownCreatesRow(t *testing.T) {
	// covers: A1
	db, router := scheduleEnv(t)
	scheduleMark(t, router, "房", "literacy-unknown")
	expectSchedule(t, db, "房", 0, "2026-12-10")
}

func TestChineseScheduleHesitantKeepsLevel(t *testing.T) {
	// covers: A2
	db, router := scheduleEnv(t)
	scheduleSeed(t, db, "房", 2, "2026-12-01")
	scheduleMark(t, router, "房", "literacy-hesitant")
	expectSchedule(t, db, "房", 2, "2026-12-16")
}

func TestChineseScheduleKnownAdvances(t *testing.T) {
	// covers: A3
	db, router := scheduleEnv(t)
	scheduleSeed(t, db, "房", 1, "2026-12-01")
	scheduleMark(t, router, "房", "literacy-known")
	expectSchedule(t, db, "房", 2, "2026-12-16")
}

func TestChineseScheduleKnownGraduates(t *testing.T) {
	// covers: A4
	db, router := scheduleEnv(t)
	scheduleSeed(t, db, "房", 3, "2026-12-01")
	scheduleMark(t, router, "房", "literacy-known")
	if _, _, ok := scheduleRow(t, db, "房"); ok {
		t.Fatal("row should be deleted at level 3")
	}
}

func TestChineseScheduleKnownUnscheduledNoRow(t *testing.T) {
	// covers: A5
	db, router := scheduleEnv(t)
	scheduleMark(t, router, "房", "literacy-known")
	if _, _, ok := scheduleRow(t, db, "房"); ok {
		t.Fatal("known on unscheduled character must not create a row")
	}
}

func TestChineseScheduleUnknownResets(t *testing.T) {
	// covers: A6
	db, router := scheduleEnv(t)
	scheduleSeed(t, db, "房", 3, "2026-12-30")
	scheduleMark(t, router, "房", "literacy-unknown")
	expectSchedule(t, db, "房", 0, "2026-12-10")
}

func TestChineseScheduleHesitantUnscheduledCreates(t *testing.T) {
	db, router := scheduleEnv(t)
	scheduleMark(t, router, "房", "literacy-hesitant")
	expectSchedule(t, db, "房", 0, "2026-12-10")
}

func TestChineseScheduleOtherKindsUntouched(t *testing.T) {
	db, router := scheduleEnv(t)
	rec := readingJSONRequest(t, router, http.MethodPut, "/api/v1/chinese/review", `{"character":"房","kind":"pinyin","correct":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d", rec.Code)
	}
	if _, _, ok := scheduleRow(t, db, "房"); ok {
		t.Fatal("non-literacy kind must not touch the schedule")
	}
}

func TestChineseReviewQueueDueOnly(t *testing.T) {
	// covers: A7
	db, router := scheduleEnv(t)
	scheduleSeed(t, db, "乙", 0, "2026-12-09")
	scheduleSeed(t, db, "甲", 0, "2026-12-09")
	scheduleSeed(t, db, "丙", 1, "2026-12-05")
	scheduleSeed(t, db, "未", 1, "2026-12-10")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/chinese/review/queue", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var body struct {
		Items []struct {
			Character string `json:"character"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("code=%d err=%v body=%s", rec.Code, err, rec.Body.String())
	}
	var got string
	for _, it := range body.Items {
		got += it.Character
	}
	// earlier due first, then by character code point.
	if got != "丙乙甲" {
		t.Fatalf("queue=%q", got)
	}
}

func TestChineseReviewQueueLimit(t *testing.T) {
	// covers: A7
	db, router := scheduleEnv(t)
	for i := 0; i < 25; i++ {
		scheduleSeed(t, db, string(rune('一'+i)), 0, "2026-12-09")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/chinese/review/queue", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Items) != 20 {
		t.Fatalf("err=%v n=%d", err, len(body.Items))
	}
}

// covers: A1
func TestStartReviewRoundIndexOutOfRange(t *testing.T) {
	database, router := scheduleEnv(t)
	if _, err := database.Exec(`INSERT INTO chinese_weeks(week_id,label) VALUES('w1','Week')`); err != nil {
		t.Fatal(err)
	}
	for i := range 25 {
		if _, err := database.Exec(`INSERT INTO chinese_items(week_id,character,pinyin,tone,meaning,words_json,example_sentence,pinyin_hint,shape_hint) VALUES('w1',?,'','','','[]','','','')`, string(rune('一'+i))); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		index     string
		wantCode  int
		wantItems int
	}{
		{"461168601842738792", http.StatusOK, 0},
		{"9223372036854775807", http.StatusOK, 0},
		{"99999999999999999999", http.StatusBadRequest, 0},
		{"abc", http.StatusBadRequest, 0},
		{"1", http.StatusOK, 20},
		{"2", http.StatusOK, 5},
		{"3", http.StatusOK, 0},
		{"0", http.StatusOK, 20},
	}
	for _, tt := range tests {
		t.Run(tt.index, func(t *testing.T) {
			// Without recovery a handler panic would abort the whole test binary.
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("handler panicked: %v", p)
				}
			}()
			rec := readingJSONRequest(t, router, http.MethodPost, "/api/v1/chinese/weeks/w1/review-rounds/"+tt.index+"/start", "")
			if rec.Code != tt.wantCode {
				t.Fatalf("code=%d body=%s, want %d", rec.Code, rec.Body.String(), tt.wantCode)
			}
			var body struct {
				Items []model.ChineseItem `json:"items"`
				Error string              `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if len(body.Items) != tt.wantItems {
				t.Fatalf("items=%d, want %d", len(body.Items), tt.wantItems)
			}
			if tt.wantCode == http.StatusBadRequest && body.Error != "roundIndex must be a number" {
				t.Fatalf("error=%q", body.Error)
			}
		})
	}
}
