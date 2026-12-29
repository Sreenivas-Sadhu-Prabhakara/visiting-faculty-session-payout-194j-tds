package ledger

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

// fixture is a confirmed, entity-run centre with one batch and one faculty member.
type fixture struct {
	b     *Book
	fac   Faculty
	batch Batch
}

func newFixture(t *testing.T, pan string) *fixture {
	t.Helper()
	b := New()
	b.Settings.PayerType = "entity"
	must(t, b.Confirm(Act1961, "Owner", t0))
	must(t, b.Confirm(Act2025, "Owner", t0))
	f, err := b.PutFaculty(Faculty{Name: "Asha Rao", PAN: pan})
	must(t, err)
	bt, err := b.PutBatch(Batch{Name: "JEE 2027 Morning"})
	must(t, err)
	return &fixture{b: b, fac: f, batch: bt}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (x *fixture) rate(t *testing.T, basis Basis, unit Paise, share BP, n Nature, from Date) Rate {
	t.Helper()
	r, err := x.b.AddRate(Rate{FacultyID: x.fac.ID, BatchID: x.batch.ID, Basis: basis, Unit: unit, ShareBP: share, Nature: n, From: from}, t0)
	must(t, err)
	return r
}

func (x *fixture) delivered(t *testing.T, d Date, minutes int) Session {
	t.Helper()
	s, err := x.b.AddSession(Session{Date: d, BatchID: x.batch.ID, FacultyID: x.fac.ID, Minutes: minutes, Status: Delivered}, t0)
	must(t, err)
	return s
}

// pay posts the month with the credit date at the month end and the payment the same day.
func (x *fixture) pay(t *testing.T, m Month) *Statement {
	t.Helper()
	p, err := x.b.Post(Request{FacultyID: x.fac.ID, Period: m, CreditDate: m.Last(), PaidDate: m.Last()}, t0)
	must(t, err)
	return p.Statement
}

// sessions adds n delivered 60-minute sessions in a month.
func (x *fixture) sessions(t *testing.T, m Month, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		x.delivered(t, Date(string(m)+"-"+twoDigit(i+1)), 60)
	}
}

func twoDigit(n int) string { return string([]byte{byte('0' + n/10), byte('0' + n%10)}) }
