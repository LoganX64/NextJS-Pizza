package catalog

import (
	"strings"
	"testing"
)

func TestETagFor(t *testing.T) {
	body := []byte(`{"data":true}`)
	etag := etagFor(7, body)
	if !strings.HasPrefix(etag, `"7-`) || !strings.HasSuffix(etag, `"`) {
		t.Fatalf("etag %q must be strong quoted \"<version>-<hex>\"", etag)
	}
	inner := strings.Trim(etag, `"`)
	hexPart := strings.TrimPrefix(inner, "7-")
	if len(hexPart) != 16 {
		t.Fatalf("etag hex part %q must be 16 chars (first 8 sha256 bytes)", hexPart)
	}
	if etagFor(7, body) != etag {
		t.Error("etag must be deterministic for the same version+body")
	}
	if etagFor(8, body) == etag {
		t.Error("etag must change when catalog_version changes even with the same body")
	}
	if etagFor(7, []byte(`{"data":false}`)) == etag {
		t.Error("etag must change when the body changes")
	}
}

func TestIfNoneMatchMatches(t *testing.T) {
	etag := etagFor(3, []byte(`{}`))
	cases := []struct {
		name   string
		header string
		want   bool
	}{
		{"empty", "", false},
		{"exact", etag, true},
		{"weak prefix", "W/" + etag, true},
		{"list second weak", `"other", W/` + etag, true},
		{"list with spaces", `  "a" , ` + etag + ` , "b" `, true},
		{"star", "*", true},
		{"star in list", `"x", *`, true},
		{"no match", `"999-0000000000000000"`, false},
		{"other version", etagFor(4, []byte(`{}`)), false},
	}
	for _, tc := range cases {
		if got := ifNoneMatchMatches(tc.header, etag); got != tc.want {
			t.Errorf("%s: ifNoneMatchMatches(%q) = %v, want %v", tc.name, tc.header, got, tc.want)
		}
	}
}
