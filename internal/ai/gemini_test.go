package ai

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// No real Gemini sample was captured (no key may be used here): the reply is
// written from the geminiResp struct.
const geminiOKReply = `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"hi"}]}}]}`

const dummyGeminiKey = "dummy-gemini-key"

func TestGeminiSendsKeyInHeaderNotURL(t *testing.T) {
	// covers: A1
	var header, url string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header, url = r.Header.Get("x-goog-api-key"), r.URL.String()
		_, _ = w.Write([]byte(geminiOKReply))
	}))
	t.Cleanup(srv.Close)
	p := NewGemini(dummyGeminiKey, "test-model", srv.URL)

	cases := []struct {
		name string
		call func() (string, error)
	}{
		{"text", func() (string, error) {
			return p.GenerateText(context.Background(), TextRequest{UserPrompt: "x"})
		}},
		{"vision", func() (string, error) {
			return p.GenerateWithVision(context.Background(), VisionRequest{UserPrompt: "x", ImageData: []byte("img"), MimeType: "image/png"})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			header, url = "", ""
			got, err := tc.call()
			if err != nil || got != "hi" {
				t.Fatalf("got %q err %v", got, err)
			}
			if header != dummyGeminiKey {
				t.Errorf("x-goog-api-key = %q", header)
			}
			if want := "/v1beta/models/test-model:generateContent"; url != want {
				t.Errorf("url = %q, want %q", url, want)
			}
		})
	}
}

func TestGeminiTransportErrorHidesKey(t *testing.T) {
	// covers: A2
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	chain := NewChain([]Provider{NewGemini(dummyGeminiKey, "test-model", srv.URL)})
	_, err := chain.GenerateText(context.Background(), TextRequest{UserPrompt: "x"})
	if err == nil {
		t.Fatal("want a transport error")
	}
	if strings.Contains(err.Error(), dummyGeminiKey) {
		t.Errorf("error holds the key: %v", err)
	}
	if strings.Contains(logs.String(), dummyGeminiKey) {
		t.Errorf("log holds the key: %s", logs.String())
	}
}
