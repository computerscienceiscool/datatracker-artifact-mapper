package minutesguard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path"
	"time"
)

func minutesRoute(target Target) string {
	return "/meeting/" + target.Meeting + "/session/" + target.SessionID + "/minutes"
}

// StateRequest prepares an authenticated state read. The caller supplies the
// existing loopback client and must verify the response with ReadState.
func StateRequest(ctx context.Context, target Target) (*http.Request, error) {
	if !validTarget(target) {
		return nil, errors.New("invalid guarded Minutes target")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.Origin+minutesRoute(target)+"/state", nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	return request, nil
}

// PreviewRequest prepares the separate file transfer to the preview endpoint.
// The caller must obtain explicit consent before sending the request.
func PreviewRequest(ctx context.Context, before State, source Source, content []byte, csrf string) (*http.Request, error) {
	if !validState(before) || !supportedStandalone(before) {
		return nil, errors.New("invalid guarded preview state")
	}
	if before.Document != nil && before.Document.Output.Extension != path.Ext(source.Filename) {
		return nil, errors.New("guarded preview cannot change the stored extension")
	}
	return minutesMultipartRequest(ctx, before.Target, source, content, csrf, "/preview")
}

// SubmissionRequest consumes a fresh preview and transfers its binding only
// to the exact guarded request. The caller must durably record the attempt
// before sending it and must never resend it.
func SubmissionRequest(ctx context.Context, reviewed Review, fresh *http.Response, content []byte, csrf string, now time.Time) (*http.Request, error) {
	preview, err := readPreview(fresh, reviewed.State, reviewed.Source, reviewed.Operation, now)
	if err != nil {
		return nil, err
	}
	if err = RequireEquivalentPreview(reviewed, preview.Review); err != nil {
		return nil, err
	}
	request, err := minutesMultipartRequest(ctx, reviewed.State.Target, reviewed.Source, content, csrf, "")
	if err != nil {
		return nil, err
	}
	request.Header.Set("Datatracker-Minutes-Preview", preview.Binding)
	return request, nil
}

func minutesMultipartRequest(ctx context.Context, target Target, source Source, content []byte, csrf, suffix string) (*http.Request, error) {
	if !validSource(source) || !acceptableText(csrf, 256) {
		return nil, errors.New("invalid guarded Minutes source or CSRF token")
	}
	if int64(len(content)) != source.Bytes {
		return nil, errors.New("guarded preview input differs from the source fingerprint")
	}
	digest := sha256.Sum256(content)
	if hex.EncodeToString(digest[:]) != source.SHA256 {
		return nil, errors.New("guarded preview input differs from the source fingerprint")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("csrfmiddlewaretoken", csrf); err != nil {
		return nil, err
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": source.Filename}))
	header.Set("Content-Type", source.DeclaredMIME)
	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, err
	}
	if _, err = part.Write(content); err != nil {
		return nil, err
	}
	if err = writer.Close(); err != nil {
		return nil, err
	}
	form := target.Origin + minutesRoute(target)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, form+suffix, &body)
	if err != nil {
		return nil, err
	}
	request.GetBody = nil
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Origin", target.Origin)
	request.Header.Set("Referer", form)
	return request, nil
}

// MaterialRequest prepares an exact revision download from a validated state.
// Pass the before state to fetch the previous revision during reconciliation.
func MaterialRequest(ctx context.Context, state State) (*http.Request, error) {
	return materialRequest(ctx, state, false)
}

// CurrentMaterialRequest prepares the versionless route for a standalone
// document. The caller must compare its bytes with the verified revision.
func CurrentMaterialRequest(ctx context.Context, state State) (*http.Request, error) {
	return materialRequest(ctx, state, true)
}

func materialRequest(ctx context.Context, state State, current bool) (*http.Request, error) {
	if !validState(state) || state.Kind != "current" || !supportedStandalone(state) {
		return nil, errors.New("invalid guarded Minutes material state")
	}
	document := state.Document
	route := document.DownloadRoute
	if current {
		route = currentMaterialRoute(state.Target, *document)
	}
	return materialGET(ctx, state.Target.Origin+route, mediaType(document.Output.Extension))
}

func materialGET(ctx context.Context, exactURL, accept string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, exactURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", accept)
	request.Header.Set("Accept-Encoding", "identity")
	return request, nil
}
