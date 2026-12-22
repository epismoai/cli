package cli

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var cliExtMIMEs = map[string]string{
	".pdf":  "application/pdf",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".heic": "image/heic",
	".heif": "image/heif",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".dotx": "application/vnd.openxmlformats-officedocument.wordprocessingml.template",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".odt":  "application/vnd.oasis.opendocument.text",
	".ods":  "application/vnd.oasis.opendocument.spreadsheet",
	".odp":  "application/vnd.oasis.opendocument.presentation",
	".txt":  "text/plain",
	".md":   "text/markdown",
	".csv":  "text/csv",
	".html": "text/html",
	".htm":  "text/html",
	".xml":  "text/xml",
	".json": "application/json",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".aiff": "audio/aiff",
	".aac":  "audio/aac",
	".ogg":  "audio/ogg",
	".flac": "audio/flac",
	".mp4":  "video/mp4",
	".mov":  "video/quicktime",
	".mpeg": "video/mpeg",
	".mpg":  "video/mpg",
	".avi":  "video/avi",
	".flv":  "video/flv",
	".webm": "video/webm",
	".wmv":  "video/wmv",
	".3gp":  "video/3gpp",
}

func inferLocalFileMIME(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if m, ok := cliExtMIMEs[ext]; ok {
		return m
	}
	if m := mime.TypeByExtension(ext); m != "" {
		if idx := strings.IndexByte(m, ';'); idx >= 0 {
			m = strings.TrimSpace(m[:idx])
		}
		return m
	}
	return "application/octet-stream"
}

func fileCommands() []*command {
	upload := &command{
		Path:    "file upload",
		Summary: "upload a local file for use in review runs or case records and return its file metadata and ID",
		Args:    []string{"path"},
		Options: []optionSpec{
			str("--mime-type", "mimeType", "override inferred MIME type"),
		},
		Run: func(a *app, inv invocation) (any, error) {
			localPath := strings.TrimSpace(inv.positional(0))
			if localPath == "" {
				return nil, &Error{Code: "INVALID_INPUT", Message: "A local file path is required.", ExitCode: 1}
			}
			ctx, err := a.context()
			if err != nil {
				return nil, err
			}
			return uploadLocalFile(a, ctx, localPath, strings.TrimSpace(inv.text("mimeType")))
		},
	}

	download := &command{
		Path:    "file download",
		Summary: "get a short-lived signed download URL for an attached case file or your own uploaded file, or save it directly to disk with --save-to",
		Args:    []string{"file-id"},
		Options: []optionSpec{
			str("--save-to", "saveTo", "optional local path to save the downloaded file"),
		},
		Run: func(a *app, inv invocation) (any, error) {
			fileID := strings.TrimSpace(inv.positional(0))
			if !uuidPattern.MatchString(fileID) {
				return nil, &Error{Code: "INVALID_INPUT", Message: "file-id must be a valid UUID.", ExitCode: 1}
			}
			ctx, err := a.context()
			if err != nil {
				return nil, err
			}
			resp, err := a.client.request(http.MethodGet, withWorkspace("/v1/files/"+escaped(fileID)+"/download", ctx.Workspace), ctx.Auth.AccessToken, nil)
			if err != nil {
				return nil, err
			}
			saveTo := strings.TrimSpace(inv.text("saveTo"))
			if saveTo == "" {
				return resp, nil
			}
			downloadURL := stringField(resp, "downloadUrl")
			if downloadURL == "" {
				return nil, &Error{Code: "DOWNLOAD_FAILED", Message: "API did not return a downloadUrl.", ExitCode: 1}
			}
			if err := downloadSignedFile(a.client.http, downloadURL, saveTo); err != nil {
				return nil, err
			}
			return map[string]any{
				"file":    resp["file"],
				"savedTo": saveTo,
			}, nil
		},
	}

	remove := apiOperation("file delete", "delete an unattached uploaded file you own", []string{"file-id"}, http.MethodDelete, func(i invocation) string {
		return "/v1/files/" + escaped(i.positional(0))
	}, requestNone, false)

	return []*command{upload, download, remove}
}

