package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"contexta/internal/ai"
	"contexta/internal/app"
	"contexta/internal/domain"
)

const (
	maxBodyBytes   = 1 << 20 // 1 MiB
	maxImportBytes = 4 << 20 // 4 MiB: imports carry up to 20 files of 50,000 characters
)

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Fields  []fieldError `json:"fields,omitempty"`
	// Checks lists the answer checks that failed (ai_output_invalid).
	Checks []string `json:"checks,omitempty"`
	// RetryAfterSeconds repeats the Retry-After header (ai_rate_limited).
	RetryAfterSeconds int `json:"retryAfterSeconds,omitempty"`
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErrorBody(w http.ResponseWriter, status int, code, message string, fields []fieldError) {
	writeJSON(w, status, errorEnvelope{Error: errorBody{Code: code, Message: message, Fields: fields}})
}

func writeBadRequest(w http.ResponseWriter, message string) {
	writeErrorBody(w, http.StatusBadRequest, "bad_request", message, nil)
}

// decode reads a JSON request body strictly: JSON content type, at most
// 1 MiB, no unknown fields and nothing after the object. It writes the error
// response itself and reports whether decoding succeeded.
func (h *handler) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	return h.decodeLimit(w, r, v, maxBodyBytes)
}

// decodeOptional is decode for an optional body: an empty body leaves v
// unchanged.
func (h *handler) decodeOptional(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.ContentLength == 0 && r.Header.Get("Content-Type") == "" {
		return true
	}
	return h.decode(w, r, v)
}

// decodeLimit is decode with a different size limit, in bytes.
func (h *handler) decodeLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeErrorBody(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the request body as application/json.", nil)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge):
			writeErrorBody(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("The request body is larger than %d MiB.", limit>>20), nil)
		case errors.Is(err, io.EOF):
			writeBadRequest(w, "The request body is empty.")
		default:
			writeBadRequest(w, "The request body is not valid JSON for this endpoint: "+err.Error())
		}
		return false
	}
	if dec.More() {
		writeBadRequest(w, "The request body must contain a single JSON object.")
		return false
	}
	return true
}

// writeFile sends an export as a download. Errors use the JSON envelope.
func (h *handler) writeFile(w http.ResponseWriter, r *http.Request, f app.ExportFile, err error) {
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(f.Data)
}

func (h *handler) respond(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	writeJSON(w, status, v)
}

// writeError maps service errors to HTTP responses. Unexpected errors are
// logged in full and reported without internal details.
func (h *handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var verr *domain.ValidationError
	var aerr *ai.Error
	switch {
	case errors.As(err, &aerr):
		h.writeAIError(w, r, aerr)
	case errors.As(err, &verr):
		fields := make([]fieldError, len(verr.Fields))
		for i, f := range verr.Fields {
			fields[i] = fieldError{Field: f.Field, Message: f.Message}
		}
		writeErrorBody(w, http.StatusUnprocessableEntity, "validation_failed", "Some fields need attention.", fields)
	case errors.Is(err, domain.ErrNotFound):
		writeErrorBody(w, http.StatusNotFound, "not_found", err.Error(), nil)
	case errors.Is(err, domain.ErrUnauthenticated):
		writeErrorBody(w, http.StatusUnauthorized, "unauthenticated", userMessage(err, domain.ErrUnauthenticated), nil)
	case errors.Is(err, domain.ErrForbidden):
		writeErrorBody(w, http.StatusForbidden, "forbidden", userMessage(err, domain.ErrForbidden), nil)
	case errors.Is(err, domain.ErrConflict):
		writeErrorBody(w, http.StatusConflict, "conflict", userMessage(err, domain.ErrConflict), nil)
	default:
		h.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeErrorBody(w, http.StatusInternalServerError, "internal", "Something went wrong on the server. Check the server log for details.", nil)
	}
}

// aiErrors maps each kind of generation failure to its HTTP status and
// error code.
var aiErrors = map[ai.Kind]struct {
	status int
	code   string
}{
	ai.KindDisabled:       {http.StatusServiceUnavailable, "ai_disabled"},
	ai.KindMisconfigured:  {http.StatusServiceUnavailable, "ai_misconfigured"},
	ai.KindUnavailable:    {http.StatusServiceUnavailable, "ai_unavailable"},
	ai.KindRateLimited:    {http.StatusTooManyRequests, "ai_rate_limited"},
	ai.KindQuotaExhausted: {http.StatusTooManyRequests, "ai_quota_exhausted"},
	ai.KindInputTooLarge:  {http.StatusRequestEntityTooLarge, "ai_input_too_large"},
	ai.KindTimeout:        {http.StatusGatewayTimeout, "ai_timeout"},
	ai.KindBlocked:        {http.StatusBadGateway, "ai_blocked"},
	ai.KindTruncated:      {http.StatusBadGateway, "ai_output_truncated"},
	ai.KindInvalidOutput:  {http.StatusBadGateway, "ai_output_invalid"},
}

// statusClientClosed is recorded for a canceled generation (nginx's 499).
const statusClientClosed = 499

// writeAIError reports a generation failure. Its message and checks are
// safe for clients by construction; internal errors are reported without
// detail, and a canceled request gets no body because nobody is waiting
// for it.
func (h *handler) writeAIError(w http.ResponseWriter, r *http.Request, e *ai.Error) {
	if e.Kind == ai.KindCanceled {
		w.WriteHeader(statusClientClosed)
		return
	}
	m, ok := aiErrors[e.Kind]
	if !ok {
		writeErrorBody(w, http.StatusInternalServerError, "internal", "Something went wrong on the server. Check the server log for details.", nil)
		return
	}
	body := errorBody{Code: m.code, Message: e.Message, Checks: e.Checks}
	if e.Kind == ai.KindRateLimited && e.RetryAfter > 0 {
		secs := int((e.RetryAfter + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		body.RetryAfterSeconds = secs
	}
	writeJSON(w, m.status, errorEnvelope{Error: body})
}

// userMessage strips the sentinel prefix ("forbidden: ") from a wrapped error.
func userMessage(err, sentinel error) string {
	msg := err.Error()
	if i := strings.Index(msg, sentinel.Error()+": "); i >= 0 {
		msg = msg[:i] + msg[i+len(sentinel.Error())+2:]
	}
	if msg == "" {
		return sentinel.Error()
	}
	return strings.ToUpper(msg[:1]) + msg[1:]
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the connection.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (h *handler) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		h.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status,
			"actor", actor(r), "duration", time.Since(start).Round(time.Microsecond))
	})
}

func (h *handler) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				h.log.Error("panic", "method", r.Method, "path", r.URL.Path, "panic", v, "stack", string(debug.Stack()))
				writeErrorBody(w, http.StatusInternalServerError, "internal", "Something went wrong on the server.", nil)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
