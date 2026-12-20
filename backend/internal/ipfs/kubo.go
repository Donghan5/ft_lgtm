// Package ipfs adds run directories to the IPFS node through the Kubo RPC API (application.md §8.1).
package ipfs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"

	"go.opentelemetry.io/otel/propagation"

	"ft_lgtm/backend/internal/run"
)

const (
	// directoryName prefixes every file so Kubo builds one directory and reports its CID (IPFS PoC).
	directoryName    = "run"
	addPath          = "/api/v0/add"
	idPath           = "/api/v0/id"
	maxResponseBytes = 64 << 10
	maxErrorBytes    = 512
)

var (
	errNoDirectory        = errors.New("kubo response names no directory")
	errResponseTooLarge   = errors.New("kubo response exceeds the size limit")
	errDuplicateDirectory = errors.New("kubo response names the directory twice")
	errMalformedEntry     = errors.New("kubo response has an entry without a name or a hash")
)

// Kubo is the IPFS upload adapter.
type Kubo struct {
	addURL           string
	idURL            string
	client           *http.Client
	onCleanupFailure func(context.Context)
	logger           *slog.Logger

	peerID string
	// One ID request at a time; a caller waiting for it gives up with its own context.
	peerIDTurn chan struct{}
}

type addEntry struct {
	Name string
	Hash string
}

// NewKubo returns an uploader for the Kubo RPC base URL, such as http://ipfs-rpc:5001. Redirects are not followed.
// onCleanupFailure counts a response body that fails to close (rules/clean-code.md R6); nil counts nothing.
func NewKubo(rpcURL string, onCleanupFailure func(context.Context), logger *slog.Logger) (*Kubo, error) {
	base, err := url.Parse(rpcURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" || base.RawQuery != "" {
		return nil, fmt.Errorf("invalid Kubo RPC URL %q", rpcURL)
	}
	add := base.JoinPath(addPath)
	add.RawQuery = url.Values{"pin": {"true"}, "cid-version": {"1"}}.Encode()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Kubo{addURL: add.String(), idURL: base.JoinPath(idPath).String(), client: client,
		onCleanupFailure: onCleanupFailure, logger: logger, peerIDTurn: make(chan struct{}, 1)}, nil
}

// PeerID returns the IPFS node's peer ID, which the availability verification looks for (application.md §8.2). The
// node keeps its identity in its repository, so the first answer is kept.
func (k *Kubo) PeerID(ctx context.Context) (string, error) {
	select {
	case k.peerIDTurn <- struct{}{}:
	case <-ctx.Done():
		return "", fmt.Errorf("wait for the id request: %w", context.Cause(ctx))
	}
	defer func() { <-k.peerIDTurn }()
	if k.peerID != "" {
		return k.peerID, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, k.idURL, nil)
	if err != nil {
		return "", fmt.Errorf("build id request: %w", err)
	}
	response, err := k.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("id: %w", err)
	}
	defer k.closeBody(ctx, response.Body)
	if response.StatusCode != http.StatusOK {
		detail, readErr := io.ReadAll(io.LimitReader(response.Body, maxErrorBytes))
		return "", errors.Join(fmt.Errorf("id: status %d: %q", response.StatusCode, detail), readErr)
	}
	var identity struct{ ID string }
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResponseBytes)).Decode(&identity); err != nil {
		return "", fmt.Errorf("read id response: %w", err)
	}
	if identity.ID == "" {
		return "", errors.New("kubo id response names no peer ID")
	}
	k.peerID = identity.ID
	return k.peerID, nil
}

// Upload implements run.Uploader. The deadline comes from ctx.
func (k *Kubo) Upload(ctx context.Context, files []run.File) (string, error) {
	body, contentType, err := directoryBody(files)
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, k.addURL, body)
	if err != nil {
		return "", fmt.Errorf("build add request: %w", err)
	}
	request.Header.Set("Content-Type", contentType)
	// W3C trace context for the upload RPC (observability.md §3.3).
	propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(request.Header))
	response, err := k.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("add: %w", err)
	}
	defer k.closeBody(ctx, response.Body)
	if response.StatusCode != http.StatusOK {
		detail, readErr := io.ReadAll(io.LimitReader(response.Body, maxErrorBytes))
		return "", errors.Join(fmt.Errorf("add: status %d: %q", response.StatusCode, detail), readErr)
	}
	entries, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return "", fmt.Errorf("read add response: %w", err)
	}
	if len(entries) > maxResponseBytes {
		return "", errResponseTooLarge
	}
	// Kubo reports a failure after the 200 status line, such as a failed pin, in this trailer; it is set once the
	// body has been read to EOF.
	if streamErr := response.Trailer.Get("X-Stream-Error"); streamErr != "" {
		return "", fmt.Errorf("add: stream error: %q", streamErr)
	}
	return directoryCID(entries)
}

// closeBody logs a close failure: the upload result is already decided (rules/clean-code.md R6).
func (k *Kubo) closeBody(ctx context.Context, body io.Closer) {
	if err := body.Close(); err != nil {
		k.logger.WarnContext(ctx, "kubo response not closed", slog.String("error", err.Error()))
		if k.onCleanupFailure != nil {
			k.onCleanupFailure(ctx)
		}
	}
}

func directoryBody(files []run.File) (*bytes.Buffer, string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, file := range files {
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`,
			url.PathEscape(directoryName+"/"+file.Name)))
		header.Set("Content-Type", "application/octet-stream")
		part, err := writer.CreatePart(header)
		if err != nil {
			return nil, "", fmt.Errorf("write %s: %w", file.Name, err)
		}
		if _, err := part.Write(file.Data); err != nil {
			return nil, "", fmt.Errorf("write %s: %w", file.Name, err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("close multipart body: %w", err)
	}
	return &body, writer.FormDataContentType(), nil
}

// directoryCID returns the CID of the wrapping directory from a well-formed add response.
func directoryCID(response []byte) (string, error) {
	entries, err := addEntries(response)
	if err != nil {
		return "", err
	}
	cid := ""
	for _, entry := range entries {
		if entry.Name != directoryName {
			continue
		}
		if cid != "" {
			return "", errDuplicateDirectory
		}
		if !run.IsDirectoryCID(entry.Hash) {
			return "", fmt.Errorf("kubo returned an unexpected CID %q", entry.Hash)
		}
		cid = entry.Hash
	}
	if cid == "" {
		return "", errNoDirectory
	}
	return cid, nil
}

// addEntries decodes every newline-delimited add entry; each must name a file and its CID.
func addEntries(response []byte) ([]addEntry, error) {
	decoder := json.NewDecoder(bytes.NewReader(response))
	var entries []addEntry
	for {
		var entry *addEntry
		err := decoder.Decode(&entry)
		if errors.Is(err, io.EOF) {
			return entries, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read add response: %w", err)
		}
		if entry == nil || entry.Name == "" || entry.Hash == "" {
			return nil, errMalformedEntry
		}
		entries = append(entries, *entry)
	}
}
