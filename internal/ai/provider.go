package ai

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

// TextRequest is used for plain-text generation (word cards, story, grammar, etc.).
type TextRequest struct {
	SystemPrompt     string
	UserPrompt       string
	MaxTokens        int
	ResponseMIMEType string
}

// VisionRequest is used when an image is part of the input (e.g. word list photo).
type VisionRequest struct {
	SystemPrompt     string
	UserPrompt       string
	ImageData        []byte
	MimeType         string // "image/jpeg" | "image/png" | "image/webp"
	MaxTokens        int
	ResponseMIMEType string
}

// Provider is implemented by every AI backend.
type Provider interface {
	Name() string
	GenerateText(ctx context.Context, req TextRequest) (string, error)
	GenerateWithVision(ctx context.Context, req VisionRequest) (string, error)
	// SupportsVision returns false for text-only models so the chain can skip them.
	SupportsVision() bool
}

// Chain tries providers in order and falls back on error.
// This is the only struct callers outside this package use.
type Chain struct {
	providers []Provider
}

type TextResult struct {
	Text     string
	Provider string
}

func NewChain(providers []Provider) *Chain {
	return &Chain{providers: providers}
}

// Available returns the names of all configured providers.
func (c *Chain) Available() []string {
	names := make([]string, len(c.providers))
	for i, p := range c.providers {
		names[i] = p.Name()
	}
	return names
}

// textTimeout and longTimeout bound one provider attempt of an ordinary text
// call and of a long reply or image call. Variables so that tests can shorten them.
var (
	textTimeout = 2 * time.Minute
	longTimeout = 5 * time.Minute
)

// longReplyTokens is the MaxTokens above which a text call gets longTimeout.
const longReplyTokens = 4096

func (c *Chain) GenerateText(ctx context.Context, req TextRequest) (string, error) {
	result, err := c.GenerateTextDetailed(ctx, req)
	return result.Text, err
}

// GenerateTextDetailed is used by evidence-backed features that need to retain
// which configured provider produced a result. Existing callers can continue to
// use GenerateText unchanged.
func (c *Chain) GenerateTextDetailed(ctx context.Context, req TextRequest) (TextResult, error) {
	if len(c.providers) == 0 {
		return TextResult{}, errors.New("no AI providers configured")
	}
	limit := textTimeout
	if req.MaxTokens > longReplyTokens {
		limit = longTimeout
	}
	var errs []error
	for _, p := range c.providers {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		result, err := withLimit(ctx, limit, func(pctx context.Context) (string, error) {
			return p.GenerateText(pctx, req)
		})
		if err == nil {
			return TextResult{Text: result, Provider: p.Name()}, nil
		}
		log.Printf("[ai] text provider %s failed: %v", p.Name(), err)
		errs = append(errs, fmt.Errorf("%s: %w", p.Name(), err))
	}
	return TextResult{}, fmt.Errorf("all providers failed: %w", errors.Join(errs...))
}

// withLimit runs one provider attempt under its own limit. A failure caused by
// that limit says so: the providers ignore body read errors, so a stalled body
// would otherwise look like a bad reply.
func withLimit(ctx context.Context, limit time.Duration, call func(context.Context) (string, error)) (string, error) {
	pctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	text, err := call(pctx)
	if err != nil && ctx.Err() == nil && errors.Is(pctx.Err(), context.DeadlineExceeded) {
		return "", fmt.Errorf("no complete answer within %s: %w", limit, err)
	}
	return text, err
}

// providerTimeout bounds one provider attempt of GenerateTextValidated, so a
// provider that hangs does not use up the caller's whole deadline.
var providerTimeout = 30 * time.Second

// GenerateTextValidated is like GenerateTextDetailed, but a reply that validate
// rejects also counts as a failure of that provider and the next one is asked.
// It stops at once when ctx is done. validate's error must not carry the reply.
func (c *Chain) GenerateTextValidated(ctx context.Context, req TextRequest, validate func(string) error) (TextResult, error) {
	if len(c.providers) == 0 {
		return TextResult{}, errors.New("no AI providers configured")
	}
	var errs []error
	for _, p := range c.providers {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		text, err := c.attempt(ctx, p, req, validate)
		if err == nil && ctx.Err() != nil {
			// The caller gave up while the provider answered.
			errs = append(errs, ctx.Err())
			break
		}
		if err == nil {
			return TextResult{Text: text, Provider: p.Name()}, nil
		}
		log.Printf("[ai] text provider %s failed: %v", p.Name(), err)
		errs = append(errs, fmt.Errorf("%s: %w", p.Name(), err))
	}
	return TextResult{}, fmt.Errorf("all providers failed: %w", errors.Join(errs...))
}

func (c *Chain) attempt(ctx context.Context, p Provider, req TextRequest, validate func(string) error) (string, error) {
	pctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	text, err := p.GenerateText(pctx, req)
	if err != nil {
		return "", err
	}
	if err := validate(text); err != nil {
		return "", err
	}
	return text, nil
}

func (c *Chain) GenerateWithVision(ctx context.Context, req VisionRequest) (string, error) {
	if len(c.providers) == 0 {
		return "", errors.New("no AI providers configured")
	}
	var errs []error
	for _, p := range c.providers {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		if !p.SupportsVision() {
			log.Printf("[ai] vision provider %s skipped: vision not supported", p.Name())
			continue
		}
		result, err := withLimit(ctx, longTimeout, func(pctx context.Context) (string, error) {
			return p.GenerateWithVision(pctx, req)
		})
		if err == nil {
			return result, nil
		}
		log.Printf("[ai] vision provider %s failed: %v", p.Name(), err)
		errs = append(errs, fmt.Errorf("%s: %w", p.Name(), err))
	}
	if len(errs) == 0 {
		return "", errors.New("no vision-capable providers configured")
	}
	return "", fmt.Errorf("all vision providers failed: %w", errors.Join(errs...))
}
