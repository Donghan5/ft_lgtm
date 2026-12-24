package run

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"go.opentelemetry.io/otel/attribute"
)

const (
	shortIDLength   = 10
	shortIDAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	byteValues      = 256
	// shortIDByteLimit is the largest multiple of the alphabet size within a byte. Random bytes from it upwards are
	// dropped, so every character is equally likely.
	shortIDByteLimit = byteValues - byteValues%len(shortIDAlphabet)
)

var (
	// ErrShortIDTaken is returned by ShortURLStore.Insert for a short ID that already has a mapping.
	ErrShortIDTaken = errors.New("short ID already taken")
	// ErrShortIDUnknown is returned by ShortURLStore.Lookup for a short ID without a mapping.
	ErrShortIDUnknown = errors.New("short ID unknown")

	errStoredCID = errors.New("stored CID is not a directory CID")
)

// ShortURLStore persists the short ID to CID mapping (application.md §9). It never replaces an existing mapping.
type ShortURLStore interface {
	Insert(ctx context.Context, shortID, cid string) error
	Lookup(ctx context.Context, shortID string) (string, error)
}

// ResolutionResult is the bounded result of GET /s/<short_id> (observability.md §2.1). The zero value is invalid.
type ResolutionResult string

const (
	ResolutionFound    ResolutionResult = "found"
	ResolutionNotFound ResolutionResult = "not_found"
	ResolutionInvalid  ResolutionResult = "invalid"
	ResolutionError    ResolutionResult = "error"
)

// createShortURL maps a new short ID to the CID of an uploaded run. A failure is a *ShortURLError that keeps the run
// and its CID; a request that ends meanwhile stays an internal error, as during the upload. A generation is counted
// once, also when the store panics.
func (p *Pipeline) createShortURL(ctx context.Context, code []attribute.KeyValue, execution Execution, cid string) (string,
	error) {
	ctx, stage := p.startStage(ctx, SpanShortURL, code)
	defer stage.end()
	generation, cancel := context.WithTimeout(ctx, p.config.ShortURLTimeout)
	defer cancel()
	result := generationError
	defer func() { p.countShortURL(ctx, result) }()
	shortID, collisions, err := p.insertShortID(generation, cid)
	if ctx.Err() != nil {
		err = errors.Join(err, context.Cause(ctx))
	}
	result = generationResult(err)
	stage.span.SetAttributes(attribute.String(attributeResult, result), attribute.Int(attributeCollisions, collisions))
	attributes := []slog.Attr{slog.String(attributeResult, result), slog.Int(attributeCollisions, collisions)}
	if err == nil {
		stage.span.SetAttributes(attribute.String(AttributeShortID, shortID))
		p.endStage(ctx, stage, nil, append(attributes, slog.String(AttributeShortID, shortID))...)
		return shortID, nil
	}
	if ctx.Err() != nil {
		err = fmt.Errorf("short URL generation: %w", err)
	} else {
		err = &ShortURLError{Execution: execution, CID: cid, Err: err}
	}
	p.endStage(ctx, stage, err, attributes...)
	return "", err
}

// insertShortID tries new short IDs while they are taken, retries remain and ctx has not ended. It returns the number of
// collisions. An insertion that succeeds after the end of ctx is a failure, and its mapping stays.
func (p *Pipeline) insertShortID(ctx context.Context, cid string) (string, int, error) {
	for collisions := 0; ; {
		shortID := newShortID()
		err := p.shortURLs.Insert(ctx, shortID, cid)
		ended := ctx.Err()
		if err == nil && ended == nil {
			return shortID, collisions, nil
		}
		taken := errors.Is(err, ErrShortIDTaken)
		if taken {
			collisions++
		}
		if ended != nil {
			return "", collisions, fmt.Errorf("insert short ID: %w", errors.Join(err, ended))
		}
		if !taken || collisions > p.config.ShortIDRetries {
			return "", collisions, fmt.Errorf("insert short ID: %w", err)
		}
	}
}

func generationResult(err error) string {
	switch {
	case err == nil:
		return generationSuccess
	case errors.Is(err, context.DeadlineExceeded):
		return generationTimeout
	case errors.Is(err, ErrShortIDTaken):
		return generationCollision
	}
	return generationError
}

// newShortID returns a random short ID (application.md §9.1). crypto/rand.Read never returns an error: it ends the
// process when the system has no randomness.
func newShortID() string {
	shortID := make([]byte, 0, shortIDLength)
	random := make([]byte, shortIDLength)
	for {
		rand.Read(random)
		for _, value := range random {
			if int(value) >= shortIDByteLimit {
				continue
			}
			shortID = append(shortID, shortIDAlphabet[int(value)%len(shortIDAlphabet)])
			if len(shortID) == shortIDLength {
				return string(shortID)
			}
		}
	}
}

// IsShortID reports whether a value has the form of a short ID.
func IsShortID(value string) bool {
	if len(value) != shortIDLength {
		return false
	}
	for _, character := range value {
		if !strings.ContainsRune(shortIDAlphabet, character) {
			return false
		}
	}
	return true
}

// ResolveShortURL returns the CID of a short ID (application.md §9.3) and counts the resolution, a panic in the store
// included. The error is set only with ResolutionError. An ID of another form never reaches the store, and a stored CID is validated again.
func (p *Pipeline) ResolveShortURL(ctx context.Context, shortID string) (cid string, result ResolutionResult,
	err error) {
	result = ResolutionError
	defer func() { p.countResolution(ctx, result) }()
	return p.lookupShortID(ctx, shortID)
}

func (p *Pipeline) lookupShortID(ctx context.Context, shortID string) (string, ResolutionResult, error) {
	if !IsShortID(shortID) {
		return "", ResolutionInvalid, nil
	}
	ctx, cancel := context.WithTimeout(ctx, p.config.ShortURLTimeout)
	defer cancel()
	cid, err := p.shortURLs.Lookup(ctx, shortID)
	if ended := ctx.Err(); ended != nil {
		return "", ResolutionError, fmt.Errorf("look up short ID: %w", errors.Join(err, ended))
	}
	if errors.Is(err, ErrShortIDUnknown) {
		return "", ResolutionNotFound, nil
	}
	if err != nil {
		return "", ResolutionError, fmt.Errorf("look up short ID: %w", err)
	}
	if !IsDirectoryCID(cid) {
		return "", ResolutionError, errStoredCID
	}
	return cid, ResolutionFound, nil
}
