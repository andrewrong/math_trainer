package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"mathtrainer/internal/ai"
)

// batchProvider answers every enrichment prompt with a meaning and words for
// each asked character, except that it errors when failOn is among them.
type batchProvider struct {
	failOn string
	mu     *sync.Mutex
	sizes  *[]int
}

func (batchProvider) Name() string         { return "batch-test" }
func (batchProvider) SupportsVision() bool { return false }
func (batchProvider) GenerateWithVision(context.Context, ai.VisionRequest) (string, error) {
	return "", nil
}
func (p batchProvider) GenerateText(_ context.Context, req ai.TextRequest) (string, error) {
	_, input, _ := strings.Cut(req.UserPrompt, "Input: ")
	var asked []struct {
		Character string `json:"character"`
	}
	if err := json.Unmarshal([]byte(input), &asked); err != nil {
		return "", err
	}
	p.mu.Lock()
	*p.sizes = append(*p.sizes, len(asked))
	p.mu.Unlock()
	out := []map[string]any{}
	for _, a := range asked {
		if p.failOn != "" && a.Character == p.failOn {
			return "", context.DeadlineExceeded
		}
		out = append(out, map[string]any{"character": a.Character, "meaning": "m" + a.Character, "words": []string{a.Character + "词"}})
	}
	b, _ := json.Marshal(out)
	return string(b), nil
}

// twentyFiveChars are 25 distinct Han characters.
var twentyFiveChars = []rune("一二三四五六七八九十上下大小人口手日月水火山石田木")

func batchRows() [][4]string {
	var rows [][4]string
	for _, r := range twentyFiveChars {
		rows = append(rows, [4]string{string(r), "pin", "", "null"})
	}
	return rows
}

func TestEnrichWeekPartialBatchFailureKeepsFilled(t *testing.T) {
	// covers: A1
	var sizes []int
	p := batchProvider{failOn: "一", mu: &sync.Mutex{}, sizes: &sizes}
	router, read := newEnrichRouter(t, batchRows(), p)
	rec := readingJSONRequest(t, router, http.MethodPost, "/api/v1/chinese/weeks/w1/enrich", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	var got struct {
		Selected int `json:"selected"`
		Filled   int `json:"filled"`
		Failed   int `json:"failed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Selected != 25 || got.Filled != 15 || got.Failed != 10 {
		t.Fatalf("counts=%+v err=%v body=%s", got, err, rec.Body)
	}
	if _, m, w := read("二"); m != "" || w != "null" {
		t.Fatalf("failed batch item changed: %q %q", m, w)
	}
	if _, m, w := read("上"); m != "m上" || w != `["上词"]` {
		t.Fatalf("good batch item not saved: %q %q", m, w)
	}
}

func TestEnrichWeekBatchesAtMostTen(t *testing.T) {
	// covers: A2
	var sizes []int
	p := batchProvider{mu: &sync.Mutex{}, sizes: &sizes}
	router, _ := newEnrichRouter(t, batchRows(), p)
	rec := readingJSONRequest(t, router, http.MethodPost, "/api/v1/chinese/weeks/w1/enrich", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	if len(sizes) < 3 {
		t.Fatalf("calls=%v, want at least 3", sizes)
	}
	for _, n := range sizes {
		if n > 10 {
			t.Fatalf("a call asked %d items: %v", n, sizes)
		}
	}
}

func TestEnrichWeekAllBatchesFail502(t *testing.T) {
	// covers: A3
	router, read := newEnrichRouter(t, batchRows(), enrichReplyProvider{fail: true})
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	rec := readingJSONRequest(t, router, http.MethodPost, "/api/v1/chinese/weeks/w1/enrich", "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	if _, m, w := read("一"); m != "" || w != "null" {
		t.Fatalf("changed: %q %q", m, w)
	}
	logged := buf.String()
	for _, want := range []string{"w1", "一二三四五六七八九十", "上下大小人口手日月水", "火山石田木", "provider_error"} {
		if !strings.Contains(logged, want) {
			t.Fatalf("log lacks %q:\n%s", want, logged)
		}
	}
}
