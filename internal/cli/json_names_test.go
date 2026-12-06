package cli

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestPrintJSONPreservesCamelCaseAndUserKeys(t *testing.T) {
	input := map[string]any{
		"currentWorkspace": map[string]any{
			"accountId":   "account-1",
			"checkoutUrl": "https://example.com",
		},
		"input": map[string]any{
			"customer_name": "Acme",
			"requestId":     "req-1",
		},
		"items": []any{map[string]any{"createdAt": "now"}},
	}
	var output bytes.Buffer
	if err := printJSON(&output, input); err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(output.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, input) {
		t.Fatalf("decoded = %#v, want %#v", decoded, input)
	}
}
