package handler

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"

	appdb "mathtrainer/internal/db"
)

var wrongAnswerPaths = []string{"/math/wrongs", "/math/challenge/weak"}

func newMathTestRouter(t *testing.T) (*gin.Engine, *sql.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	database, err := appdb.Open(filepath.Join(t.TempDir(), "math.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	router := gin.New()
	NewMath(database).Register(router)
	return router, database
}

func wrongAnswerBody(category string, delta int) string {
	return `{"key":"1+1","category":"` + category + `","delta":` + strconv.Itoa(delta) + `}`
}

// covers: A1
func TestWrongAnswerSaveFailureReturns500(t *testing.T) {
	for _, path := range wrongAnswerPaths {
		for _, delta := range []int{1, -1} {
			t.Run(path+" delta "+strconv.Itoa(delta), func(t *testing.T) {
				router, database := newMathTestRouter(t)
				if err := database.Close(); err != nil {
					t.Fatal(err)
				}
				rec := pianoJSON(t, router, http.MethodPut, path, wrongAnswerBody("practice", delta))
				if rec.Code != http.StatusInternalServerError {
					t.Fatalf("status=%d body=%s, want 500", rec.Code, rec.Body.String())
				}
			})
		}
	}
}

// covers: A2
func TestWrongAnswerCleanupFailureReturns500(t *testing.T) {
	for _, path := range wrongAnswerPaths {
		t.Run(path, func(t *testing.T) {
			router, database := newMathTestRouter(t)
			if _, err := database.Exec(`CREATE TRIGGER no_delete BEFORE DELETE ON wrong_answers BEGIN SELECT RAISE(ABORT,'blocked'); END`); err != nil {
				t.Fatal(err)
			}
			rec := pianoJSON(t, router, http.MethodPut, path, wrongAnswerBody("practice", 1))
			if rec.Code != http.StatusOK {
				t.Fatalf("save status=%d body=%s, want 200", rec.Code, rec.Body.String())
			}
			rec = pianoJSON(t, router, http.MethodPut, path, wrongAnswerBody("practice", -1))
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("cleanup status=%d body=%s, want 500", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestWrongAnswerCountsUpAndDown(t *testing.T) {
	cases := []struct{ path, sent, stored string }{
		{"/math/wrongs", "practice", "practice"},
		{"/math/challenge/weak", "practice", "challenge"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			router, database := newMathTestRouter(t)
			// want is the stored count after each step; 0 means the row is gone.
			steps := []struct{ delta, want int }{{1, 1}, {1, 2}, {-1, 1}, {-1, 0}}
			for _, step := range steps {
				rec := pianoJSON(t, router, http.MethodPut, tc.path, wrongAnswerBody(tc.sent, step.delta))
				if rec.Code != http.StatusOK {
					t.Fatalf("delta %d status=%d body=%s", step.delta, rec.Code, rec.Body.String())
				}
				var rows, count int
				if err := database.QueryRow(`SELECT COUNT(*), COALESCE(SUM(count),0) FROM wrong_answers WHERE key='1+1' AND category=?`, tc.stored).Scan(&rows, &count); err != nil {
					t.Fatal(err)
				}
				if count != step.want || rows != min(step.want, 1) {
					t.Fatalf("delta %d rows=%d count=%d, want count %d", step.delta, rows, count, step.want)
				}
			}
		})
	}
}
