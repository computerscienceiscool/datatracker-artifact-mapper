package upload

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMinutesImpactObservesSharedLinksAndReplacementNamespace(t *testing.T) {
	for _, operation := range []string{"shared-revise", "replace"} {
		t.Run(operation, func(t *testing.T) {
			fixture, state := minutesPreflightFixture(t, "shared")
			state.hook.Store(func(w http.ResponseWriter, r *http.Request) bool {
				switch {
				case r.URL.Path == "/meeting/fictional/session/42/minutes":
					http.Error(w, "private native permissions detail", http.StatusForbidden)
				case r.URL.Path == "/api/v1/doc/document/" && r.URL.Query().Get("name__startswith") == "minutes-fictional-":
					_, _ = w.Write([]byte(`{"meta":{"total_count":2,"next":null},"objects":[{"id":8,"name":"minutes-fictional-cswg","rev":"00","group":"/api/v1/group/group/3/","type":"/api/v1/name/doctypename/minutes/","uploaded_filename":"minutes-fictional-cswg-00.md"},{"id":10,"name":"minutes-fictional-collision","rev":"02","group":"/api/v1/group/group/3/","type":"/api/v1/name/doctypename/minutes/","uploaded_filename":"minutes-fictional-collision-02.md"}]}`))
				case r.URL.Path == "/api/v1/meeting/sessionpresentation/" && r.URL.Query().Get("document__name") == "minutes-fictional-collision":
					_, _ = w.Write([]byte(`{"meta":{"total_count":0,"next":null},"objects":[]}`))
				default:
					return false
				}
				if r.Method != http.MethodGet {
					t.Error("non-GET impact observation")
				}
				return true
			})
			dir := filepath.Join(filepath.Dir(fixture.OutputDir), "impact")
			original, err := os.ReadFile(fixture.Plan)
			if err != nil {
				t.Fatal(err)
			}
			path, report, err := PlanMinutesImpact(MinutesImpactOptions{
				Plan: fixture.Plan, Operation: operation, CookieJar: fixture.CookieJar, OutputDir: dir,
			})
			if err != nil {
				t.Fatal(err)
			}
			var result minutesImpactPlan
			raw, err := os.ReadFile(path)
			if err != nil || json.Unmarshal(raw, &result) != nil {
				t.Fatal("invalid impact result", err)
			}
			if result.Actor.PersonID.String() != "7" || result.Operation != "minutes-impact-plan" ||
				result.ImpactOperation != operation || result.SourcePlan.SHA256 != minutesHash(original) ||
				result.EligibleForUpload || result.ServerMutationAttempted || result.CompleteNativeEffects ||
				state.posts.Load() != 0 {
				t.Fatal("incorrect actor/plan binding or write eligibility")
			}
			if got := result.Observation; got.Current.ID.String() != "8" || got.Current.Revision != "00" ||
				got.CurrentOwnerResource != "/api/v1/group/group/3/" || len(got.Current.Links) != 2 ||
				len(got.Sessions) != 2 || got.Sessions[0].FormAccess != "supported_form_readable" ||
				got.Sessions[1].FormAccess != "not_verified" || got.Sessions[1].ID != "42" {
				t.Fatalf("wrong observed link and form evidence: %+v", got)
			}
			if operation == "replace" && (len(result.Observation.ReplacementCandidates) != 2 ||
				!slices.ContainsFunc(result.Observation.ReplacementCandidates, func(doc impactDocument) bool {
					return doc.Name == "minutes-fictional-collision" && doc.Revision == "02" && len(doc.Links) == 0
				}) ||
				!slices.Contains(result.Blockers, "native_replacement_cascade_unverified")) {
				t.Fatal("replacement namespace and uncertainty missing")
			}
			for _, file := range []string{path, report} {
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				for _, secret := range []string{fakeSession, fakeCSRF, fixture.CookieJar, "private native permissions detail"} {
					if bytes.Contains(data, []byte(secret)) {
						t.Fatal("private response or secret in output")
					}
				}
				info, err := os.Stat(file)
				if err != nil || info.Mode().Perm() != 0600 {
					t.Fatal("impact output not private", err)
				}
			}
			after, err := os.ReadFile(fixture.Plan)
			if err != nil || !bytes.Equal(original, after) {
				t.Fatal("reviewed input changed")
			}
			if _, _, _, err := readSubmitPreflight(path); err == nil {
				t.Fatal("impact output was accepted as an execution receipt")
			}
		})
	}
}

func TestMinutesImpactRefusesStaleStateAndIncompleteNamespaces(t *testing.T) {
	for _, stale := range []bool{true, false} {
		fixture, state := minutesPreflightFixture(t, "shared")
		state.hook.Store(func(w http.ResponseWriter, r *http.Request) bool {
			if stale && r.URL.Path == "/api/v1/meeting/sessionpresentation/" && r.URL.Query().Get("session") != "" {
				_, _ = w.Write([]byte(`{"meta":{"total_count":0,"next":null},"objects":[]}`))
				return true
			}
			if !stale && r.URL.Path == "/api/v1/doc/document/" && r.URL.Query().Get("name__startswith") != "" {
				_, _ = w.Write([]byte(`{"meta":{"total_count":21,"next":"more"},"objects":[]}`))
				return true
			}
			return false
		})
		dir := filepath.Join(filepath.Dir(fixture.OutputDir), "impact")
		_, _, err := PlanMinutesImpact(MinutesImpactOptions{
			Plan: fixture.Plan, Operation: "replace", CookieJar: fixture.CookieJar, OutputDir: dir,
		})
		if err == nil || (stale && !strings.Contains(err.Error(), "current Minutes changed")) ||
			(!stale && !strings.Contains(err.Error(), "namespace could not be completely observed")) {
			t.Fatalf("unexpected refusal: %v", err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) || state.posts.Load() != 0 {
			t.Fatal("refused observation saved output or wrote to server")
		}
	}
}
