package upload

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

type preflightState struct {
	mode                  atomic.Value
	gets, posts, profiles atomic.Int64
	hook                  atomic.Value
}

func minutesPreflightFixture(t *testing.T, materialMode string) (MinutesPreflightOptions, *preflightState) {
	t.Helper()
	return minutesPreflightFixtureFor(t, materialMode, "markdown", []byte("# Selected fictional minutes\n"))
}

func minutesPreflightFixtureFor(t *testing.T, materialMode, format string, content []byte) (MinutesPreflightOptions, *preflightState) {
	t.Helper()
	state := &preflightState{}
	state.mode.Store("")
	backend := minutesServer(t, "authenticated:"+materialMode, nil)
	t.Cleanup(backend.Close)
	changed := minutesServer(t, "authenticated:revise", nil)
	t.Cleanup(changed.Close)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hook := state.hook.Load(); hook != nil && hook.(func(http.ResponseWriter, *http.Request) bool)(w, r) {
			return
		}
		if r.Method != "GET" {
			state.posts.Add(1)
			t.Error("preflight attempted POST")
			http.Error(w, "unsupported", 405)
			return
		}
		state.gets.Add(1)
		mode := state.mode.Load().(string)
		w.Header().Set("X-Datatracker-Is-Authenticated", "yes")
		if r.URL.Path == profileRoute {
			n := state.profiles.Add(1)
			cookie, err := r.Cookie("sessionid")
			if err != nil || cookie.Value != fakeSession {
				t.Error("saved login not used")
			}
			if mode == "expired" {
				http.Redirect(w, r, loginRoute, 302)
				return
			}
			if mode == "missing-auth-header" {
				w.Header().Del("X-Datatracker-Is-Authenticated")
			}
			name := "Fictional Alice"
			if mode == "actor-changed" && n > 1 {
				name = "Fictional Bob"
			}
			if mode == "bad-profile" {
				fmt.Fprint(w, "unrecognized profile")
				return
			}
			fmt.Fprintf(w, `<form method="post"><div class="row mb-3"><label>User name</label><div><p class="form-control-plaintext">jj-fixture@example.invalid</p></div></div><input name="name" value="%s"></form>`, name)
			return
		}
		if r.URL.Path == "/api/v1/person/person/" {
			name := r.URL.Query().Get("name")
			// The actual API leaves this reference empty because UserResource is not published.
			rows := []any{map[string]any{"id": 7, "name": name, "user": ""}}
			if mode == "ambiguous-person" {
				rows = append(rows, map[string]any{"id": 8, "name": name, "user": ""})
			}
			if mode == "wrong-person-name" {
				rows = []any{map[string]any{"id": 7, "name": "Wrong Person", "user": ""}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": len(rows), "next": nil}, "objects": rows})
			return
		}
		if r.URL.Path == "/meeting/fictional/session/41/minutes" {
			if mode == "forbidden-form" {
				http.Error(w, "private permission detail", 403)
				return
			}
			action := ""
			if mode == "foreign-action" {
				action = "https://example.invalid/"
			}
			extra := ""
			if mode == "extra-control" {
				extra = `<input name="approve_everything" value="yes">`
			}
			if mode == "duplicate-csrf" {
				extra = `<input type="hidden" name="csrfmiddlewaretoken" value="duplicate-token">`
			}
			if strings.HasPrefix(materialMode, "shared") || mode == "scope-mismatch" {
				extra += `<input type="radio" name="scope" value="revise" checked><input type="radio" name="scope" value="replace">`
			}
			if mode == "disabled-file" {
				extra += `<input type="file" name="extra" disabled>`
			}
			fmt.Fprintf(w, `<form method="post" enctype="multipart/form-data" action="%s"><input type="hidden" name="csrfmiddlewaretoken" value="%s"><input type="file" name="file"><input type="checkbox" name="apply_to_sessions" value="99" checked>%s<button type="submit">Upload</button></form>`, action, fakeCSRF, extra)
			return
		}
		if mode == "state-changed" && state.profiles.Load() > 1 {
			changed.Config.Handler.ServeHTTP(w, r)
			return
		}
		backend.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	o := minutesUploadFixtureFor(t, server.URL, format, content)
	plan, _, err := PlanMinutesUpload(o)
	if err != nil {
		t.Fatal(err)
	}
	cookie := filepath.Join(filepath.Dir(o.OutputDir), "cookies.txt")
	raw := "# Netscape HTTP Cookie File\n" + originMarker + server.URL + "\n127.0.0.1\tFALSE\t/\tFALSE\t0\tsessionid\t" + fakeSession + "\n"
	if err = os.WriteFile(cookie, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	return MinutesPreflightOptions{Plan: plan, CookieJar: cookie, OutputDir: filepath.Join(filepath.Dir(o.OutputDir), "preflight")}, state
}

func TestMinutesPreflightChecksActorFormAndUnchangedStateWithoutPOST(t *testing.T) {
	for _, mode := range []string{"create", "revise", "shared"} {
		t.Run(mode, func(t *testing.T) {
			o, state := minutesPreflightFixture(t, mode)
			before, err := os.ReadFile(o.Plan)
			if err != nil {
				t.Fatal(err)
			}
			cookies, err := os.ReadFile(o.CookieJar)
			if err != nil {
				t.Fatal(err)
			}
			path, report, err := PreflightMinutes(o)
			if err != nil {
				t.Fatal(err)
			}
			var r MinutesPreflight
			raw, err := os.ReadFile(path)
			if err != nil || json.Unmarshal(raw, &r) != nil {
				t.Fatal("invalid preflight result")
			}
			if !r.Authenticated || !r.ActorVerified || !r.PermissionsChecked || r.Actor.PersonID.String() != "7" || r.Actor.Username != "jj-fixture@example.invalid" || r.Actor.Name != "Fictional Alice" {
				t.Fatal("wrong actor or permission observation")
			}
			if !r.UploadImplemented || r.EligibleForUpload || r.ServerMutationAttempted || r.TeamApprovalVerified || state.posts.Load() != 0 {
				t.Fatal("preflight mutated or overclaimed authority")
			}
			if !r.Form.CSRFPresent || r.Form.FileField != "file" || len(r.Form.ProposedAdditionalSessions) != 0 || len(r.Form.AdditionalSessionOptions) != 1 {
				t.Fatal("form controls silently changed scope")
			}
			if mode == "shared" && !slices.Contains(r.Blockers, "shared_minutes_scope_requires_separate_review") {
				t.Fatal("shared scope blocker lost")
			}
			for _, name := range []string{path, report} {
				data, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				for _, secret := range []string{fakeSession, fakeCSRF, o.CookieJar} {
					if bytes.Contains(data, []byte(secret)) {
						t.Fatal("credential or token leaked")
					}
				}
				info, err := os.Stat(name)
				if err != nil || info.Mode().Perm() != 0600 {
					t.Fatal("output file not private")
				}
			}
			after, err := os.ReadFile(o.Plan)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("source plan changed")
			}
			afterCookies, err := os.ReadFile(o.CookieJar)
			if err != nil || !bytes.Equal(cookies, afterCookies) {
				t.Fatal("cookie file changed")
			}
			info, err := os.Stat(o.OutputDir)
			if err != nil || info.Mode().Perm() != 0700 {
				t.Fatal("output directory not private")
			}
		})
	}
}

func TestMinutesPreflightRefusesUnsupportedOrChangedAccountFormState(t *testing.T) {
	for _, mode := range []string{"expired", "missing-auth-header", "bad-profile", "ambiguous-person", "wrong-person-name", "forbidden-form", "foreign-action", "extra-control", "duplicate-csrf", "disabled-file", "scope-mismatch", "actor-changed", "state-changed"} {
		t.Run(mode, func(t *testing.T) {
			o, state := minutesPreflightFixture(t, "create")
			state.mode.Store(mode)
			if _, _, err := PreflightMinutes(o); err == nil {
				t.Fatal("unsupported preflight accepted")
			}
			if state.posts.Load() != 0 {
				t.Fatal("preflight attempted mutation")
			}
			if _, err := os.Stat(o.OutputDir); !os.IsNotExist(err) {
				t.Fatal("failed preflight retained output")
			}
		})
	}
}

func TestMinutesPreflightRejectsTamperedPlanOrOutputBeforeHTTP(t *testing.T) {
	for _, mode := range []string{"claimed-permission", "wrong-route", "changed-source", "unknown-field", "existing-output", "inside-plan", "public-cookie"} {
		t.Run(mode, func(t *testing.T) {
			o, state := minutesPreflightFixture(t, "revise")
			raw, err := os.ReadFile(o.Plan)
			if err != nil {
				t.Fatal(err)
			}
			var p MinutesUploadPlan
			if json.Unmarshal(raw, &p) != nil {
				t.Fatal("fixture plan")
			}
			switch mode {
			case "claimed-permission":
				p.PermissionsChecked = true
			case "wrong-route":
				p.FormRoute = "/elsewhere"
			case "changed-source":
				if err = os.WriteFile(p.Input.Source.Path, []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			case "existing-output":
				if err = os.Mkdir(o.OutputDir, 0700); err != nil {
					t.Fatal(err)
				}
			case "inside-plan":
				o.OutputDir = filepath.Join(filepath.Dir(o.Plan), "nested")
			case "public-cookie":
				if err = os.Chmod(o.CookieJar, 0644); err != nil {
					t.Fatal(err)
				}
			}
			data, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "unknown-field" {
				data = append([]byte(`{"surprise":true,`), data[1:]...)
			}
			if err = os.WriteFile(o.Plan, data, 0600); err != nil {
				t.Fatal(err)
			}
			before := state.gets.Load()
			if _, _, err := PreflightMinutes(o); err == nil {
				t.Fatal("unsafe input accepted")
			}
			if state.gets.Load() != before {
				t.Fatal("invalid local state contacted server")
			}
		})
	}
}

func TestMinutesPreflightUsesSavedOriginLogin(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	o, _ := minutesPreflightFixture(t, "create")
	var p MinutesUploadPlan
	raw, err := os.ReadFile(o.Plan)
	if err != nil || json.Unmarshal(raw, &p) != nil {
		t.Fatal("fixture plan")
	}
	dest, err := DefaultCookieJar(p.Input.Target.BaseURL)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(o.CookieJar)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(dest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	o.CookieJar = ""
	if _, _, err = PreflightMinutes(o); err != nil {
		t.Fatal(err)
	}
}

func TestMinutesFormRejectsMissingAndDuplicateFields(t *testing.T) {
	valid := `<form method="post" enctype="multipart/form-data"><input name="file" type="file"><input name="csrfmiddlewaretoken" type="hidden" value="fictional-token"></form>`
	for _, body := range []string{strings.Replace(valid, `name="file"`, `name="unexpected"`, 1), valid + valid, strings.Replace(valid, `type="file"`, `type="file" formaction="https://example.invalid"`, 1)} {
		if _, err := minutesUploadForm([]byte(body), "/meeting/fictional/session/41/minutes"); err == nil {
			t.Fatal("malformed form accepted")
		}
	}
}
