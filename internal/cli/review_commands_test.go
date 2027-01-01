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

func TestCaseReviewHistoryRequests(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		path      string
		query     map[string]string
		response  string
		resultKey string
	}{
		{"history page", []string{"review", "list", "--case-id", "case-1", "--page-size", "2", "--cursor", "older+/=?"}, "/v1/reviews", map[string]string{"caseId": "case-1", "pageSize": "2", "cursor": "older+/=?"}, `{"reviews":[{"id":"old","summary":"Past review"}],"nextCursor":"next"}`, "reviews"},
		{"selected review", []string{"review", "get", "--review-id", "old-review"}, "/v1/reviews/old-review", nil, `{"review":{"id":"old-review","content":"Full historical review"},"historical":true}`, "historical"},
		{"job status", []string{"review", "job", "get", "job-1"}, "/v1/reviews/jobs/job-1", nil, `{"job":{"id":"job-1","status":"queued"}}`, "job"},
		{"case detail includes latest review", []string{"case", "get", "case-1"}, "/v1/cases/case-1", map[string]string{}, `{"case":{"id":"case-1"},"review":{"id":"latest","content":"Full latest review"},"reviewJob":{"id":"job","status":"complete"}}`, "review"},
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

func TestPersonalReviewRequest(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/v1/reviews/jobs" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing authentication")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["personal"] != true || body["idempotencyKey"] != "11111111-1111-4111-8111-111111111111" {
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
	exit := Main([]string{"review", "job", "create", "--personal", "--idempotency-key", "11111111-1111-4111-8111-111111111111"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	var result map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	job, _ := result["job"].(map[string]any)
	if job["id"] != "job-1" || job["status"] != "queued" || result["historical"] != false || result["review"] != nil {
		t.Fatalf("result=%s", stdout.String())
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestPersonalReviewGetRequests(t *testing.T) {
	for _, test := range []struct {
		name, flag, id, path string
	}{
		{name: "latest", path: "/v1/reviews/latest"},
		{name: "saved review", flag: "--review-id", id: "review-1", path: "/v1/reviews/review-1"},
		{name: "generation job", flag: "--job-id", id: "job-1", path: "/v1/reviews/jobs/job-1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodGet || r.URL.Path != test.path {
					t.Errorf("request: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("missing authentication")
				}
				if test.flag == "" {
					if len(r.URL.Query()) != 1 || r.URL.Query().Get("personal") != "true" {
						t.Errorf("unexpected query: %s", r.URL.RawQuery)
					}
				} else if r.URL.RawQuery != "" {
					t.Errorf("query: %s", r.URL.RawQuery)
				}
				_, _ = io.WriteString(w, `{"review":{"id":"review-1","health":"unknown","summary":"Progress cannot be established from current evidence."},"job":{"id":"job-1","status":"complete"},"historical":false}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			args := []string{"review", "get"}
			if test.flag == "--job-id" {
				args = []string{"review", "job", "get", test.id}
			} else if test.flag == "" {
				args = append(args, "--personal")
			} else {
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
			review, _ := result["review"].(map[string]any)
			job, _ := result["job"].(map[string]any)
			if review["id"] != "review-1" || review["health"] != "unknown" || review["summary"] != "Progress cannot be established from current evidence." || review["verdict"] != nil || job["status"] != "complete" || result["historical"] != false {
				t.Fatalf("result=%s", stdout.String())
			}
			if calls != 1 {
				t.Fatalf("calls=%d; reads must not trigger generation or extra history requests", calls)
			}
		})
	}
}

func TestPersonalReviewHistoryRequest(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != "/v1/reviews" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("personal") != "true" || r.URL.Query().Get("pageSize") != "10" || r.URL.Query().Get("cursor") != "cursor-1" {
			t.Errorf("query: %s", r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, `{"reviews":[{"id":"review-1","summary":"Personal summary"}],"nextCursor":"cursor-2"}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := Main([]string{"review", "list", "--personal", "--page-size", "10", "--cursor", "cursor-1"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	var result map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	reviews, _ := result["reviews"].([]any)
	if len(reviews) != 1 || result["nextCursor"] != "cursor-2" {
		t.Fatalf("result=%s", stdout.String())
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestPersonalReviewActRequest(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/v1/reviews/review-1/actions" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["proposalId"] != "proposal-1" || body["action"] != "create" {
			t.Errorf("body=%v", body)
		}
		_, _ = io.WriteString(w, `{"review":{"id":"review-1","summary":"Personal summary"}}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := Main([]string{"review", "act", "review-1", "--proposal-id", "proposal-1", "--action", "create"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestTeamReviewRequests(t *testing.T) {
	for _, tc := range []struct {
		name, method, suffix string
		cmd                  []string
		flags                []string
	}{
		{"job create", http.MethodPost, "/jobs", []string{"review", "job", "create"}, []string{"--idempotency-key", "11111111-1111-4111-8111-111111111111"}},
		{"job get", http.MethodGet, "/jobs/job-1", []string{"review", "job", "get"}, []string{"job-1"}},
		{"list", http.MethodGet, "", []string{"review", "list"}, []string{"--page-size", "5", "--cursor", "older"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != tc.method || r.URL.Path != "/v1/reviews"+tc.suffix {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("missing authentication")
				}
				if tc.name == "job get" && r.URL.RawQuery != "" {
					t.Errorf("query=%s", r.URL.RawQuery)
				}
				if tc.name == "list" && (r.URL.Query().Get("caseId") != "case-1" || r.URL.Query().Get("pageSize") != "5" || r.URL.Query().Get("cursor") != "older") {
					t.Errorf("query=%s", r.URL.RawQuery)
				}
				if tc.name == "job create" {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					if body["caseId"] != "case-1" || body["idempotencyKey"] != "11111111-1111-4111-8111-111111111111" {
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
			args := append([]string(nil), tc.cmd...)
			if tc.name != "job get" {
				args = append(args, "--case-id", "case-1")
			}
			args = append(args, tc.flags...)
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

func TestReviewDeleteUsesSharedEndpoint(t *testing.T) {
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
	if exit := Main([]string{"review", "delete", "review-1", "--yes"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if method != http.MethodDelete || path != "/v1/reviews/review-1" {
		t.Fatalf("request: %s %s", method, path)
	}
}

func TestReviewListPreservesDeletedHistory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"reviews":[{"id":"deleted-review","deletedAt":"2026-11-10T00:00:00Z","summary":"","health":""}]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	for _, args := range [][]string{{"review", "list", "--case-id", "case-1"}, {"review", "list", "--personal"}} {
		var stdout, stderr bytes.Buffer
		if exit := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 || !strings.Contains(stdout.String(), "deletedAt") {
			t.Fatalf("args=%v exit=%d stdout=%s stderr=%s", args, exit, stdout.String(), stderr.String())
		}
	}
}

func TestReviewGenerationInstructionsAndPlaybook(t *testing.T) {
	for _, args := range [][]string{
		{"review", "job", "create", "--case-id", "case-1"},
		{"review", "job", "create", "--personal"},
		{"review", "job", "create", "--text", "Draft proposal"},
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
		{"create", []string{"review", "feedback", "create", "review-1", "--idempotency-key", "11111111-1111-4111-8111-111111111111", "--content", "Missing evidence", "--verification-id", "verification-1"}, http.MethodPost, "/v1/reviews/review-1/feedback", `{"content":"Missing evidence","idempotencyKey":"11111111-1111-4111-8111-111111111111","verificationId":"verification-1"}`},
		{"rate", []string{"review", "feedback", "create", "review-1", "--idempotency-key", "11111111-1111-4111-8111-111111111111", "--verdict", "correct"}, http.MethodPost, "/v1/reviews/review-1/feedback", `{"verdict":"correct","idempotencyKey":"11111111-1111-4111-8111-111111111111"}`},
		{"list", []string{"review", "feedback", "list", "review-1"}, http.MethodGet, "/v1/reviews/review-1/feedback", ""},
		{"delete", []string{"review", "feedback", "delete", "review-1", "feedback-1", "--yes"}, http.MethodDelete, "/v1/reviews/review-1/feedback/feedback-1", ""},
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

func TestReviewFeedbackCreateGeneratesRetryKey(t *testing.T) {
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
	if exit := Main([]string{"review", "feedback", "create", "review-1", "--content", "Correction"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if exit := Main([]string{"review", "feedback", "create", "review-1"}, "test", strings.NewReader(""), &stdout, &stderr); exit == 0 {
		t.Fatal("feedback needs content or a verdict")
	}
	if exit := Main([]string{"review", "feedback", "create", "review-1", "--id", "chosen", "--content", "Correction"}, "test", strings.NewReader(""), &stdout, &stderr); exit == 0 {
		t.Fatal("--id should not be accepted")
	}
}

func TestMutationNetworkFailureIncludesRetryKey(t *testing.T) {
	for _, args := range [][]string{
		{"review", "feedback", "create", "review-1", "--content", "Correction"},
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

func TestReviewCancelRequest(t *testing.T) {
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
	if exit := Main([]string{"review", "job", "cancel", "job-1"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	if method != http.MethodPost || path != "/v1/reviews/jobs/job-1/cancel" {
		t.Fatalf("got %s %s", method, path)
	}
	if !strings.Contains(stdout.String(), `"cancelled"`) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestReviewScheduleAndWatchRequests(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		method, path string
		body         map[string]any
	}{
		{
			name:   "personal schedule set",
			args:   []string{"review", "schedule", "set", "--personal", "--weekdays", "mon,wed,fri", "--times", "09:00,18:00", "--timezone", "UTC", "--instructions", "Focus on blockers", "--playbook-id", "22222222-2222-4222-8222-222222222222"},
			method: http.MethodPut,
			path:   "/v1/reviews/schedule",
			body: map[string]any{
				"personal":     true,
				"weekdays":     []any{"mon", "wed", "fri"},
				"times":        []any{"09:00", "18:00"},
				"timezone":     "UTC",
				"instructions": "Focus on blockers",
				"playbookId":   "22222222-2222-4222-8222-222222222222",
			},
		},
		{
			name:   "case schedule set",
			args:   []string{"review", "schedule", "set", "--case-id", "case-1", "--weekdays", "1,5", "--times", "09:00", "--timezone", "Asia/Tokyo", "--instructions", "Summarize risks"},
			method: http.MethodPut,
			path:   "/v1/reviews/schedule",
			body: map[string]any{
				"caseId":       "case-1",
				"weekdays":     []any{"1", "5"},
				"times":        []any{"09:00"},
				"timezone":     "Asia/Tokyo",
				"instructions": "Summarize risks",
			},
		},
		{
			name:   "personal watch set",
			args:   []string{"review", "watch", "set", "--personal", "--watching=true"},
			method: http.MethodPut,
			path:   "/v1/reviews/watch",
			body:   map[string]any{"personal": true, "watching": true},
		},
		{
			name:   "case watch set",
			args:   []string{"review", "watch", "set", "--case-id", "case-1", "--watching=false"},
			method: http.MethodPut,
			path:   "/v1/reviews/watch",
			body:   map[string]any{"caseId": "case-1", "watching": false},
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

func TestUnifiedReviewRequests(t *testing.T) {
	tests := []struct {
		name, method, path, query string
		args                      []string
		body                      map[string]any
	}{
		{"poll", http.MethodGet, "/v1/reviews/jobs/job-1", "", []string{"job", "get", "job-1"}, nil},
		{"saved", http.MethodGet, "/v1/reviews/review-1", "", []string{"get", "--review-id", "review-1"}, nil},
		{"saved from JSON", http.MethodGet, "/v1/reviews/review-1", "", []string{"get", "--request", `{"reviewId":"review-1"}`}, nil},
		{"personal latest", http.MethodGet, "/v1/reviews/latest", "personal=true", []string{"get", "--personal"}, nil},
		{"saved with previous", http.MethodGet, "/v1/reviews/review-1", "includePrevious=true", []string{"get", "--review-id", "review-1", "--include-previous"}, nil},
		{"latest with previous", http.MethodGet, "/v1/reviews/latest", "includePrevious=true&personal=true", []string{"get", "--personal", "--include-previous"}, nil},
		{"all history", http.MethodGet, "/v1/reviews", "", []string{"list"}, nil},
		{"case history", http.MethodGet, "/v1/reviews", "caseId=case-1&pageSize=20", []string{"list", "--case-id", "case-1", "--page-size", "20"}, nil},
		{"personal generation", http.MethodPost, "/v1/reviews/jobs", "", []string{"job", "create", "--personal", "--idempotency-key", "11111111-1111-4111-8111-111111111111"}, map[string]any{"personal": true, "idempotencyKey": "11111111-1111-4111-8111-111111111111"}},
		{"direct generation", http.MethodPost, "/v1/reviews/jobs", "", []string{"job", "create", "--text", "Check draft", "--previous-review-id", "review-0", "--idempotency-key", "11111111-1111-4111-8111-111111111111"}, map[string]any{"subject": map[string]any{"type": "direct"}, "text": "Check draft", "previousReviewId": "review-0", "idempotencyKey": "11111111-1111-4111-8111-111111111111"}},
		{"case proposal", http.MethodPost, "/v1/reviews/review-1/actions", "", []string{"act", "review-1", "--proposal-id", "proposal-1", "--action", "reopen"}, map[string]any{"proposalId": "proposal-1", "action": "reopen"}},
		{"case schedule", http.MethodGet, "/v1/reviews/schedule", "caseId=case-1", []string{"schedule", "get", "--case-id", "case-1"}, nil},
		{"personal schedule delete", http.MethodDelete, "/v1/reviews/schedule", "personal=true", []string{"schedule", "delete", "--personal"}, nil},
		{"case watch", http.MethodPut, "/v1/reviews/watch", "", []string{"watch", "set", "--case-id", "case-1", "--watching=false"}, map[string]any{"caseId": "case-1", "watching": false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != tt.method || r.URL.Path != tt.path || r.URL.Query().Encode() != tt.query {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
				}
				if tt.body != nil {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !reflect.DeepEqual(body, tt.body) {
						t.Errorf("body = %v, error = %v, want %v", body, err, tt.body)
					}
				}
				_, _ = io.WriteString(w, "{}")
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

			var stdout, stderr bytes.Buffer
			if exit := Main(append([]string{"review"}, tt.args...), "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
			}
		})
	}
}

func TestRunReviewSpaceAndPlaybook(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/reviews/run" || r.Method != http.MethodPost {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		_, _ = io.WriteString(w, `{"output":{"content":"ok"},"verifications":[{"id":"11111111-1111-4111-8111-111111111111","condition":"Ready","origin":"stated","status":"passed","summary":"Done","evidence":[],"dependency":{"rule":"all","childIds":["22222222-2222-4222-8222-222222222222"]},"previousStatus":"unknown"}],"creditsConsumed":1}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	playbookID := "33333333-3333-4333-8333-333333333333"
	var stdout, stderr bytes.Buffer
	code := Main([]string{"review", "run", "--request", `{"context":{}}`, "--space-id", "me", "--playbook-id", playbookID}, "test", strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr.String())
	}
	if body["spaceId"] != "me" || body["playbookId"] != playbookID {
		t.Fatalf("body=%v", body)
	}
	if _, hasIdem := body["idempotencyKey"]; hasIdem {
		t.Fatalf("unexpected idempotencyKey in run body=%v", body)
	}
	if !strings.Contains(stdout.String(), `"dependency"`) || !strings.Contains(stdout.String(), `"previousStatus"`) {
		t.Fatalf("expected dependency and previousStatus in stdout=%s", stdout.String())
	}
}
