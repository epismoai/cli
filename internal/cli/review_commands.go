package cli

import "net/http"

func reviewCommands() []*command {
	remove := apiOperation("review delete", "delete a Case, Personal, or Team review by review ID; existing decisions and created work remain", []string{"review-id"}, http.MethodDelete, func(i invocation) string { return "/v1/reviews/" + escaped(i.positional(0)) }, requestQuery, false)
	remove.Safety.Confirmation = true
	cancelJob := apiOperation("review job cancel", "cancel a queued or running Case, Personal, or Team review generation job by job ID", []string{"job-id"}, http.MethodPost, func(i invocation) string { return "/v1/reviews/jobs/" + escaped(i.positional(0)) + "/cancel" }, requestNone, false)
	getJob := apiOperation("review job get", "poll a Case, Personal, or Team review generation job by job ID for free", []string{"job-id"}, http.MethodGet, func(i invocation) string { return "/v1/reviews/jobs/" + escaped(i.positional(0)) }, requestNone, false)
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
	feedbackCreate := apiOperation("review feedback create", "leave one note of your own on a saved review or verification; reuse --idempotency-key when retrying", []string{"review-id"}, http.MethodPost, feedbackEndpoint, requestBody, true,
		requiredOption(str("--content", "content", "feedback text")),
		str("--verification-id", "verificationId", "optional verification UUID in this review"))
	feedbackList := apiOperation("review feedback list", "list feedback on a saved review", []string{"review-id"}, http.MethodGet, feedbackEndpoint, requestQuery, false)
	feedbackDelete := apiOperation("review feedback delete", "delete your own feedback comment from a saved review", []string{"review-id", "feedback-id"}, http.MethodDelete, func(i invocation) string {
		return "/v1/reviews/" + escaped(i.positional(0)) + "/feedback/" + escaped(i.positional(1))
	}, requestNone, false)
	personalOrTeam := []optionSpec{
		boolOption("--personal", "personal", "your own review in the active workspace or personal account"),
		str("--team-id", "teamId", "team UUID"),
	}
	target := append(append([]optionSpec(nil), personalOrTeam...), str("--case-id", "caseId", "case UUID"))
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
	createJob := apiOperation("review job create", "queue a saved review job for one personal, team, or case target and return its job ID", nil,
		http.MethodPost, staticEndpoint("/v1/reviews/jobs"), requestBody, true, append(append([]optionSpec(nil), target...),
			str("--instructions", "instructions", "optional supplementary review guidance"),
			str("--playbook-id", "playbookId", "optional Playbook UUID used as the rubric"))...)
	runReview := &command{
		Path:    "review run",
		Summary: "synchronously run the Review Agent over caller-supplied context or attached files without saving a review or updating memory, findings, or case state",
		Options: []optionSpec{
			str("--instructions", "instructions", "optional review guidance"),
			str("--rubric", "rubric", "optional natural-language rubric"),
			str("--model", "model", "optional model selector"),
			str("--previous-review-id", "previousReviewId", "optional saved review UUID for read-only verifications and feedback; cannot be combined with --space-id"),
			str("--space-id", "spaceId", "authorized Space UUID or me for read-only memory and findings; cannot be combined with --previous-review-id"),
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
		apiOperation("review schedule get", "read a personal or team review schedule", nil, http.MethodGet, schedule, requestQuery, false, personalOrTeam...),
		apiOperation("review schedule set", "create or update a personal or team review schedule", nil, http.MethodPut, schedule, requestBody, false, append(scheduleOptions(), personalOrTeam...)...),
		apiOperation("review schedule delete", "delete a personal or team review schedule", nil, http.MethodDelete, schedule, requestQuery, false, personalOrTeam...),
		apiOperation("review watch get", "read your notification subscription for a personal or team review", nil, http.MethodGet, watch, requestQuery, false, personalOrTeam...),
		apiOperation("review watch set", "change your notification subscription for a personal or team review", nil, http.MethodPut, watch, requestBody, false, append(append([]optionSpec(nil), personalOrTeam...),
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
		payload["caseId"] != nil || payload["teamId"] != nil || payload["subject"] != nil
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
