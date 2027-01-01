package cli

import "net/http"

func reviewCommands() []*command {
	remove := apiOperation("review delete", "delete a Case, Personal, or standalone review by review ID; existing decisions and created work remain", []string{"review-id"}, http.MethodDelete, func(i invocation) string { return "/v1/reviews/" + escaped(i.positional(0)) }, requestQuery, false)
	remove.Safety.Confirmation = true
	cancelJob := apiOperation("review job cancel", "cancel a queued or running Case, Personal, or standalone review generation job by job ID", []string{"job-id"}, http.MethodPost, func(i invocation) string { return "/v1/reviews/jobs/" + escaped(i.positional(0)) + "/cancel" }, requestNone, false)
	getJob := apiOperation("review job get", "poll a Case, Personal, or standalone review generation job by job ID for free", []string{"job-id"}, http.MethodGet, func(i invocation) string { return "/v1/reviews/jobs/" + escaped(i.positional(0)) }, requestNone, false)
	scheduleOptions := func() []optionSpec {
		return []optionSpec{
			requiredOption(csv("--weekdays", "weekdays", "comma-separated days of week (0=Sunday..6=Saturday or sun..sat, for example mon,wed,fri)")),
			requiredOption(csv("--times", "times", "comma-separated 24-hour times in 30-minute increments (for example 09:00,12:00,15:00,18:00)")),
			requiredOption(str("--timezone", "timezone", "IANA timezone identifier (for example Asia/Tokyo or UTC)")),
			str("--instructions", "instructions", "optional review guidance (omitting or passing an empty value clears saved instructions)"),
			str("--playbook-id", "playbookId", "optional Playbook UUID used as the evaluation rubric (omitting or passing an empty value clears saved playbook)"),
		}
	}
	feedbackEndpoint := func(i invocation) string { return "/v1/reviews/" + escaped(i.positional(0)) + "/feedback" }
	feedbackCreate := apiOperation("review feedback create", "rate or comment on a saved review or verification, one entry each; reuse --idempotency-key when retrying", []string{"review-id"}, http.MethodPost, feedbackEndpoint, requestBody, true,
		requiredOptionUnless(str("--content", "content", "feedback text (up to 8,000 characters); also required with --verdict missed"), "--verdict"),
		choice("--verdict", "verdict", "rating: correct, incorrect, or missed for something the whole review left out", "correct", "incorrect", "missed"),
		str("--verification-id", "verificationId", "optional verification UUID in this review"))
	feedbackList := apiOperation("review feedback list", "list feedback on a saved review", []string{"review-id"}, http.MethodGet, feedbackEndpoint, requestQuery, false)
	feedbackDelete := apiOperation("review feedback delete", "delete your own feedback comment from a saved review", []string{"review-id", "feedback-id"}, http.MethodDelete, func(i invocation) string {
		return "/v1/reviews/" + escaped(i.positional(0)) + "/feedback/" + escaped(i.positional(1))
	}, requestNone, false)
	target := []optionSpec{
		boolOption("--personal", "personal", "your own review in the active workspace or personal account"),
		str("--case-id", "caseId", "case UUID"),
	}
	schedule := staticEndpoint("/v1/reviews/schedule")
	watch := staticEndpoint("/v1/reviews/watch")
	getReview := &command{
		Path:    "review get",
		Summary: "get a saved review by ID or read the latest review for one target",
		Options: append(append([]optionSpec(nil), target...),
			str("--review-id", "reviewId", "saved review UUID"),
			boolOption("--include-previous", "includePrevious", "also return the immediately preceding saved review, when available")),
		Input: &inputSpec{Help: "selector JSON object, @file, or - for stdin"},
		Run:   getSavedReview,
	}
	listReviews := apiOperation("review list", "list readable review summaries, optionally filtered by a target", nil,
		http.MethodGet, staticEndpoint("/v1/reviews"), requestQuery, false, append(pagingOptions(), target...)...)
	createJob := &command{
		Path:    "review job create",
		Summary: "queue a saved review job for a personal, case, or standalone target and return its job ID",
		Options: append(append([]optionSpec(nil), target...),
			str("--text", "text", "direct text content to review (creates a saved direct review)"),
			csv("--file", "_files", "comma-separated local file paths or uploaded file UUIDs for a direct review"),
			str("--memory-space-id", "memorySpaceId", "optional Space UUID or me for read-only Memory, Findings, Playbook, and Case context on a direct review"),
			str("--previous-review-id", "previousReviewId", "optional previous direct review UUID to chain on rerun"),
			str("--instructions", "instructions", "optional supplementary review guidance"),
			str("--playbook-id", "playbookId", "optional Playbook UUID used as the rubric")),
		Input:  &inputSpec{Help: "request JSON object, @file, or - for stdin"},
		Safety: commandSafety{DryRun: true, IdempotencyKey: true},
		Run: func(a *app, inv invocation) (any, error) {
			payload, err := inv.payload(a)
			if err != nil {
				return nil, err
			}
			ctx, err := a.context()
			if err != nil {
				return nil, err
			}
			if _, hasFiles := payload["_files"]; hasFiles {
				if err := resolveFileInputs(a, ctx, payload); err != nil {
					return nil, err
				}
			}
			hasTarget := payload["personal"] == true || payload["personal"] == "true" ||
				payload["caseId"] != nil || payload["subject"] != nil
			if !hasTarget && (stringField(payload, "text") != "" || payload["fileIds"] != nil) {
				payload["subject"] = map[string]any{"type": "direct"}
			}
			return a.client.request(http.MethodPost, withWorkspace("/v1/reviews/jobs", ctx.Workspace), ctx.Auth.AccessToken, payload)
		},
	}
	runReview := &command{
		Path:    "review run",
		Summary: "synchronously run the Review Agent over caller-supplied context or attached files without saving a review or updating memory, findings, or case state",
		Options: []optionSpec{
			str("--instructions", "instructions", "optional review guidance"),
			str("--rubric", "rubric", "optional natural-language rubric"),
			str("--model", "model", "optional model selector"),
			str("--playbook-id", "playbookId", "optional authorized Playbook UUID whose latest version supplies evaluation criteria (rubric)"),
			str("--space-id", "spaceId", "optional authorized Space UUID or me for read-only Memory, Findings, Playbook, and Case search"),
			csv("--file", "_files", "comma-separated local file paths or uploaded file UUIDs to inspect as multimodal evidence (Gemini models only)"),
		},
		Input:  &inputSpec{Help: "request JSON object, @file, or - for stdin"},
		Safety: commandSafety{DryRun: true},
		Run: func(a *app, inv invocation) (any, error) {
			payload, err := inv.payload(a)
			if err != nil {
				return nil, err
			}
			ctx, err := a.context()
			if err != nil {
				return nil, err
			}
			if err := resolveFileInputs(a, ctx, payload); err != nil {
				return nil, err
			}
			return a.client.request(http.MethodPost, withWorkspace("/v1/reviews/run", ctx.Workspace), ctx.Auth.AccessToken, payload)
		},
	}
	actOnReview := apiOperation("review act", "act on a saved proposal after reading it in full", []string{"review-id"}, http.MethodPost, func(i invocation) string {
		return "/v1/reviews/" + escaped(i.positional(0)) + "/actions"
	}, requestBody, false,
		requiredOption(str("--proposal-id", "proposalId", "proposal UUID within the review")),
		requiredOption(choice("--action", "action", "action to take", "create", "dismiss", "reopen")),
		str("--feedback", "feedback", "optional dismissal feedback"))
	return []*command{
		getReview, listReviews, runReview, actOnReview,
		createJob, getJob, cancelJob,
		apiOperation("review schedule get", "read a personal or case review schedule", nil, http.MethodGet, schedule, requestQuery, false, target...),
		apiOperation("review schedule set", "create or update a personal or case review schedule", nil, http.MethodPut, schedule, requestBody, false, append(scheduleOptions(), target...)...),
		apiOperation("review schedule delete", "delete a personal or case review schedule", nil, http.MethodDelete, schedule, requestQuery, false, target...),
		apiOperation("review watch get", "read your notification subscription for a personal or case review", nil, http.MethodGet, watch, requestQuery, false, target...),
		apiOperation("review watch set", "change your notification subscription for a personal or case review", nil, http.MethodPut, watch, requestBody, false, append(append([]optionSpec(nil), target...),
			requiredOption(boolOption("--watching", "watching", "true to receive notifications, false to opt out")))...),
		feedbackCreate, feedbackList, feedbackDelete,
		remove,
	}
}

func getSavedReview(a *app, inv invocation) (any, error) {
	payload, err := inv.payload(a)
	if err != nil {
		return nil, err
	}
	reviewID := stringField(payload, "reviewId")
	hasTarget := payload["personal"] == true || payload["personal"] == "true" ||
		payload["caseId"] != nil || payload["subject"] != nil
	if reviewID != "" && hasTarget {
		return nil, &Error{Code: "INVALID_INPUT", Message: "Specify either reviewId or a review subject.", ExitCode: 1}
	}

	path := "/v1/reviews/latest"
	if reviewID != "" {
		path = "/v1/reviews/" + escaped(reviewID)
	}
	delete(payload, "reviewId")
	ctx, err := a.context()
	if err != nil {
		return nil, err
	}
	return a.client.request(http.MethodGet, withWorkspace(queryString(path, payload), ctx.Workspace), ctx.Auth.AccessToken, nil)
}
