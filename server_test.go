package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/visiting-faculty-session-payout-194j-tds/internal/ledger"
)

func newTestServer(t *testing.T, path string) *Server {
	t.Helper()
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	srv := NewServer(store, ui)
	srv.now = func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.Local) }
	return srv
}

func do(t *testing.T, srv *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if s, ok := body.(string); ok {
		reader = strings.NewReader(s)
	} else if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(method, target, reader))
	return rec
}

func ok(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return out
}

// The whole job once through the API: set up, timetable, pay, deposit, certificate, restart.
func TestServerFlowAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	srv := newTestServer(t, path)

	ok(t, do(t, srv, "PUT", "/api/settings", map[string]any{"centre": "Example Classes", "tan": "blra12345b", "payerType": "entity", "turnoverAbove": map[string]string{}}))
	for _, act := range []string{"1961", "2025"} {
		ok(t, do(t, srv, "POST", "/api/confirm", map[string]string{"act": act, "by": "Owner"}))
	}
	f := ok(t, do(t, srv, "PUT", "/api/faculty", map[string]any{"name": "Asha Rao", "pan": "ABCPR1234K"}))
	bt := ok(t, do(t, srv, "PUT", "/api/batch", map[string]any{"name": "NEET 2027"}))
	fid, bid := f["id"].(string), bt["id"].(string)

	// Trap 25: a misplaced comma is refused, a well-formed one is read right.
	if rec := do(t, srv, "POST", "/api/rate", map[string]string{"facultyId": fid, "batchId": bid, "basis": "session", "amount": "2,50", "nature": "professional", "from": "2026-11-01"}); rec.Code != 400 || !strings.Contains(rec.Body.String(), "not a thousands separator") {
		t.Fatalf("2,50 accepted: %s", rec.Body.String())
	}
	ok(t, do(t, srv, "POST", "/api/rate", map[string]string{"facultyId": fid, "batchId": bid, "basis": "session", "amount": "2,500", "nature": "professional", "from": "2026-11-01"}))
	csv := "date,batch,faculty,minutes,topic,status\n"
	for d := 2; d <= 25; d++ {
		csv += "2026-11-" + string([]byte{byte('0' + d/10), byte('0' + d%10)}) + ",NEET 2027,Asha Rao,90,Biology,delivered\n"
	}
	if got := ok(t, do(t, srv, "POST", "/api/sessions.csv", csv)); got["imported"].(float64) != 24 {
		t.Fatalf("imported %v", got)
	}
	req := map[string]string{"facultyId": fid, "period": "2026-11", "creditDate": "2026-11-30", "paidDate": "2026-12-02"}
	st := ok(t, do(t, srv, "POST", "/api/preview", req))
	// 24 sessions x Rs 2,500 = Rs 60,000; over the limit; 10% = Rs 6,000; net Rs 54,000.
	if st["gross"].(float64) != 60_000_00 || st["tds"].(float64) != 6_000_00 || st["net"].(float64) != 54_000_00 || len(st["problems"].([]any)) != 0 {
		t.Fatalf("preview %v", st)
	}
	ok(t, do(t, srv, "POST", "/api/payout", req))
	if rec := do(t, srv, "POST", "/api/payout", req); rec.Code != 400 {
		t.Fatal("second payout for the month accepted")
	}

	dep := ok(t, do(t, srv, "GET", "/api/deposits", nil))
	m := dep["months"].([]any)[0].(map[string]any)
	if m["state"] != "overdue" || m["due"] != "2026-12-07" || m["outstanding"].(float64) != 6_000_00 {
		t.Fatalf("29 Dec, November tax undeposited: %v", m)
	}
	if rec := do(t, srv, "POST", "/api/challan", map[string]string{"month": "2026-11", "nature": "professional", "date": "2027-01-02", "amount": "6000", "bsr": "0510308", "serial": "00042"}); rec.Code != 400 {
		t.Fatal("a deposit dated in the future was accepted")
	}
	ok(t, do(t, srv, "POST", "/api/challan", map[string]string{"month": "2026-11", "nature": "professional", "date": "2026-12-05", "amount": "6,000.00", "bsr": "0510308", "serial": "00042"}))

	q := ok(t, do(t, srv, "GET", "/api/quarter?fy=2026-27&q=3", nil))
	c := q["certificates"].([]any)[0].(map[string]any)
	if q["certificateForm"] != "Form 131" || c["ready"] != true || c["code"] != "1027" {
		t.Fatalf("quarter %v", q)
	}
	rec := do(t, srv, "GET", "/api/quarter.csv?fy=2026-27&q=3", nil)
	if cd := rec.Header().Get("Content-Disposition"); strings.Contains(cd, "Asha") || strings.Contains(cd, "ABCPR") {
		t.Errorf("identifier in the file name: %s", cd)
	}

	// Restart: everything is still there.
	srv2 := newTestServer(t, path)
	state := ok(t, do(t, srv2, "GET", "/api/state", nil))
	if n := len(state["payouts"].([]any)); n != 1 {
		t.Fatalf("after restart: %d payouts", n)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v %v", info.Mode(), err)
	}
}

// An <option> with no value, or a made-up one, is refused by the server rather than trusted.
func TestUnknownSelectionsRefused(t *testing.T) {
	srv := newTestServer(t, filepath.Join(t.TempDir(), "ledger.json"))
	f := ok(t, do(t, srv, "PUT", "/api/faculty", map[string]any{"name": "Asha Rao"}))
	ok(t, do(t, srv, "PUT", "/api/batch", map[string]any{"name": "NEET 2027"}))
	for _, body := range []map[string]string{
		{"facultyId": f["id"].(string), "basis": "session", "amount": "100", "nature": "— choose —", "from": "2026-11-01"},
		{"facultyId": f["id"].(string), "basis": "", "amount": "100", "nature": "professional", "from": "2026-11-01"},
		{"facultyId": "", "basis": "session", "amount": "100", "nature": "professional", "from": "2026-11-01"},
	} {
		if rec := do(t, srv, "POST", "/api/rate", body); rec.Code != 400 {
			t.Errorf("accepted %v", body)
		}
	}
	if rec := do(t, srv, "PUT", "/api/settings", map[string]any{"payerType": "maybe"}); rec.Code != 400 {
		t.Error("bad payer type accepted")
	}
	if rec := do(t, srv, "PUT", "/api/figures", map[string]string{"act": "2025", "professional": "10", "technical": "2", "threshold": "50,00", "noPan": "20"}); rec.Code != 400 {
		t.Error("threshold 50,00 accepted")
	}
	got := ok(t, do(t, srv, "PUT", "/api/figures", map[string]string{"act": "2025", "professional": "10", "technical": "2", "threshold": "50000.00", "noPan": "20"}))
	if got["threshold"].(float64) != 50_000_00 {
		t.Errorf("figures %v", got)
	}
	_ = ledger.Act2025
}
