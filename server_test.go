package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/crop-insurance-premium-claim-assistant/internal/crop"
)

var clock = time.Date(2027, 8, 10, 12, 30, 0, 0, time.UTC) // 18:00 IST

func newTestServer(t *testing.T, path string) *Server {
	t.Helper()
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	srv := NewServer(store, fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}})
	srv.now = func() time.Time { return clock }
	return srv
}

func do(t *testing.T, srv *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, reader)
	req.Header.Set("Content-Type", "application/json")
	srv.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestWholeFlowSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	srv := newTestServer(t, path)
	if rec := do(t, srv, "GET", "/", nil); rec.Code != 200 || rec.Header().Get("X-Content-Type-Options") == "" {
		t.Fatalf("GET / = %d", rec.Code)
	}

	prem := do(t, srv, "POST", "/api/premium", crop.PremiumInput{Country: "IN", Season: "kharif", Class: "food-oilseed", ScaleOfFinance: "60000", Area: "2.5", AreaUnit: "acre", NotifiedRatePct: "12.5"})
	if p := decode[crop.PremiumResult](t, prem); prem.Code != 200 || p.FarmerShareText != "INR 1,214.06" {
		t.Fatalf("premium %d %s", prem.Code, prem.Body)
	}
	if rec := do(t, srv, "POST", "/api/premium", map[string]string{"country": "IN", "bogus": "1"}); rec.Code != 400 {
		t.Fatalf("an unknown field was accepted: %d", rec.Code)
	}

	if rec := do(t, srv, "PUT", "/api/deadline", crop.Deadline{Country: "IN", Region: "Raichur", Season: "Kharif 2027", Crop: "Tur"}); rec.Code != 200 {
		t.Fatalf("deadline %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, srv, "PUT", "/api/deadline", crop.Deadline{Country: "IN", Region: "raichur", Season: "kharif 2027", Crop: "TUR"}); rec.Code != 400 {
		t.Fatalf("a look-alike deadline was saved: %d", rec.Code)
	}

	lrec := do(t, srv, "POST", "/api/loss", crop.LossInput{Country: "IN", Farmer: "Asha Rao", PolicyRef: "PMFBY-123", Crop: "Paddy", Season: "Kharif 2027", Region: "Raichur", Cause: "in-hailstorm", OccurredAt: "2027-08-10T15:00"})
	if lrec.Code != 200 {
		t.Fatalf("loss %d %s", lrec.Code, lrec.Body)
	}
	loss := decode[crop.Loss](t, lrec)
	if rec := do(t, srv, "POST", "/api/loss/report", crop.Event{LossID: loss.ID, At: "2027-08-10T17:00", Channel: "Crop Insurance App", Reference: "D-9"}); rec.Code != 200 {
		t.Fatalf("report %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, srv, "PUT", "/api/loss/papers", map[string]any{"lossId": loss.ID, "gathered": []string{"bank"}}); rec.Code != 200 {
		t.Fatalf("papers %d %s", rec.Code, rec.Body)
	}
	pack := do(t, srv, "GET", "/api/loss/pack.txt?id="+loss.ID, nil)
	cd := pack.Header().Get("Content-Disposition")
	if pack.Code != 200 || strings.Contains(cd, "Asha") || strings.Contains(cd, "PMFBY") || !strings.Contains(pack.Body.String(), crop.PackNotice) {
		t.Fatalf("pack %d %q", pack.Code, cd)
	}
	if rec := do(t, srv, "PUT", "/api/settings", map[string]any{"settings": map[string]string{"in.loss.hours": "zero"}}); rec.Code != 400 {
		t.Fatalf("a bad setting was saved: %d", rec.Code)
	}
	if rec := do(t, srv, "PUT", "/api/settings", map[string]any{"settings": map[string]string{"in.loss.hours": "96"}}); rec.Code != 200 {
		t.Fatalf("settings %d %s", rec.Code, rec.Body)
	}

	// restart from the same file
	again := newTestServer(t, path)
	st := decode[stateResponse](t, do(t, again, "GET", "/api/state", nil))
	if len(st.Board) != 1 || st.Board[0].Status != crop.StNoDate || st.Counts[crop.StNoDate] != 1 {
		t.Fatalf("board after restart %+v", st.Board)
	}
	if len(st.Losses) != 1 || st.Losses[0].Window != crop.WOnTime || st.Losses[0].WindowHours != 72 || len(st.Losses[0].Gathered) != 1 {
		t.Fatalf("loss after restart %+v", st.Losses)
	}
	if st.Today["IN"] != "2027-08-10" || st.Settings["in.loss.hours"] != "96" {
		t.Fatalf("today %v settings %v", st.Today, st.Settings)
	}
}

func TestNoDeletePathForLosses(t *testing.T) {
	srv := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	for _, m := range []string{"DELETE", "PUT"} {
		if rec := do(t, srv, m, "/api/loss", nil); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /api/loss = %d, want 405", m, rec.Code)
		}
	}
}

// Review: the once-a-minute refresh skipped only typed visible inputs, so it
// wiped a report correction in progress (its hidden supersedes) and unsaved
// figures on Rules & settings; the user's "correction" was then saved as a
// second report and the wrong first one kept counting. There is no JS test
// runner here, so this pins the guard and the channel placeholder in the
// shipped file; the behaviour was checked in Chromium.
func TestUIDoesNotWipeACorrectionInProgress(t *testing.T) {
	raw, err := webFiles.ReadFile("web/assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(raw)
	if strings.Contains(js, `i.type !== "hidden" && i.type !== "checkbox" && i.value`) || !strings.Contains(js, `return i.type !== "checkbox" && i.value;`) {
		t.Error("the refresh guard ignores the hidden supersedes field again")
	}
	if !strings.Contains(js, `i.value !== p.value`) {
		t.Error("the refresh guard no longer protects unsaved figures")
	}
	if !strings.Contains(js, `"Choose how you reported"); pick.value = ""`) {
		t.Error("the report channel has a silent default again")
	}
}

// Review: writes accepted any content type, so a page on another site could
// plant a loss record, which can never be deleted, with a plain-text POST.
func TestWritesNeedJSON(t *testing.T) {
	srv := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	body := `{"country":"IN","farmer":"x","crop":"y","cause":"in-hailstorm","occurredAt":"2027-08-10T15:00"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/loss", strings.NewReader(body))
	req.Header.Set("Content-Type", "text/plain")
	srv.ServeHTTP(rec, req)
	st := decode[stateResponse](t, do(t, srv, "GET", "/api/state", nil))
	if rec.Code != http.StatusBadRequest || len(st.Losses) != 0 {
		t.Fatalf("a plain-text POST was taken: %d, %d losses", rec.Code, len(st.Losses))
	}
}