func uploadLocalFile(a *app, ctx executionContext, localPath, mimeOverride string) (map[string]any, error) {
	info, err := os.Stat(localPath)
	if err != nil {
		return nil, &Error{Code: "FILE_READ_FAILED", Message: fmt.Sprintf("Failed to read %s: %v", localPath, err), ExitCode: 1, Cause: err}
	}
	if info.IsDir() || info.Size() <= 0 {
		return nil, &Error{Code: "INVALID_INPUT", Message: fmt.Sprintf("%s must be a non-empty file.", localPath), ExitCode: 1}
	}
	mimeType := mimeOverride
	if mimeType == "" {
		mimeType = inferLocalFileMIME(localPath)
	}
	createResp, err := a.client.request(http.MethodPost, withWorkspace("/v1/files/uploads", ctx.Workspace), ctx.Auth.AccessToken, map[string]any{
		"filename":  filepath.Base(localPath),
		"mimeType":  mimeType,
		"sizeBytes": info.Size(),
	})
	if err != nil {
		return nil, err
	}
	fileObj, _ := createResp["file"].(map[string]any)
	uploadObj, _ := createResp["upload"].(map[string]any)
	fileID := stringField(fileObj, "id")
	putURL := stringField(uploadObj, "url")
	if fileID == "" || putURL == "" {
		return nil, &Error{Code: "UPLOAD_FAILED", Message: "API did not return an upload target.", ExitCode: 1}
	}

	f, err := os.Open(localPath)
	if err != nil {
		return nil, &Error{Code: "FILE_READ_FAILED", Message: fmt.Sprintf("Failed to open %s: %v", localPath, err), ExitCode: 1, Cause: err}
	}
	defer f.Close()

	reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	putReq, err := http.NewRequestWithContext(reqCtx, http.MethodPut, putURL, f)
	if err != nil {
		return nil, &Error{Code: "UPLOAD_FAILED", Message: "Failed to build upload request.", ExitCode: 1, Cause: err}
	}
	putReq.ContentLength = info.Size()
	if headers, ok := uploadObj["headers"].(map[string]any); ok {
		for k, v := range headers {
			if s, ok := v.(string); ok {
				putReq.Header.Set(k, s)
			}
		}
	}
	putResp, err := a.client.http.Do(putReq)
	if err != nil {
		return nil, &Error{Code: "UPLOAD_FAILED", Message: "Failed to upload file bytes to storage.", Retryable: true, ExitCode: 1, Cause: err}
	}
	defer putResp.Body.Close()
	if putResp.StatusCode < 200 || putResp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(io.LimitReader(putResp.Body, 1024))
		return nil, &Error{Code: "UPLOAD_FAILED", Message: fmt.Sprintf("Storage upload failed with HTTP %d: %s", putResp.StatusCode, strings.TrimSpace(string(bodyBytes))), ExitCode: 1}
	}

	return a.client.request(http.MethodPost, withWorkspace("/v1/files/"+escaped(fileID)+"/complete", ctx.Workspace), ctx.Auth.AccessToken, nil)
}

func downloadSignedFile(httpClient *http.Client, downloadURL, saveTo string) error {
	reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return &Error{Code: "DOWNLOAD_FAILED", Message: "Failed to build download request.", ExitCode: 1, Cause: err}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return &Error{Code: "DOWNLOAD_FAILED", Message: "Failed to download file.", Retryable: true, ExitCode: 1, Cause: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &Error{Code: "DOWNLOAD_FAILED", Message: fmt.Sprintf("File download failed with HTTP %d.", resp.StatusCode), ExitCode: 1}
	}
	out, err := os.Create(saveTo)
	if err != nil {
		return &Error{Code: "FILE_WRITE_FAILED", Message: fmt.Sprintf("Failed to create %s: %v", saveTo, err), ExitCode: 1, Cause: err}
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		_ = out.Close()
		_ = os.Remove(saveTo)
		return &Error{Code: "FILE_WRITE_FAILED", Message: fmt.Sprintf("Failed to write %s: %v", saveTo, err), ExitCode: 1, Cause: err}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(saveTo)
		return &Error{Code: "FILE_WRITE_FAILED", Message: fmt.Sprintf("Failed to close %s: %v", saveTo, err), ExitCode: 1, Cause: err}
	}
	return nil
}

// resolveFileInputs converts --file entries into payload["fileIds"] and
// --add-file entries into payload["addFileIds"], uploading local files on the fly.
func resolveFileInputs(a *app, ctx executionContext, payload map[string]any) error {
	if err := resolveFileInputsInto(a, ctx, payload, "_files", "fileIds"); err != nil {
		return err
	}
	return resolveFileInputsInto(a, ctx, payload, "_addFiles", "addFileIds")
}

func resolveFileInputsInto(a *app, ctx executionContext, payload map[string]any, sourceKey, targetKey string) error {
	rawFiles, exists := payload[sourceKey]
	if !exists {
		return nil
	}
	delete(payload, sourceKey)
	var entries []string
	switch v := rawFiles.(type) {
	case []string:
		entries = v
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				entries = append(entries, s)
			}
		}
	}
	if len(entries) == 0 {
		return nil
	}
	var resolved []string
	if existing, ok := payload[targetKey].([]any); ok {
		for _, item := range existing {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				resolved = append(resolved, strings.TrimSpace(s))
			}
		}
	}
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if uuidPattern.MatchString(entry) {
			resolved = append(resolved, entry)
			continue
		}
		uploaded, err := uploadLocalFile(a, ctx, entry, "")
		if err != nil {
			return err
		}
		fileObj, _ := uploaded["file"].(map[string]any)
		fileID := stringField(fileObj, "id")
		if fileID == "" {
			return &Error{Code: "UPLOAD_FAILED", Message: "Uploaded file response did not include an id.", ExitCode: 1}
		}
		resolved = append(resolved, fileID)
	}
	if len(resolved) > 0 {
		payload[targetKey] = resolved
	}
	return nil
}
