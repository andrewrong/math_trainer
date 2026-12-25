package ai

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// shortenLimits replaces the text and long limits for one test.
func shortenLimits(t *testing.T, text, long time.Duration) {
	t.Helper()
	oldText, oldLong := textTimeout, longTimeout
	textTimeout, longTimeout = text, long
	t.Cleanup(func() { textTimeout, longTimeout = oldText, oldLong })
}

// lmStudio is a provider backed by a local server running handle. handle gets a
// channel that is closed when the test ends, so that it never outlives the test.
func lmStudio(t *testing.T, handle func(w http.ResponseWriter, r *http.Request, done <-chan struct{})) Provider {
	t.Helper()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The server notices a client that left only after the body is read.
		_, _ = io.Copy(io.Discard, r.Body)
		handle(w, r, done)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(done) })
	return NewLMStudio("", "m", srv.URL)
}

func reply(w http.ResponseWriter, text string) {
	_, _ = w.Write([]byte(`{"choices":[{"message":{"content":` + quote(text) + `}}]}`))
}

func hang(r *http.Request, done <-chan struct{}) {
	select {
	case <-r.Context().Done():
	case <-done:
	}
}

// guard ends a call that has no limit of its own, so that a test fails instead
// of hanging.
func guard(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestSilentProviderHandsOverToTheNext(t *testing.T) {
	// covers: A1
	silences := map[string]func(w http.ResponseWriter, r *http.Request, done <-chan struct{}){
		"never answers": func(_ http.ResponseWriter, r *http.Request, done <-chan struct{}) { hang(r, done) },
		"stalls the body": func(w http.ResponseWriter, r *http.Request, done <-chan struct{}) {
			_, _ = w.Write([]byte(`{"choices":[`))
			_ = http.NewResponseController(w).Flush()
			hang(r, done)
		},
	}
	calls := map[string]func(context.Context, *Chain) (string, error){
		"text": func(ctx context.Context, c *Chain) (string, error) {
			return c.GenerateText(ctx, TextRequest{})
		},
		"vision": func(ctx context.Context, c *Chain) (string, error) {
			return c.GenerateWithVision(ctx, VisionRequest{MimeType: "image/png"})
		},
	}
	for silence, silent := range silences {
		for kind, call := range calls {
			t.Run(kind+" "+silence, func(t *testing.T) {
				shortenLimits(t, 200*time.Millisecond, 200*time.Millisecond)
				buf := captureLog(t)
				second := lmStudio(t, func(w http.ResponseWriter, _ *http.Request, _ <-chan struct{}) { reply(w, "second") })
				got, err := call(guard(t), NewChain([]Provider{lmStudio(t, silent), second}))
				if err != nil || got != "second" {
					t.Fatalf("got %q err %v", got, err)
				}
				if !strings.Contains(buf.String(), "failed: no complete answer within 200ms: ") {
					t.Fatalf("log %q", buf.String())
				}
			})
		}
	}
}

func TestProviderLimitDefaults(t *testing.T) {
	// covers: A3
	for _, tc := range []struct {
		name      string
		got, want time.Duration
	}{
		{"text", textTimeout, 2 * time.Minute},
		{"long reply and image", longTimeout, 5 * time.Minute},
		{"validated", providerTimeout, 30 * time.Second},
	} {
		if tc.got != tc.want {
			t.Errorf("%s limit = %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}

func TestLongRepliesAndImagesGetTheLongerLimit(t *testing.T) {
	// covers: A2
	shortenLimits(t, 50*time.Millisecond, 10*time.Second)
	captureLog(t)
	// Slower than the text limit, far quicker than the long one.
	c := NewChain([]Provider{lmStudio(t, func(w http.ResponseWriter, r *http.Request, done <-chan struct{}) {
		select {
		case <-time.After(300 * time.Millisecond):
			reply(w, "slow")
		case <-r.Context().Done():
		case <-done:
		}
	})})
	text := func(maxTokens int) func() (string, error) {
		return func() (string, error) {
			return c.GenerateText(context.Background(), TextRequest{MaxTokens: maxTokens})
		}
	}
	for _, tc := range []struct {
		name string
		call func() (string, error)
		ok   bool
	}{
		{"default length", text(0), false},
		{"700 tokens", text(700), false},
		{"4096 tokens", text(4096), false},
		{"8192 tokens", text(8192), true},
		{"65536 tokens", text(65536), true},
		{"image", func() (string, error) {
			return c.GenerateWithVision(context.Background(), VisionRequest{MimeType: "image/png"})
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.call()
			if tc.ok && (err != nil || got != "slow") {
				t.Fatalf("got %q err %v", got, err)
			}
			if !tc.ok && err == nil {
				t.Fatalf("got %q, want the limit to end the call", got)
			}
		})
	}
}

func TestCancelledCallerAsksNoFurtherProvider(t *testing.T) {
	// covers: A4
	for kind, call := range map[string]func(context.Context, *Chain) error{
		"text": func(ctx context.Context, c *Chain) error {
			_, err := c.GenerateText(ctx, TextRequest{})
			return err
		},
		"vision": func(ctx context.Context, c *Chain) error {
			_, err := c.GenerateWithVision(ctx, VisionRequest{MimeType: "image/png"})
			return err
		},
	} {
		t.Run(kind, func(t *testing.T) {
			buf := captureLog(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			first := lmStudio(t, func(_ http.ResponseWriter, r *http.Request, done <-chan struct{}) {
				cancel()
				hang(r, done)
			})
			second := lmStudio(t, func(w http.ResponseWriter, _ *http.Request, _ <-chan struct{}) { reply(w, "second") })
			if err := call(ctx, NewChain([]Provider{first, second})); !errors.Is(err, context.Canceled) {
				t.Fatalf("err %v", err)
			}
			// A cancelled request never reaches a server, so asking the second
			// provider shows only as its failure line.
			if n := strings.Count(buf.String(), "provider lmstudio failed"); n != 1 {
				t.Fatalf("%d failure lines, want 1: %q", n, buf.String())
			}
		})
	}
}
