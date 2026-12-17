package httpapi

import (
	"net/http"
	"strings"

	"ft_lgtm/backend/internal/run"
)

const (
	messageInvalidRequest = "The request is not a valid run request."
	messageBusy           = "All execution slots are busy. Try again in a moment."
	messageInternalError  = "The service failed to process the run."
	retryAfterSeconds     = "1"
	replacementCharacter  = "�"
)

// runResponse is the POST /api/run body (application.md §3.3). A field is absent when it does not apply.
type runResponse struct {
	Outcome string        `json:"outcome"`
	Run     *runBody      `json:"run,omitempty"`
	Share   *shareBody    `json:"share,omitempty"`
	Warning *string       `json:"warning,omitempty"`
	Compile *compileBody  `json:"compile,omitempty"`
	Error   *errorMessage `json:"error,omitempty"`
}

type shareBody struct {
	CID      string `json:"cid"`
	IPFSURL  string `json:"ipfs_url"`
	ShortURL string `json:"short_url,omitempty"`
}

type runBody struct {
	ExitCode  int32   `json:"exit_code"`
	Limit     *string `json:"limit"`
	Trap      *string `json:"trap"`
	Stdout    string  `json:"stdout"`
	Stderr    string  `json:"stderr"`
	Truncated bool    `json:"truncated"`
}

type compileBody struct {
	Diagnostics string `json:"diagnostics"`
}

type errorMessage struct {
	Message string `json:"message"`
	TraceID string `json:"trace_id,omitempty"`
}

// responseFor maps a classified result to its HTTP status and body (rules/clean-architecture.md §3 ③). The IPFS link
// is built from the configured gateway and the CID that the uploader validated, the short URL from the configured
// application address.
func (c Config) responseFor(result run.Result) (int, runResponse) {
	response := runResponse{Outcome: result.Outcome.String()}
	switch result.Outcome {
	case run.OutcomeSuccess:
		response.Run = runBodyOf(result)
		response.Share = c.shareBodyOf(result)
		return http.StatusOK, response
	case run.OutcomePartialSuccess:
		response.Run = runBodyOf(result)
		response.Share = c.shareBodyOf(result)
		response.Warning = optional(result.Warning.String())
		return http.StatusOK, response
	case run.OutcomeRuntimeError:
		response.Run = runBodyOf(result)
		return http.StatusOK, response
	case run.OutcomeCompileError:
		response.Compile = &compileBody{Diagnostics: strings.ToValidUTF8(result.Diagnostics, replacementCharacter)}
		return http.StatusOK, response
	case run.OutcomeInvalidRequest:
		return http.StatusBadRequest, invalidRequestResponse()
	case run.OutcomeBusy:
		response.Error = &errorMessage{Message: messageBusy}
		return http.StatusServiceUnavailable, response
	}
	return http.StatusInternalServerError, internalErrorResponse()
}

// shareBodyOf returns nil for a run that was not uploaded.
func (c Config) shareBodyOf(result run.Result) *shareBody {
	if result.CID == "" {
		return nil
	}
	share := &shareBody{CID: result.CID, IPFSURL: c.gatewayLink(result.CID)}
	if result.ShortID != "" {
		share.ShortURL = c.ApplicationURL + shortURLPath + result.ShortID
	}
	return share
}

func (c Config) gatewayLink(cid string) string {
	return c.GatewayURL + "/ipfs/" + cid
}

func runBodyOf(result run.Result) *runBody {
	return &runBody{
		ExitCode:  result.Execution.ExitCode,
		Limit:     optional(result.Limit.String()),
		Trap:      optional(result.Trap),
		Stdout:    strings.ToValidUTF8(string(result.Execution.Stdout), replacementCharacter),
		Stderr:    strings.ToValidUTF8(string(result.Execution.Stderr), replacementCharacter),
		Truncated: result.Execution.Truncated,
	}
}

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func invalidRequestResponse() runResponse {
	return runResponse{Outcome: run.OutcomeInvalidRequest.String(), Error: &errorMessage{Message: messageInvalidRequest}}
}

func internalErrorResponse() runResponse {
	return runResponse{Outcome: run.OutcomeInternalError.String(), Error: &errorMessage{Message: messageInternalError}}
}
