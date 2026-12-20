// Package verify asks the verification peer, through its Kubo RPC API, whether public routing returns the IPFS node as a
// provider of a CID (application.md §8.2, infrastructure.md §6). It never retrieves content.
package verify

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"go.opentelemetry.io/otel/propagation"
)

const (
	findProvidersPath = "/api/v0/routing/findprovs"
	// providerEvent is Kubo's routing.Provider query event type.
	providerEvent = 4
	// numProviders lets one query return more providers than the IPFS node before it stops.
	numProviders     = 20
	scanBufferBytes  = 4 << 10
	maxEventBytes    = 64 << 10
	maxResponseBytes = 1 << 20
	maxErrorBytes    = 512
)

var errResponseTooLarge = errors.New("kubo response exceeds the size limit")

// NodeID returns the peer ID of the IPFS node whose provider records are looked for.
type NodeID func(ctx context.Context) (string, error)

// Config bounds one provider query and the pause before the next one.
type Config struct {
	RPCURL  string
	Attempt time.Duration
	Pause   time.Duration
}

// Peer is the Verifier adapter for the verification peer's Kubo RPC API.
type Peer struct {
	config           Config
	findURL          *url.URL
	nodeID           NodeID
	client           *http.Client
	onCleanupFailure func(context.Context)
	logger           *slog.Logger
}

type queryEvent struct {
	Type      int
	Responses []struct{ ID string }
}

// New returns the adapter for a Kubo RPC base URL such as http://verification-peer-rpc:5001. Redirects are not
// followed. onCleanupFailure counts a response body that fails to close (rules/clean-code.md R6); nil counts nothing.
func New(config Config, nodeID NodeID, onCleanupFailure func(context.Context), logger *slog.Logger) (*Peer, error) {
	base, err := url.Parse(config.RPCURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" || base.RawQuery != "" {
		return nil, fmt.Errorf("invalid verification peer RPC URL %q", config.RPCURL)
	}
	if config.Attempt <= 0 || config.Pause <= 0 || nodeID == nil {
		return nil, fmt.Errorf("invalid verification peer configuration: %+v", config)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Peer{config: config, findURL: base.JoinPath(findProvidersPath), nodeID: nodeID, client: client,
		onCleanupFailure: onCleanupFailure, logger: logger}, nil
}

// Discover implements run.Verifier: it repeats the provider query until the IPFS node is among the providers or ctx
// ends. A failed query is retried; the last failure is returned with the context error.
func (p *Peer) Discover(ctx context.Context, cid string) error {
	node, err := p.nodeID(ctx)
	if err != nil {
		return fmt.Errorf("IPFS node peer ID: %w", err)
	}
	var last error
	for {
		found, err := p.query(ctx, cid, node)
		if found {
			return nil
		}
		if err != nil {
			last = err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("provider not found: %w", errors.Join(last, context.Cause(ctx)))
		case <-time.After(p.config.Pause):
		}
	}
}

// query runs one findprovs call, bounded by Kubo's own timeout and by ctx, and stops reading at the IPFS node.
func (p *Peer) query(ctx context.Context, cid, node string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, p.config.Attempt)
	defer cancel()
	find := *p.findURL
	find.RawQuery = url.Values{"arg": {cid}, "num-providers": {fmt.Sprint(numProviders)},
		"timeout": {p.config.Attempt.String()}}.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, find.String(), nil)
	if err != nil {
		return false, fmt.Errorf("build findprovs request: %w", err)
	}
	// W3C trace context on every discovery RPC (observability.md §3.3).
	propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(request.Header))
	response, err := p.client.Do(request)
	if err != nil {
		return false, fmt.Errorf("findprovs: %w", err)
	}
	defer p.closeBody(ctx, response.Body)
	if response.StatusCode != http.StatusOK {
		detail, readErr := io.ReadAll(io.LimitReader(response.Body, maxErrorBytes))
		return false, errors.Join(fmt.Errorf("findprovs: status %d: %q", response.StatusCode, detail), readErr)
	}
	return containsProvider(io.LimitReader(response.Body, maxResponseBytes+1), node)
}

// containsProvider reads newline-delimited query events until one names node as a provider.
func containsProvider(events io.Reader, node string) (bool, error) {
	scanner := bufio.NewScanner(events)
	scanner.Buffer(make([]byte, 0, scanBufferBytes), maxEventBytes)
	read := 0
	for scanner.Scan() {
		read += len(scanner.Bytes()) + 1
		if read > maxResponseBytes {
			return false, errResponseTooLarge
		}
		var event queryEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return false, fmt.Errorf("read findprovs event: %w", err)
		}
		if event.Type != providerEvent {
			continue
		}
		for _, provider := range event.Responses {
			if provider.ID == node {
				return true, nil
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("read findprovs response: %w", err)
	}
	return false, nil
}

// closeBody logs a close failure: the query result is already decided (rules/clean-code.md R6).
func (p *Peer) closeBody(ctx context.Context, body io.Closer) {
	if err := body.Close(); err != nil {
		p.logger.WarnContext(ctx, "verification peer response not closed", slog.String("error", err.Error()))
		if p.onCleanupFailure != nil {
			p.onCleanupFailure(ctx)
		}
	}
}
