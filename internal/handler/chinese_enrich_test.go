package handler

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"mathtrainer/internal/ai"
	appdb "mathtrainer/internal/db"
)

// newEnrichRouter returns a router over a fresh database seeded with week "w1"
// holding the given rows (character, pinyin, meaning, words_json).
func newEnrichRouter(t *testing.T, rows [][4]string, providers ...ai.Provider) (http.Handler, func(character string) (pinyin, meaning, words string)) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	database, err := appdb.Open(filepath.Join(t.TempDir(), "enrich.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if _, err := database.Exec(`INSERT INTO chinese_weeks(week_id,label) VALUES('w1','Week')`); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := database.Exec(`INSERT INTO chinese_items(week_id,character,pinyin,tone,meaning,words_json,example_sentence,pinyin_hint,shape_hint) VALUES('w1',?,?,'',?,?,'','','')`, r[0], r[1], r[2], r[3]); err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	NewChinese(database, ai.NewChain(providers)).Register(router.Group("/api/v1"))
	log.SetOutput(&bytes.Buffer{})
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	read := func(ch string) (string, string, string) {
		var p, m, w string
		if err := database.QueryRow(`SELECT pinyin,meaning,words_json FROM chinese_items WHERE character=?`, ch).Scan(&p, &m, &w); err != nil {
			t.Fatal(err)
		}
		return p, m, w
	}
	return router, read
}

func TestEnrichWeekFillsEmptyMeaningAndWords(t *testing.T) {
	// covers: A1
	var prompts []string
	p := scriptedProvider{name: "e", prompts: &prompts, replies: []string{
		`[{"character":"给","meaning":"give","words":["给你"]},{"character":"跑","meaning":"run","words":["跑步"]}]`}}
	router, read := newEnrichRouter(t, [][4]string{{"给", "gěi", "", "null"}, {"跑", "pǎo", "", "null"}}, p)
	rec := readingJSONRequest(t, router, http.MethodPost, "/api/v1/chinese/weeks/w1/enrich", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	var got struct {
		Selected int `json:"selected"`
		Filled   int `json:"filled"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Selected != 2 || got.Filled != 2 {
		t.Fatalf("counts=%+v err=%v body=%s", got, err, rec.Body)
	}
	_, m, w := read("给")
	if m != "give" || w != `["给你"]` {
		t.Fatalf("meaning=%q words=%q", m, w)
	}
}

func TestEnrichWeekKeepsNonEmptyFields(t *testing.T) {
	// covers: A2
	var prompts []string
	p := scriptedProvider{name: "e", prompts: &prompts, replies: []string{
		`[{"character":"给","pinyin":"xxx","meaning":"AI","words":["AI词"]},{"character":"跑","pinyin":"yyy","meaning":"run","words":["跑步"]}]`}}
	router, read := newEnrichRouter(t, [][4]string{{"给", "gěi", "keep", `["旧词"]`}, {"跑", "pǎo", "", "null"}}, p)
	rec := readingJSONRequest(t, router, http.MethodPost, "/api/v1/chinese/weeks/w1/enrich", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	if pn, m, w := read("给"); pn != "gěi" || m != "keep" || w != `["旧词"]` {
		t.Fatalf("complete item changed: %q %q %q", pn, m, w)
	}
	if pn, m, w := read("跑"); pn != "pǎo" || m != "run" || w != `["跑步"]` {
		t.Fatalf("partial item: %q %q %q", pn, m, w)
	}
}

func TestEnrichWeekUnknown404(t *testing.T) {
	// covers: A3
	var prompts []string
	p := scriptedProvider{name: "e", prompts: &prompts, replies: []string{`[]`}}
	router, _ := newEnrichRouter(t, nil, p)
	rec := readingJSONRequest(t, router, http.MethodPost, "/api/v1/chinese/weeks/nope/enrich", "")
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); rec.Code != http.StatusNotFound || err != nil || body["error"] == nil {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
}

func TestEnrichWeekAIFailure502NoChange(t *testing.T) {
	// covers: A3
	router, read := newEnrichRouter(t, [][4]string{{"给", "gěi", "", "null"}}, enrichReplyProvider{fail: true})
	rec := readingJSONRequest(t, router, http.MethodPost, "/api/v1/chinese/weeks/w1/enrich", "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	if _, m, w := read("给"); m != "" || w != "null" {
		t.Fatalf("changed: %q %q", m, w)
	}
}
