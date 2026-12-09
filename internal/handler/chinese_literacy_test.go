package handler

import (
	"database/sql"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	appdb "mathtrainer/internal/db"
)

type literacyCounts struct {
	wrong, reviews, kindRows, kindWrong int
}

func literacyMark(t *testing.T, kind string) (*sql.DB, int) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	database, err := appdb.Open(filepath.Join(t.TempDir(), "literacy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	router := gin.New()
	NewChinese(database, nil).Register(router.Group("/api/v1"))
	rec := readingJSONRequest(t, router, http.MethodPut, "/api/v1/chinese/review", `{"character":"房","kind":"`+kind+`","correct":true}`)
	return database, rec.Code
}

func literacyRead(t *testing.T, db *sql.DB, kind string) literacyCounts {
	t.Helper()
	var c literacyCounts
	err := db.QueryRow(`SELECT wrong_count,review_count FROM chinese_review_stats WHERE character='房'`).Scan(&c.wrong, &c.reviews)
	if err != nil && err != sql.ErrNoRows {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(wrong_count),0) FROM chinese_review_kind_stats WHERE kind=?`, kind).Scan(&c.kindRows, &c.kindWrong); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestChineseLiteracyUnknownCountsWrong(t *testing.T) {
	// covers: A1
	db, code := literacyMark(t, "literacy-unknown")
	got := literacyRead(t, db, "literacy-unknown")
	if code != http.StatusOK || got.wrong != 1 || got.reviews != 1 || got.kindWrong != 1 {
		t.Fatalf("code=%d got=%+v", code, got)
	}
}

func TestChineseLiteracyHesitantCountsWrong(t *testing.T) {
	// covers: A2
	db, code := literacyMark(t, "literacy-hesitant")
	got := literacyRead(t, db, "literacy-hesitant")
	if code != http.StatusOK || got.wrong != 1 || got.reviews != 1 || got.kindWrong != 1 {
		t.Fatalf("code=%d got=%+v", code, got)
	}
}

func TestChineseLiteracyKnownNoWrong(t *testing.T) {
	// covers: A3
	db, code := literacyMark(t, "literacy-known")
	got := literacyRead(t, db, "literacy-known")
	if code != http.StatusOK || got.wrong != 0 || got.reviews != 1 || got.kindRows != 1 {
		t.Fatalf("code=%d got=%+v", code, got)
	}
}

func TestChineseLiteracyInvalidMarkRejected(t *testing.T) {
	// covers: A4
	db, code := literacyMark(t, "literacy-bogus")
	var stats, kinds int
	db.QueryRow(`SELECT COUNT(*) FROM chinese_review_stats`).Scan(&stats)
	db.QueryRow(`SELECT COUNT(*) FROM chinese_review_kind_stats`).Scan(&kinds)
	if code != http.StatusBadRequest || stats != 0 || kinds != 0 {
		t.Fatalf("code=%d stats=%d kinds=%d", code, stats, kinds)
	}
}
