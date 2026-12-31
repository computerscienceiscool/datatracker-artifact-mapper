// Package recording prepares offline recording-reference plans, never media uploads.
package recording

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

const MaxInputBytes int64 = 32 << 10

// Input is an explicit recording intent, not a slide manifest or approval receipt.
type Input struct {
	SchemaVersion int                  `json:"schema_version"`
	Title         string               `json:"title"`
	URL           string               `json:"url"`
	Target        planner.MappedTarget `json:"target"`
}

type Source struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

type Form struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

type Plan struct {
	SchemaVersion           int                  `json:"schema_version"`
	Operation               string               `json:"operation"`
	Source                  Source               `json:"source_file"`
	Target                  planner.MappedTarget `json:"target"`
	ProposedAction          string               `json:"proposed_action"`
	FormRoute               string               `json:"form_route"`
	Mapping                 Form                 `json:"form_fields"`
	InputValidated          bool                 `json:"input_validated"`
	TargetVerifiedOnline    bool                 `json:"target_verified_online"`
	Authenticated           bool                 `json:"authenticated"`
	ActorVerified           bool                 `json:"actor_verified"`
	PermissionsChecked      bool                 `json:"permissions_checked"`
	LifecycleChecked        bool                 `json:"lifecycle_checked"`
	MediaVerified           bool                 `json:"media_verified"`
	TeamApprovalVerified    bool                 `json:"team_approval_verified"`
	ServerMutationAttempted bool                 `json:"server_mutation_attempted"`
	CreationImplemented     bool                 `json:"creation_implemented"`
	EligibleForSubmission   bool                 `json:"eligible_for_submission"`
	Blockers                []string             `json:"blockers"`
	Warnings                []string             `json:"warnings"`
}

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func readSource(path string) (raw []byte, source Source, err error) {
	if path == "" || !utf8.ValidString(path) || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return nil, source, errors.New("explicit UTF-8 recording input path is required")
	}
	abs, err := filepath.Abs(path)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	if err != nil || !utf8.ValidString(abs) || strings.IndexFunc(abs, unicode.IsControl) >= 0 {
		return nil, source, errors.New("recording input must already exist with a valid path")
	}
	before, err := os.Stat(abs)
	if err != nil || !before.Mode().IsRegular() || before.Size() > MaxInputBytes {
		return nil, source, errors.New("recording input must be a regular file of at most 32 KiB")
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, source, errors.New("cannot read recording input")
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(before, opened) || opened.Size() > MaxInputBytes {
		return nil, source, errors.New("recording input changed while opening")
	}
	raw, err = io.ReadAll(io.LimitReader(f, MaxInputBytes+1))
	if err != nil || int64(len(raw)) > MaxInputBytes || !utf8.Valid(raw) {
		return nil, source, errors.New("recording input is unreadable, oversized or not UTF-8")
	}
	after, err := os.Stat(abs)
	if err != nil || !os.SameFile(before, after) || before.Size() != after.Size() ||
		!before.ModTime().Equal(after.ModTime()) || int64(len(raw)) != after.Size() {
		return nil, source, errors.New("recording input changed while reading")
	}
	return raw, Source{Path: abs, SHA256: digest(raw), Bytes: int64(len(raw))}, nil
}

func validHost(host string) bool {
	if net.ParseIP(host) != nil || strings.EqualFold(host, "localhost") {
		return true
	}
	ascii := strings.TrimSuffix(host, ".")
	if len(ascii) > 253 {
		return false
	}
	labels := strings.Split(strings.ToLower(ascii), ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	tld := labels[len(labels)-1]
	if strings.HasPrefix(tld, "xn--") {
		return true
	}
	if len(tld) < 2 {
		return false
	}
	for _, c := range tld {
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

func validMediaURL(value string) bool {
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > 200 ||
		strings.Contains(value, `\`) || strings.IndexFunc(value, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }) >= 0 {
		return false
	}
	decoded, err := url.PathUnescape(value)
	if err != nil || strings.IndexFunc(decoded, func(c rune) bool { return c < 32 || c == 127 }) >= 0 {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") ||
		u.Opaque != "" || u.User != nil || u.Host == "" || !validHost(u.Hostname()) || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	return true
}

// Build performs bounded local reads only; it does not load credentials or dial hosts.
func Build(path string) (Plan, error) {
	raw, source, err := readSource(path)
	if err != nil {
		return Plan{}, err
	}
	var input Input
	if planner.DecodeStrictJSON(raw, &input) != nil || input.SchemaVersion != 1 {
		return Plan{}, errors.New("recording input requires schema version 1 and unique, supported JSON fields")
	}
	if input.Title == "" || strings.TrimSpace(input.Title) != input.Title || !utf8.ValidString(input.Title) ||
		utf8.RuneCountInString(input.Title) > 255 || strings.IndexFunc(input.Title, unicode.IsControl) >= 0 {
		return Plan{}, errors.New("recording title must be explicit, trimmed and at most 255 characters without controls")
	}
	if !validMediaURL(input.URL) {
		return Plan{}, errors.New("recording URL must be explicit HTTP(S), at most 200 characters, without credentials or controls")
	}
	origin, err := planner.NormalizeLoopbackOrigin(input.Target.BaseURL)
	if err != nil {
		return Plan{}, errors.New("recording target requires an explicit loopback origin without credentials, path or empty port")
	}
	input.Target.BaseURL = origin
	target, err := planner.NormalizeMappedTarget(input.Target)
	if err != nil {
		return Plan{}, errors.New("recording target requires explicit valid group, meeting and positive session identifiers")
	}
	return Plan{
		SchemaVersion: 1, Operation: "recording-reference-plan", Source: source,
		Target: target, ProposedAction: "create-recording-reference",
		FormRoute: "/meeting/" + target.Meeting + "/session/" + target.Session + "/recordings",
		Mapping:   Form{Title: input.Title, URL: input.URL}, InputValidated: true,
		Blockers: []string{"target_not_verified_online", "account_permissions_and_lifecycle_not_checked", "recording_publication_review_not_established", "recording_creation_not_implemented"},
		Warnings: []string{
			"Offline syntax checks are not proof of target existence, account authority, media availability or team approval.",
			"The source SHA-256 identifies the JSON intent, not the media file or recording bytes.",
			"A later form create adds an active reference; repeated creates can duplicate records. No retry or exact-record correction is implemented.",
			"Only title and URL map to the form. Presenter, duration, captions, summary and media identity are not mapped.",
			"URL query values may carry private access information. Keep the input and generated files private.",
		},
	}, nil
}

func revalidate(plan Plan) error {
	fresh, err := Build(plan.Source.Path)
	if err != nil || !reflect.DeepEqual(fresh, plan) {
		return errors.New("recording source or plan changed; regenerate and review the plan")
	}
	return nil
}
