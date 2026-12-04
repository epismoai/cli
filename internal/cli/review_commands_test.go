package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestCaseReportRequests(t *testing.T) {
	type request struct {
		method, path string
		body         map[string]any
	}
	var requests []request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{}
		if r.Body != nil {
			data, _ := io.ReadAll(r.Body)
			if len(data) > 0 {
				_ = json.Unmarshal(data, &body)
			}
		}
		requests = append(requests, request{r.Method, r.URL.Path, body})
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"report":{"id":"report-1","summary":"Evaluation summary"},"job":{"id":"job-1","status":"complete"}}`)
		} else {
			_, _ = io.WriteString(w, `{"job":{"id":"job-1","status":"queued"}}`)
		}
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	for _, args := range [][]string{
		{"review", "case", "get", "case-1"},
		{"review", "case", "run", "case-1", "--idempotency-key", "11111111-1111-4111-8111-111111111111"},
		{"review", "case", "act", "case-1", "--review-id", "report-1", "--proposal-id", "proposal-1", "--action", "create"},
		{"review", "case", "act", "case-1", "--review-id", "report-1", "--proposal-id", "proposal-1", "--action", "dismiss", "--feedback", "Not needed"},
		{"case", "review", "get", "case-1"},
		{"case", "review", "run", "case-1", "--idempotency-key", "11111111-1111-4111-8111-111111111111"},
		{"case", "review", "act", "case-1", "--review-id", "report-1", "--proposal-id", "proposal-1", "--action", "create"},
		{"case", "review", "act", "case-1", "--review-id", "report-1", "--proposal-id", "proposal-1", "--action", "dismiss", "--feedback", "Not needed"},
	} {
		var stdout, stderr bytes.Buffer
		if exit := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
			t.Fatalf("args=%v exit=%d stderr=%s", args, exit, stderr.String())
		}
	}

	if len(requests) != 8 {
		t.Fatalf("requests = %+v", requests)
	}

	for offset := 0; offset <= 4; offset += 4 {
		// 1. review case get
		if requests[offset+0].method != http.MethodGet || requests[offset+0].path != "/v1/cases/case-1/reviews" {
			t.Fatalf("Review get = %+v", requests[offset+0])
		}

		// 2. review case run
		if requests[offset+1].method != http.MethodPost || requests[offset+1].path != "/v1/cases/case-1/reviews" {
			t.Fatalf("Review generate = %+v", requests[offset+1])
		}
		if requests[offset+1].body["idempotencyKey"] != "11111111-1111-4111-8111-111111111111" {
			t.Fatalf("generate idempotencyKey = %+v", requests[offset+1].body)
		}

		// 3. review case act create
		if requests[offset+2].method != http.MethodPost || requests[offset+2].path != "/v1/cases/case-1/reviews/actions" {
			t.Fatalf("Review act create = %+v", requests[offset+2])
		}
		if requests[offset+2].body["reviewId"] != "report-1" || requests[offset+2].body["proposalId"] != "proposal-1" || requests[offset+2].body["action"] != "create" {
			t.Fatalf("act create body = %+v", requests[offset+2].body)
		}

		for _, index := range []int{offset + 2, offset + 3} {
			for key := range requests[index].body {
				if key != "reviewId" && key != "proposalId" && key != "action" && key != "feedback" {
					t.Fatalf("unexpected action field %q: %+v", key, requests[index].body)
				}
			}
		}

		// 4. review case act dismiss
		if requests[offset+3].method != http.MethodPost || requests[offset+3].path != "/v1/cases/case-1/reviews/actions" {
			t.Fatalf("Review act dismiss = %+v", requests[offset+3])
		}
		if requests[offset+3].body["action"] != "dismiss" || requests[offset+3].body["feedback"] != "Not needed" {
			t.Fatalf("act dismiss body = %+v", requests[offset+3].body)
		}
	}
}

func TestCaseReportHistoryRequests(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		path      string
		query     map[string]string
		response  string
		resultKey string
	}{
		{"history page", []string{"review", "case", "list", "case-1", "--page-size", "2", "--cursor", "older+/=?"}, "/v1/cases/case-1/reviews/history", map[string]string{"pageSize": "2", "cursor": "older+/=?"}, `{"reports":[{"id":"old","summary":"Past review"}],"nextCursor":"next"}`, "reports"},
		{"selected review", []string{"review", "case", "get", "case-1", "--review-id", "old-report"}, "/v1/cases/case-1/reviews", map[string]string{"reviewId": "old-report"}, `{"report":{"id":"old-report","content":"Full historical review"},"historical":true}`, "historical"},
		{"job status", []string{"review", "case", "get", "case-1", "--job-id", "job-1"}, "/v1/cases/case-1/reviews", map[string]string{"jobId": "job-1"}, `{"job":{"id":"job-1","status":"queued"}}`, "job"},
		{"case review history alias", []string{"case", "review", "list", "case-1", "--page-size", "2", "--cursor", "older+/=?"}, "/v1/cases/case-1/reviews/history", map[string]string{"pageSize": "2", "cursor": "older+/=?"}, `{"reports":[{"id":"old","summary":"Past review"}],"nextCursor":"next"}`, "reports"},
		{"case review get alias", []string{"case", "review", "get", "case-1", "--review-id", "old-report"}, "/v1/cases/case-1/reviews", map[string]string{"reviewId": "old-report"}, `{"report":{"id":"old-report","content":"Full historical review"},"historical":true}`, "historical"},
		{"case detail includes latest review", []string{"case", "get", "case-1"}, "/v1/cases/case-1", map[string]string{}, `{"case":{"id":"case-1"},"report":{"id":"latest","content":"Full latest review"},"reportJob":{"id":"job","status":"complete"}}`, "report"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodGet || r.URL.Path != tt.path {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("missing authorization")
				}
				if len(r.URL.Query()) != len(tt.query) {
					t.Errorf("query = %v", r.URL.Query())
				}
				for key, want := range tt.query {
					if r.URL.Query().Get(key) != want {
						t.Errorf("query %s = %q, want %q", key, r.URL.Query().Get(key), want)
					}
				}
				body, _ := io.ReadAll(r.Body)
				if len(body) != 0 {
					t.Errorf("GET body = %q", body)
				}
				_, _ = io.WriteString(w, tt.response)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			var stdout, stderr bytes.Buffer
			if exit := Main(tt.args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
			}
			var result map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result[tt.resultKey] == nil {
				t.Fatalf("missing %s in %s", tt.resultKey, stdout.String())
			}
			if tt.resultKey == "historical" && result["historical"] != true {
				t.Fatalf("historical marker lost: %s", stdout.String())
			}
			if calls != 1 {
				t.Fatalf("calls=%d; reads must not automatically fetch history or generate reviews", calls)
			}
		})
	}
}

func TestPersonalReportRequest(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/v1/me/reviews" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing authentication")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["idempotencyKey"] != "11111111-1111-4111-8111-111111111111" {
			t.Errorf("body=%v", body)
		}
		if _, ok := body["accessPrincipals"]; ok {
			t.Errorf("unexpected selection: %v", body)
		}
		_, _ = io.WriteString(w, `{"job":{"id":"job-1","status":"queued"},"historical":false}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := Main([]string{"review", "personal", "run", "--idempotency-key", "11111111-1111-4111-8111-111111111111"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	var result map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	job, _ := result["job"].(map[string]any)
	if job["id"] != "job-1" || job["status"] != "queued" || result["historical"] != false || result["report"] != nil {
		t.Fatalf("result=%s", stdout.String())
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestPersonalReportGetRequests(t *testing.T) {
	for _, test := range []struct {
		name, flag, field, id string
	}{
		{name: "latest"},
		{name: "saved review", flag: "--review-id", field: "reviewId", id: "report-1"},
		{name: "generation job", flag: "--job-id", field: "jobId", id: "job-1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodGet || r.URL.Path != "/v1/me/reviews" {
					t.Errorf("request: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("missing authentication")
				}
				if test.flag == "" {
					if len(r.URL.Query()) != 0 {
						t.Errorf("unexpected query: %s", r.URL.RawQuery)
					}
				} else if len(r.URL.Query()) != 1 || r.URL.Query().Get(test.field) != test.id {
					t.Errorf("query: %s", r.URL.RawQuery)
				}
				_, _ = io.WriteString(w, `{"report":{"id":"report-1","health":"unknown","summary":"Progress cannot be established from current evidence."},"job":{"id":"job-1","status":"complete"},"historical":false}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			args := []string{"review", "personal", "get"}
			if test.flag != "" {
				args = append(args, test.flag, test.id)
			}
			var stdout, stderr bytes.Buffer
			if exit := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
			}
			var result map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			report, _ := result["report"].(map[string]any)
			job, _ := result["job"].(map[string]any)
			if report["id"] != "report-1" || report["health"] != "unknown" || report["summary"] != "Progress cannot be established from current evidence." || report["verdict"] != nil || job["status"] != "complete" || result["historical"] != false {
				t.Fatalf("result=%s", stdout.String())
			}
			if calls != 1 {
				t.Fatalf("calls=%d; reads must not trigger generation or extra history requests", calls)
			}
		})
	}
}

func TestPersonalReportHistoryRequest(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != "/v1/me/reviews/history" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("pageSize") != "10" || r.URL.Query().Get("cursor") != "cursor-1" {
			t.Errorf("query: %s", r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, `{"reports":[{"id":"report-1","summary":"Personal summary"}],"nextCursor":"cursor-2"}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := Main([]string{"review", "personal", "list", "--page-size", "10", "--cursor", "cursor-1"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	var result map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	reports, _ := result["reports"].([]any)
	if len(reports) != 1 || result["next_cursor"] != "cursor-2" {
		t.Fatalf("result=%s", stdout.String())
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestPersonalReportActRequest(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/v1/reviews/report-1/actions" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["proposalId"] != "proposal-1" || body["action"] != "create" {
			t.Errorf("body=%v", body)
		}
		_, _ = io.WriteString(w, `{"report":{"id":"report-1","summary":"Personal summary"}}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := Main([]string{"review", "personal", "act", "report-1", "--proposal-id", "proposal-1", "--action", "create"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestTeamReportRequests(t *testing.T) {
	for _, tc := range []struct {
		verb, method, suffix string
		flags                []string
	}{
		{"run", http.MethodPost, "", []string{"--idempotency-key", "11111111-1111-4111-8111-111111111111"}},
		{"get", http.MethodGet, "", []string{"--job-id", "job-1"}},
		{"list", http.MethodGet, "/history", []string{"--page-size", "5", "--cursor", "older"}},
	} {
		t.Run(tc.verb, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != tc.method || r.URL.Path != "/v1/teams/team-1/reviews"+tc.suffix {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("missing authentication")
				}
				if tc.verb == "get" && r.URL.Query().Get("jobId") != "job-1" {
					t.Errorf("query=%s", r.URL.RawQuery)
				}
				if tc.verb == "list" && (r.URL.Query().Get("pageSize") != "5" || r.URL.Query().Get("cursor") != "older") {
					t.Errorf("query=%s", r.URL.RawQuery)
				}
				if tc.verb == "run" {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					if body["idempotencyKey"] != "11111111-1111-4111-8111-111111111111" {
						t.Errorf("body=%v", body)
					}
					w.WriteHeader(http.StatusAccepted)
				}
				_, _ = io.WriteString(w, `{"job":{"id":"job-1","status":"queued"},"historical":false}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			args := append([]string{"review", "team", tc.verb, "team-1"}, tc.flags...)
			var stdout, stderr bytes.Buffer
			if exit := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
			}
			if calls != 1 {
				t.Fatalf("calls=%d", calls)
			}
			var output map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &output); err != nil {
				t.Fatal(err)
			}
			job, _ := output["job"].(map[string]any)
			if job["id"] != "job-1" {
				t.Errorf("output=%v", output)
			}
		})
	}
}

func TestTeamReportActRequest(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/v1/reviews/report-1/actions" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["proposalId"] != "proposal-1" || body["action"] != "create" {
			t.Errorf("body=%v", body)
		}
		_, _ = io.WriteString(w, `{"report":{"id":"report-1","summary":"Team summary"}}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := Main([]string{"review", "team", "act", "report-1", "--proposal-id", "proposal-1", "--action", "create"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestReportDeleteUsesSharedEndpoint(t *testing.T) {
	var method, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"review", "delete", "report-1", "--yes"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if method != http.MethodDelete || path != "/v1/reviews/report-1" {
		t.Fatalf("request: %s %s", method, path)
	}
}

func TestReportListPreservesDeletedHistory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"reports":[{"id":"deleted-report","deletedAt":"2026-11-10T00:00:00Z","summary":"","health":""}]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	for _, args := range [][]string{{"review", "case", "list", "case-1"}, {"review", "personal", "list"}, {"review", "team", "list", "team-1"}} {
		var stdout, stderr bytes.Buffer
		if exit := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 || !strings.Contains(stdout.String(), "deleted_at") {
			t.Fatalf("args=%v exit=%d stdout=%s stderr=%s", args, exit, stdout.String(), stderr.String())
		}
	}
}

func TestReportGenerationInstructionsAndPlaybook(t *testing.T) {
	for _, args := range [][]string{
		{"review", "case", "run", "case-1"},
		{"review", "personal", "run"},
		{"review", "team", "run", "team-1"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var body map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				_, _ = io.WriteString(w, `{"job":{"status":"queued"}}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			args = append(args, "--instructions", "Check the release requirements", "--playbook-id", "22222222-2222-4222-8222-222222222222", "--idempotency-key", "11111111-1111-4111-8111-111111111111")
			var stdout, stderr bytes.Buffer
			if exit := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
			}
			if body["instructions"] != "Check the release requirements" || body["playbookId"] != "22222222-2222-4222-8222-222222222222" {
				t.Fatalf("body = %+v", body)
			}
		})
	}
}

func TestReviewFeedbackRequests(t *testing.T) {
	tests := []struct {
		name               string
		args               []string
		method, path, body string
	}{
		{"create", []string{"review", "feedback", "create", "report-1", "--idempotency-key", "11111111-1111-4111-8111-111111111111", "--content", "Missing evidence", "--verification-id", "verification-1"}, http.MethodPost, "/v1/reviews/report-1/feedback", `{"content":"Missing evidence","idempotencyKey":"11111111-1111-4111-8111-111111111111","verificationId":"verification-1"}`},
		{"list", []string{"review", "feedback", "list", "report-1"}, http.MethodGet, "/v1/reviews/report-1/feedback", ""},
		{"delete", []string{"review", "feedback", "delete", "report-1", "feedback-1", "--yes"}, http.MethodDelete, "/v1/reviews/report-1/feedback/feedback-1", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			called := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called++
				if r.Method != tc.method || r.URL.Path != tc.path {
					t.Errorf("request %s %s", r.Method, r.URL.Path)
				}

				if r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("missing authentication")
				}
				body, _ := io.ReadAll(r.Body)
				if tc.body == "" && len(body) != 0 {
					t.Errorf("unexpected body: %s", body)
				}
				if tc.body != "" {
					var actual, expected map[string]any
					if json.Unmarshal(body, &actual) != nil || json.Unmarshal([]byte(tc.body), &expected) != nil || !reflect.DeepEqual(actual, expected) {
						t.Errorf("body = %s", body)
					}
				}
				_, _ = io.WriteString(w, `{}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			var stdout, stderr bytes.Buffer
			if exit := Main(tc.args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
			}
			if called != 1 {
				t.Fatalf("calls=%d", called)
			}
		})
	}
}

func TestReportFeedbackCreateGeneratesRetryKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		key, _ := body["idempotencyKey"].(string)
		if !uuidPattern.MatchString(key) {
			t.Fatalf("invalid generated retry key: %q", key)
		}
		if _, present := body["id"]; present {
			t.Fatalf("caller-supplied feedback ID: %v", body)
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"review", "feedback", "create", "report-1", "--content", "Correction"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if exit := Main([]string{"review", "feedback", "create", "report-1", "--id", "chosen", "--content", "Correction"}, "test", strings.NewReader(""), &stdout, &stderr); exit == 0 {
		t.Fatal("--id should not be accepted")
	}
}

func TestMutationNetworkFailureIncludesRetryKey(t *testing.T) {
	for _, args := range [][]string{
		{"review", "feedback", "create", "report-1", "--content", "Correction"},
		{"case", "start", "--title", "Example"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			requestKeys := make(chan string, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				requestKey, _ := body["idempotencyKey"].(string)
				requestKeys <- requestKey
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				_ = conn.Close()
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			var stdout, stderr bytes.Buffer
			if exit := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exit == 0 {
				t.Fatal("expected network error")
			}
			requestKey := <-requestKeys
			if !uuidPattern.MatchString(requestKey) || !strings.Contains(stderr.String(), requestKey) {
				t.Fatalf("key %q missing from error %s", requestKey, stderr.String())
			}
		})
	}
}

func TestReportCancelRequest(t *testing.T) {
	var method, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		_, _ = io.WriteString(w, `{"job":{"id":"job-1","status":"cancelled","errorCode":"cancelled"}}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"review", "cancel", "job-1"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if method != http.MethodPost || path != "/v1/reviews/jobs/job-1/cancel" {
		t.Fatalf("got %s %s", method, path)
	}
	if !strings.Contains(stdout.String(), `"cancelled"`) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestReportScheduleAndWatchRequests(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		method, path string
		body         map[string]any
	}{
		{
			name:   "personal schedule set",
			args:   []string{"review", "personal", "schedule", "set", "--weekdays", "mon,wed,fri", "--times", "09:00,18:00", "--timezone", "UTC", "--instructions", "Focus on blockers", "--playbook-id", "22222222-2222-4222-8222-222222222222"},
			method: http.MethodPut,
			path:   "/v1/me/reviews/schedule",
			body: map[string]any{
				"weekdays":     []any{"mon", "wed", "fri"},
				"times":        []any{"09:00", "18:00"},
				"timezone":     "UTC",
				"instructions": "Focus on blockers",
				"playbookId":   "22222222-2222-4222-8222-222222222222",
			},
		},
		{
			name:   "team schedule set",
			args:   []string{"review", "team", "schedule", "set", "team-1", "--weekdays", "1,5", "--times", "09:00", "--timezone", "Asia/Tokyo", "--instructions", "Summarize risks"},
			method: http.MethodPut,
			path:   "/v1/teams/team-1/reviews/schedule",
			body: map[string]any{
				"weekdays":     []any{"1", "5"},
				"times":        []any{"09:00"},
				"timezone":     "Asia/Tokyo",
				"instructions": "Summarize risks",
			},
		},
		{
			name:   "personal watch set",
			args:   []string{"review", "personal", "watch", "set", "--watching=true"},
			method: http.MethodPut,
			path:   "/v1/me/reviews/watch",
			body:   map[string]any{"watching": true},
		},
		{
			name:   "team watch set",
			args:   []string{"review", "team", "watch", "set", "team-1", "--watching=false"},
			method: http.MethodPut,
			path:   "/v1/teams/team-1/reviews/watch",
			body:   map[string]any{"watching": false},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			var gotBody map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Error(err)
				}
				_, _ = io.WriteString(w, `{}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

			var stdout, stderr bytes.Buffer
			if exit := Main(tc.args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
			}
			if gotMethod != tc.method || gotPath != tc.path {
				t.Fatalf("got %s %s, want %s %s", gotMethod, gotPath, tc.method, tc.path)
			}
			if !reflect.DeepEqual(gotBody, tc.body) {
				t.Fatalf("got body %#v, want %#v", gotBody, tc.body)
			}
		})
	}
}

func TestReviewActReopen(t *testing.T) {
	tests := []struct {
		name string
		args []string
		path string
		body map[string]any
	}{
		{
			name: "case act reopen",
			args: []string{"review", "case", "act", "case-1", "--review-id", "report-1", "--proposal-id", "proposal-1", "--action", "reopen"},
			path: "/v1/cases/case-1/reviews/actions",
			body: map[string]any{"reviewId": "report-1", "proposalId": "proposal-1", "action": "reopen"},
		},
		{
			name: "personal act reopen",
			args: []string{"review", "personal", "act", "report-1", "--proposal-id", "proposal-1", "--action", "reopen"},
			path: "/v1/reviews/report-1/actions",
			body: map[string]any{"proposalId": "proposal-1", "action": "reopen"},
		},
		{
			name: "team act reopen",
			args: []string{"review", "team", "act", "report-1", "--proposal-id", "proposal-1", "--action", "reopen"},
			path: "/v1/reviews/report-1/actions",
			body: map[string]any{"proposalId": "proposal-1", "action": "reopen"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			var gotBody map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Error(err)
				}
				_, _ = io.WriteString(w, `{"report":{"id":"report-1"}}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

			var stdout, stderr bytes.Buffer
			if exit := Main(tc.args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
			}
			if gotMethod != http.MethodPost || gotPath != tc.path {
				t.Fatalf("got %s %s, want POST %s", gotMethod, gotPath, tc.path)
			}
			if !reflect.DeepEqual(gotBody, tc.body) {
				t.Fatalf("got body %#v, want %#v", gotBody, tc.body)
			}
		})
	}
}
