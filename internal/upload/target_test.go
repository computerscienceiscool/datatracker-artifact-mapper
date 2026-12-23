package upload

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/computerscienceiscool/datatracker-artifact-mapper/internal/planner"
)

func mappedPlanFixture(t *testing.T, base string) Options {
	t.Helper()
	o, p := fixture(t, base)
	raw, _ := os.ReadFile(p.Manifest)
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		t.Fatal("manifest fixture")
	}
	m["meeting_context"] = map[string]string{"source_type": "mcp", "source_name": "mcp-503-example"}
	raw, _ = json.Marshal(m)
	os.WriteFile(p.Manifest, raw, 0600)
	record := planner.TargetRecord{SourceName: "mcp-503-example", Target: planner.MappedTarget{BaseURL: base, Group: "jj", Meeting: "990", Session: "41"}}
	raw, _ = json.Marshal(record)
	path := filepath.Join(filepath.Dir(o.Plan), "targets.jsonl")
	os.WriteFile(path, raw, 0600)
	p, err := planner.Build(planner.Options{Manifest: p.Manifest, ArtifactDir: p.ArtifactRoot, Artifact: "pdf", Kind: "slides", TargetMap: path})
	if err != nil {
		t.Fatal(err)
	}
	plan, _, err := planner.WriteFiles(p, filepath.Join(filepath.Dir(o.Plan), "mapped"))
	if err != nil {
		t.Fatal(err)
	}
	o.Plan = plan
	return o
}
func TestMappedTargetCheck(t *testing.T) {
	for _, mode := range []string{"valid", "wrong-group", "wrong-meeting", "missing-session", "duplicate-session", "forbidden", "redirect", "bad-json", "malformed-group-uri"} {
		t.Run(mode, func(t *testing.T) {
			gets, posts := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					posts++
					t.Error("target check attempted write")
				}
				gets++
				if r.Header.Get("Cookie") != "" {
					t.Error("anonymous check sent credentials")
				}
				if mode == "forbidden" {
					w.WriteHeader(403)
					return
				}
				if mode == "redirect" {
					http.Redirect(w, r, "/login", 302)
					return
				}
				if mode == "bad-json" {
					w.Write([]byte("bad JSON"))
					return
				}
				var objects any
				total := 1
				switch r.URL.Path {
				case "/api/v1/meeting/session/":
					if r.URL.Query().Get("id") != "41" {
						t.Error("wrong session lookup")
					}
					group := "/api/v1/group/group/3/"
					if mode == "malformed-group-uri" {
						group = "https://example.test/group/3/"
					}
					row := map[string]any{"id": 41, "meeting": "/api/v1/meeting/meeting/2/", "group": group}
					rows := []any{row}
					if mode == "missing-session" {
						rows = []any{}
						total = 0
					}
					if mode == "duplicate-session" {
						rows = append(rows, row)
						total = 2
					}
					objects = rows
				case "/api/v1/meeting/meeting/":
					number := "990"
					if mode == "wrong-meeting" {
						number = "991"
					}
					objects = []any{map[string]any{"id": 2, "number": number}}
				case "/api/v1/group/group/":
					name := "jj"
					if mode == "wrong-group" {
						name = "other"
					}
					objects = []any{map[string]any{"id": 3, "acronym": name}}
				default:
					t.Error("unexpected target path", r.URL.Path)
					w.WriteHeader(404)
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": total, "next": nil}, "objects": objects})
			}))
			defer server.Close()
			o := mappedPlanFixture(t, server.URL)
			before, _ := os.ReadFile(o.Plan)
			r, err := CheckTarget(o.Plan)
			if mode == "valid" {
				if err != nil || r.Status != "verified" || r.ExpectedGroup != "jj" || r.Group != "jj" || gets != 3 {
					t.Fatal(r, err, gets)
				}
			} else if err == nil {
				t.Fatal("invalid target accepted")
			}
			after, _ := os.ReadFile(o.Plan)
			if string(before) != string(after) || posts != 0 {
				t.Fatal("check changed inputs or server")
			}
		})
	}
}
func TestMappedGroupMismatchPreventsUploadAndMaterialOperations(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("mismatched target attempted POST")
		}
		var objects any
		switch r.URL.Path {
		case "/api/v1/meeting/session/":
			objects = []any{map[string]any{"id": 41, "meeting": "/api/v1/meeting/meeting/2/", "group": "/api/v1/group/group/3/"}}
		case "/api/v1/meeting/meeting/":
			objects = []any{map[string]any{"id": 2, "number": "990"}}
		case "/api/v1/group/group/":
			objects = []any{map[string]any{"id": 3, "acronym": "not-jj"}}
		default:
			t.Error("continued past target preflight", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": 1, "next": nil}, "objects": objects})
	}))
	defer server.Close()
	o := mappedPlanFixture(t, server.URL)
	p, err := reviewedSource(o.Plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Run(o); err == nil {
		t.Fatal("upload ignored mapped group")
	}
	if _, close, err := openMaterial(p, o.CookieJar); err == nil {
		close()
		t.Fatal("shared material preflight ignored mapped group")
	}
}

func TestMappedMetadataOperationRechecksTargetAndMap(t *testing.T) {
	for _, mode := range []string{"success", "changed-map", "group-moved"} {
		t.Run(mode, func(t *testing.T) {
			server, state := mockAbstract(t)
			original := server.Config.Handler
			group := "jj"
			server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var objects any
				switch r.URL.Path {
				case "/api/v1/meeting/session/":
					objects = []any{map[string]any{"id": 41, "meeting": "/api/v1/meeting/meeting/2/", "group": "/api/v1/group/group/3/"}}
				case "/api/v1/meeting/meeting/":
					objects = []any{map[string]any{"id": 2, "number": "990"}}
				case "/api/v1/group/group/":
					objects = []any{map[string]any{"id": 3, "acronym": group}}
				default:
					original.ServeHTTP(w, r)
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"meta": map[string]any{"total_count": 1, "next": nil}, "objects": objects})
			})
			o := mappedPlanFixture(t, server.URL)
			options := AbstractOptions{Plan: o.Plan, CookieJar: o.CookieJar, Document: abstractName, OutputDir: filepath.Join(filepath.Dir(o.Plan), "mapped-abstract"), Confirm: true}
			path, _, err := PlanAbstract(options)
			if err != nil {
				t.Fatal(err)
			}
			if state.posts != 0 {
				t.Fatal("mapped planning sent POST")
			}
			var plan AbstractPlan
			if planner.ReadStructured(path, &plan) != nil {
				t.Fatal("mapped operation plan schema")
			}
			if plan.Source.TargetMap == nil {
				t.Fatal("operation discarded target binding")
			}
			if mode == "changed-map" {
				raw, _ := os.ReadFile(plan.Source.TargetMap.Path)
				os.WriteFile(plan.Source.TargetMap.Path, append(raw, '\n'), 0600)
			}
			if mode == "group-moved" {
				group = "other"
			}
			options.Plan = path
			result, err := UpdateAbstract(options)
			if mode == "success" {
				if err != nil || !result.Verified || state.posts != 1 {
					t.Fatal(result, err)
				}
			} else if err == nil || state.posts != 0 {
				t.Fatal("mapped mutation ignored changed map or group", err)
			}
		})
	}
}
