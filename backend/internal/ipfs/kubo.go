// Package ipfs adds run directories to the IPFS node through the Kubo RPC API (application.md §8.1).
package ipfs

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"

	"go.opentelemetry.io/otel/propagation"

	"ft_lgtm/backend/internal/run"
)

const (
	// directoryName prefixes every file so Kubo builds one directory and reports its CID (IPFS PoC).
	directoryName    = "run"
	addPath          = "/api/v0/add"
	maxResponseBytes = 64 << 10
	maxErrorBytes    = 512
)

const (
	base32Prefix   = "b"
	cidVersion1    = 0x01
	dagPBCodec     = 0x70
	sha256Code     = 0x12
	sha256Length   = 32
	cidHeaderBytes = 4
)

// cidBase32 is the lower-case, unpadded RFC 4648 alphabet of multibase "b".
var cidBase32 = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

var (
	errNoDirectory        = errors.New("kubo response names no directory")
	errResponseTooLarge   = errors.New("kubo response exceeds the size limit")
	errDuplicateDirectory = errors.New("kubo response names the directory twice")
	errMalformedEntry     = errors.New("kubo response has an entry without a name or a hash")
)

// Kubo is the IPFS upload adapter.
type Kubo struct {
	addURL           string
	client           *http.Client
	onCleanupFailure func(context.Context)
	logger           *slog.Logger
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
	return &Kubo{addURL: add.String(), client: client, onCleanupFailure: onCleanupFailure, logger: logger}, nil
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
	// W3C trace context for the upload RPC (observability.md §3.3); whether Kubo uses it is V.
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
		if !isDirectoryCID(entry.Hash) {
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

// isDirectoryCID accepts only the canonical base32 CIDv1 of a sha2-256 dag-pb node, which add?cid-version=1 returns
// for a directory.
func isDirectoryCID(cid string) bool {
	encoded, found := strings.CutPrefix(cid, base32Prefix)
	if !found {
		return false
	}
	decoded, err := cidBase32.DecodeString(encoded)
	if err != nil || cidBase32.EncodeToString(decoded) != encoded {
		return false
	}
	return bytes.HasPrefix(decoded, []byte{cidVersion1, dagPBCodec, sha256Code, sha256Length}) &&
		len(decoded) == cidHeaderBytes+sha256Length
}
