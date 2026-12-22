package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileUploadDownloadDeleteAndReviewRunWithFile(t *testing.T) {
	tmpDir := t.TempDir()
	pdfPath := filepath.Join(tmpDir, "spec.pdf")
	pdfBytes := []byte("%PDF-1.7 hello world")
	if err := os.WriteFile(pdfPath, pdfBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	const fileID = "550e8400-e29b-41d4-a716-446655440000"
	const oldFileID = "660e8400-e29b-41d4-a716-446655440000"
	const recordID = "770e8400-e29b-41d4-a716-446655440000"
	var uploadedBytes []byte
	var gotEvalFileIDs []any
	var gotAddFileIDs, gotRemoveFileIDs []any
	var srvURL string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/files/uploads":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"file": map[string]any{"id": fileID, "filename": "spec.pdf", "status": "pending"},
				"upload": map[string]any{
					"method": "PUT",
					"url":    srvURL + "/gcs/staging/" + fileID,
					"headers": map[string]string{
						"Content-Type":               "application/pdf",
						"x-goog-if-generation-match": "0",
					},
				},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/gcs/staging/"+fileID:
			if r.Header.Get("x-goog-if-generation-match") != "0" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			uploadedBytes, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/files/"+fileID+"/complete":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"file": map[string]any{"id": fileID, "filename": "spec.pdf", "status": "ready"},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/files/"+fileID+"/download":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"file":        map[string]any{"id": fileID, "filename": "spec.pdf", "status": "ready"},
				"downloadUrl": srvURL + "/gcs/download/" + fileID,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/gcs/download/"+fileID:
			_, _ = w.Write(pdfBytes)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/reviews/run":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotEvalFileIDs, _ = body["fileIds"].([]any)
			_ = json.NewEncoder(w).Encode(map[string]any{"output": map[string]any{"content": "ok"}, "verifications": []any{}, "creditsConsumed": 1})
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/records/"+recordID:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotAddFileIDs, _ = body["addFileIds"].([]any)
			gotRemoveFileIDs, _ = body["removeFileIds"].([]any)
			_ = json.NewEncoder(w).Encode(map[string]any{"record": map[string]any{"id": recordID}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	t.Setenv("EPISMO_API_URL", srv.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", tmpDir)

	// 1. epismo file upload <path>
	var stdout, stderr strings.Builder
	if code := Main([]string{"file", "upload", pdfPath}, "test", strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("file upload exit %d: stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if string(uploadedBytes) != string(pdfBytes) {
		t.Fatalf("uploaded bytes = %q, want %q", uploadedBytes, pdfBytes)
	}

	// 2. epismo file download <id> --save-to <out>
	outPath := filepath.Join(tmpDir, "downloaded.pdf")
	stdout.Reset()
	stderr.Reset()
	if code := Main([]string{"file", "download", fileID, "--save-to", outPath}, "test", strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("file download exit %d: stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	saved, err := os.ReadFile(outPath)
	if err != nil || string(saved) != string(pdfBytes) {
		t.Fatalf("saved file = %q err=%v, want %q", saved, err, pdfBytes)
	}

	// 3. epismo review run --file <path>
	stdout.Reset()
	stderr.Reset()
	if code := Main([]string{"review", "run", "--file", pdfPath}, "test", strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("review run --file exit %d: stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if len(gotEvalFileIDs) != 1 || gotEvalFileIDs[0] != fileID {
		t.Fatalf("review run fileIds = %v, want [%s]", gotEvalFileIDs, fileID)
	}

	// 4. epismo record update <id> --add-file <path> --remove-file <oldId>
	stdout.Reset()
	stderr.Reset()
	if code := Main([]string{"record", "update", recordID, "--add-file", pdfPath, "--remove-file", oldFileID}, "test", strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("record update exit %d: stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if len(gotAddFileIDs) != 1 || gotAddFileIDs[0] != fileID {
		t.Fatalf("record update addFileIds = %v, want [%s]", gotAddFileIDs, fileID)
	}
	if len(gotRemoveFileIDs) != 1 || gotRemoveFileIDs[0] != oldFileID {
		t.Fatalf("record update removeFileIds = %v, want [%s]", gotRemoveFileIDs, oldFileID)
	}
}
