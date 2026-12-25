package handler

import (
	"archive/zip"
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	"mathtrainer/internal/ai"
	"mathtrainer/internal/config"
)

const deepHTMLChildEnv = "MATHTRAINER_DEEP_HTML_CHILD"

// runInChild runs body in a child test process, because a stack overflow cannot
// be recovered and would take the whole test binary with it.
func runInChild(t *testing.T, body func()) {
	t.Helper()
	if os.Getenv(deepHTMLChildEnv) == "1" {
		// A small stack makes unbounded recursion fail fast with little memory.
		debug.SetMaxStack(64 << 20)
		body()
		return
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), deepHTMLChildEnv+"=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child process: %v\n%.2000s", err, output)
	}
}

func deepReadingChapter() string {
	return strings.Repeat("<b>", 1000000) + "text"
}

// importReadingChapters imports an EPUB with one spine entry per chapter.
func importReadingChapters(t *testing.T, chapters ...string) *httptest.ResponseRecorder {
	t.Helper()
	var manifest, spine strings.Builder
	files := map[string]string{
		"META-INF/container.xml": `<?xml version="1.0"?><container><rootfiles><rootfile full-path="content.opf"/></rootfiles></container>`,
	}
	for i, chapter := range chapters {
		fmt.Fprintf(&manifest, `<item id="ch%d" href="ch%d.xhtml" media-type="application/xhtml+xml"/>`, i, i)
		fmt.Fprintf(&spine, `<itemref idref="ch%d"/>`, i)
		files[fmt.Sprintf("ch%d.xhtml", i)] = chapter
	}
	files["content.opf"] = `<?xml version="1.0"?><package><metadata><title>Deep</title></metadata><manifest>` + manifest.String() + `</manifest><spine>` + spine.String() + `</spine></package>`

	var epub bytes.Buffer
	archive := zip.NewWriter(&epub)
	for name, content := range files {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "deep.epub")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(epub.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	router, _ := newReadingTestRouter(t, config.ReadingConfig{}, ai.NewChain([]ai.Provider{readingTestProvider{}}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reading/books/import", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

// covers: A2
func TestReadingImportDeepOnlyChapterReturns422(t *testing.T) {
	runInChild(t, func() {
		got := importReadingChapters(t, deepReadingChapter())
		if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "no readable text was found") {
			t.Fatalf("import status=%d body=%s", got.Code, got.Body.String())
		}
	})
}

// covers: A3
func TestReadingImportKeepsNormalChapterBesideDeepOne(t *testing.T) {
	runInChild(t, func() {
		normal := `<html><body><h1>Arrival</h1><p>Roz opened her eyes on a wild island.</p></body></html>`
		got := importReadingChapters(t, deepReadingChapter(), normal)
		if got.Code != http.StatusCreated || !strings.Contains(got.Body.String(), `"sections":1`) {
			t.Fatalf("import status=%d body=%s", got.Code, got.Body.String())
		}
	})
}

// covers: A4
func TestReadingHTMLTextStopsAtDepthLimit(t *testing.T) {
	runInChild(t, func() {
		doc := &html.Node{Type: html.DocumentNode}
		node := doc
		for depth := 1; depth <= 1000000; depth++ {
			child := &html.Node{Type: html.ElementNode, Data: "div"}
			node.AppendChild(child)
			node = child
			if depth == 10 {
				node.AppendChild(&html.Node{Type: html.TextNode, Data: "shallow"})
			}
		}
		node.AppendChild(&html.Node{Type: html.TextNode, Data: "deep"})
		if _, body := readingHTMLText(doc); body != "shallow" {
			t.Fatalf("body=%q, want %q", body, "shallow")
		}
	})
}

// covers: A5
func TestExtractReadingHTMLDeepDivFinishesQuickly(t *testing.T) {
	page := []byte(strings.Repeat("<div>", 40000) + "text")
	done := make(chan struct{})
	go func() {
		defer close(done)
		extractReadingHTML(page)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("extractReadingHTML took more than 2 seconds")
		<-done
	}
}
