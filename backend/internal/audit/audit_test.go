package audit

import (
	"encoding/json"
	"testing"
)

func TestEncodeMetadata(t *testing.T) {
	raw, err := encodeMetadata(nil)
	if err != nil {
		t.Fatalf("encodeMetadata(nil) error: %v", err)
	}
	if raw != nil {
		t.Errorf("encodeMetadata(nil) = %q, want nil slice", raw)
	}

	raw, err = encodeMetadata(map[string]any{"source": "customer_cancel", "amountPaise": int64(1000)})
	if err != nil {
		t.Fatalf("encodeMetadata(map) error: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal metadata: %v", err)
	}
	if decoded["source"] != "customer_cancel" || decoded["amountPaise"] != float64(1000) {
		t.Errorf("decoded metadata = %+v, want source/amountPaise", decoded)
	}

	if _, err := encodeMetadata(make(chan int)); err == nil {
		t.Errorf("encodeMetadata(chan) error = nil, want marshal error")
	}
}

func TestNewAuditID(t *testing.T) {
	first := newAuditID()
	second := newAuditID()
	if first == second {
		t.Errorf("newAuditID generated duplicate id %s", first)
	}
	if first.Version() != 7 {
		t.Errorf("newAuditID version = %d, want 7", first.Version())
	}
}
