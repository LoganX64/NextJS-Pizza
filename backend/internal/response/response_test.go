package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func newTestContext() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/test", nil)
	c.Set(RequestIDContextKey, "req-123")
	return c, w
}

func TestOKEnvelope(t *testing.T) {
	c, w := newTestContext()
	OK(c, gin.H{"id": "abc"})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["id"] != "abc" {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
}

func TestCreatedEnvelope(t *testing.T) {
	c, w := newTestContext()
	Created(c, gin.H{"orderId": "o1"})
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", w.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["data"] == nil {
		t.Fatalf("missing data envelope: %s", w.Body.String())
	}
}

func TestErrorEnvelopeWithDetailsAndRequestID(t *testing.T) {
	c, w := newTestContext()
	Error(c, http.StatusBadRequest, CodeValidationError, "invalid input",
		Detail{Field: "email", Issue: "must be a valid email"},
	)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	var resp ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if resp.Error.Code != CodeValidationError || resp.Error.Message != "invalid input" {
		t.Fatalf("unexpected error: %+v", resp.Error)
	}
	if resp.Error.RequestID != "req-123" {
		t.Fatalf("requestId = %q, want req-123", resp.Error.RequestID)
	}
	if len(resp.Error.Details) != 1 || resp.Error.Details[0].Field != "email" || resp.Error.Details[0].Issue == "" {
		t.Fatalf("unexpected details: %+v", resp.Error.Details)
	}
}

func TestErrorEnvelopeFallsBackToResponseHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/test", nil)
	c.Writer.Header().Set(RequestIDHeader, "header-req")
	Error(c, http.StatusNotFound, CodeNotFound, "missing")

	var resp ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if resp.Error.RequestID != "header-req" {
		t.Fatalf("requestId = %q, want header-req", resp.Error.RequestID)
	}
}

func TestErrorEnvelopeOmitsEmptyDetailsAndRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/test", nil)
	Error(c, http.StatusInternalServerError, CodeInternalError, "boom")

	var body map[string]map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if _, exists := body["error"]["details"]; exists {
		t.Fatalf("details should be omitted: %s", w.Body.String())
	}
	if _, exists := body["error"]["requestId"]; exists {
		t.Fatalf("requestId should be omitted: %s", w.Body.String())
	}
}

func TestNoContent(t *testing.T) {
	c, w := newTestContext()
	NoContent(c)
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
	}
}
