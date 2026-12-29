package ledger

import (
	"strings"
	"testing"
)

func cat(t *testing.T, st *Statement, n Nature) Category {
	t.Helper()
	for _, c := range st.Categories {
		if c.Nature == n {
			return c
		}
	}
	t.Fatalf("no %s category in %+v", n, st.Categories)
	return Category{}
}

func hasText(list []string, part string) bool {
	for _, s := range list {
		if strings.Contains(s, part) {
			return true
		}
	}
	return false
}

// Mislead 1: below the limit, nothing; the payout that crosses it catches up the whole year.
func TestThresholdCatchUp(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, PerSession, 5_000_00, 0, Professional, "2026-04-01")
	for _, m := range []Month{"2026-04", "2026-05"} {
		x.sessions(t, m, 4) // Rs 20,000 a month
		st := x.pay(t, m)
		if st.TDS != 0 {
			t.Fatalf("%s: TDS %s below the limit", m, st.TDS)
		}
		if c := cat(t, st, Professional); !strings.Contains(c.Reason, "not over the Rs 50,000.00 limit") {
			t.Errorf("reason does not say why: %s", c.Reason)
		}
	}
	x.sessions(t, "2026-06", 4)
	st := x.pay(t, "2026-06")
	c := cat(t, st, Professional)
	if !c.Crossed || c.YearGross != 60_000_00 || st.TDS != 6_000_00 || st.Net != 14_000_00 {
		t.Fatalf("crossing month: crossed %v year %s TDS %s net %s; want 60,000 / 6,000 / 14,000", c.Crossed, c.YearGross, st.TDS, st.Net)
	}
	if st.Act != Act2025 || c.Section != "Section 393(1), Table Sl. No. 6(iii)" || c.Code != "1027" {
		t.Errorf("wrong law printed: %s %s %s", st.Act, c.Section, c.Code)
	}
	x.sessions(t, "2026-07", 4)
	if st := x.pay(t, "2026-07"); st.TDS != 2_000_00 {
		t.Errorf("after crossing: TDS %s, want 2,000", st.TDS)
	}
}

// "Exceeds" means more than: exactly Rs 50,000 deducts nothing, a paisa more deducts on all of it.
func TestThresholdBoundary(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, PerSession, 50_000_00, 0, Professional, "2026-04-01")
	x.delivered(t, "2026-04-10", 60)
	if st := x.pay(t, "2026-04"); st.TDS != 0 {
		t.Errorf("exactly 50,000: TDS %s", st.TDS)
	}
	y := newFixture(t, "ABCPR1234K")
	y.rate(t, PerSession, 50_000_01, 0, Professional, "2026-04-01")
	y.delivered(t, "2026-04-10", 60)
	if st := y.pay(t, "2026-04"); st.TDS != 5_000_00 { // 10% of 50,000.01 = 5,000.001, half up to the paisa
		t.Errorf("50,000.01: TDS %s, want 5,000.00", st.TDS)
	}
}

// Professional and technical fees each have their own limit.
func TestThresholdPerNature(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	other, _ := x.b.PutBatch(Batch{Name: "Lab Skills"})
	x.rate(t, PerSession, 40_000_00, 0, Professional, "2026-04-01")
	if _, err := x.b.AddRate(Rate{FacultyID: x.fac.ID, BatchID: other.ID, Basis: PerSession, Unit: 40_000_00, Nature: Technical, From: "2026-04-01"}, t0); err != nil {
		t.Fatal(err)
	}
	x.delivered(t, "2026-04-02", 60)
	if _, err := x.b.AddSession(Session{Date: "2026-04-03", BatchID: other.ID, FacultyID: x.fac.ID, Minutes: 60, Status: Delivered}, t0); err != nil {
		t.Fatal(err)
	}
	st := x.pay(t, "2026-04")
	if st.Gross != 80_000_00 || st.TDS != 0 || len(st.Categories) != 2 {
		t.Fatalf("Rs 40,000 + Rs 40,000 of different natures: gross %s TDS %s", st.Gross, st.TDS)
	}
	if c := cat(t, st, Technical); c.Code != "1026" || c.NormalBP != 200 {
		t.Errorf("technical: %+v", c)
	}
}

// Payments made before the tool was used count towards the limit.
func TestOpeningBalanceCounts(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	if _, err := x.b.AddOpening(Opening{FacultyID: x.fac.ID, FY: "2026-27", Nature: Professional, Gross: 45_000_00}, t0); err != nil {
		t.Fatal(err)
	}
	x.rate(t, PerSession, 10_000_00, 0, Professional, "2026-04-01")
	x.delivered(t, "2026-09-03", 60)
	st := x.pay(t, "2026-09")
	if st.TDS != 5_500_00 { // 10% of 55,000, all of it from this Rs 10,000 payout
		t.Errorf("TDS %s, want 5,500", st.TDS)
	}
}

// One person on two records would split the limit: same PAN refused, look-alike names warned.
func TestSplitPersonGuards(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	if _, err := x.b.PutFaculty(Faculty{Name: "Dr Asha R.", PAN: "abcpr1234k"}); err == nil {
		t.Fatal("a second record with the same PAN was accepted")
	}
	if _, err := x.b.PutFaculty(Faculty{Name: "A. Rao"}); err != nil {
		t.Fatal(err)
	}
	x.rate(t, PerSession, 1_000_00, 0, Professional, "2026-04-01")
	x.delivered(t, "2026-04-02", 60)
	st := x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-04", CreditDate: "2026-04-30"})
	if !hasText(st.Warnings, "looks like A. Rao") {
		t.Errorf("no look-alike warning: %v", st.Warnings)
	}
	for _, pair := range [][2]string{{"A. Rao", "Asha Rao"}, {"asha  rao", "Asha Rao"}, {"Prof. S Iyer", "Suresh Iyer"}} {
		if !LookAlike(pair[0], pair[1]) {
			t.Errorf("%q and %q not flagged", pair[0], pair[1])
		}
	}
	if LookAlike("Asha Rao", "Bina Rao") || LookAlike("Asha Rao", "Asha Menon") {
		t.Error("different people flagged")
	}
}

// Declaring the year will go over the limit deducts from the first payment.
func TestExpectAboveDeductsFromStart(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	f := x.fac
	f.ExpectAbove = []string{"2026-27"}
	_, err := x.b.PutFaculty(f)
	must(t, err)
	x.rate(t, PerSession, 10_000_00, 0, Professional, "2026-04-01")
	x.delivered(t, "2026-04-02", 60)
	if st := x.pay(t, "2026-04"); st.TDS != 1_000_00 {
		t.Errorf("TDS %s, want 1,000", st.TDS)
	}
}

// Mislead 2: the Act follows the earlier of credit and payment.
func TestActBoundary(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, PerSession, 60_000_00, 0, Professional, "2026-03-01")
	x.delivered(t, "2026-03-20", 60)
	cases := []struct {
		credit, paid Date
		act          Act
		section, ret string
		fy           string
	}{
		{"2026-03-31", "2026-04-02", Act1961, "Section 194J", "Form 26Q", "2025-26"},
		{"2026-04-01", "", Act2025, "Section 393(1), Table Sl. No. 6(iii)", "Form 140", "2026-27"},
		{"2026-04-05", "2026-03-30", Act1961, "Section 194J", "Form 26Q", "2025-26"},
	}
	for _, c := range cases {
		st := x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-03", CreditDate: c.credit, PaidDate: c.paid})
		if st.Act != c.act || st.ReturnForm != c.ret || st.FY != c.fy || cat(t, &st, Professional).Section != c.section {
			t.Errorf("credit %s paid %s: %s %s %s", c.credit, c.paid, st.Act, st.ReturnForm, st.FY)
		}
		if c.act == Act1961 && (st.CertForm != "Form 16A" || cat(t, &st, Professional).Code != "") {
			t.Errorf("1961 payout printed new-Act forms or codes")
		}
	}
	st := x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-03", CreditDate: "2025-03-31"})
	if !hasText(st.Problems, "before 1 April 2025") {
		t.Errorf("a date before the tool's figures was accepted: %v", st.Problems)
	}
}

// Mislead 3: no valid PAN means 20%; an invalid PAN is no PAN.
func TestNoPANRate(t *testing.T) {
	for pan, status := range map[string]string{"": PANMissing, "ABCDE1234": PANInvalid, "ABCXR1234K": PANInvalid, "ABCPR1234K": PANValid} {
		if got := PANStatus(pan, false); got != status {
			t.Errorf("PANStatus(%q) = %s, want %s", pan, got, status)
		}
	}
	if PANStatus("ABCPR1234K", true) != PANInoperative {
		t.Error("inoperative PAN not marked")
	}
	x := newFixture(t, "ABCDE1234")
	x.rate(t, PerSession, 60_000_00, 0, Technical, "2026-04-01")
	x.delivered(t, "2026-04-02", 60)
	st := x.pay(t, "2026-04")
	c := cat(t, st, Technical)
	if c.RateBP != 2000 || st.TDS != 12_000_00 || !c.NoPAN {
		t.Errorf("technical fee, invalid PAN: rate %d TDS %s, want 20%% / 12,000", c.RateBP, st.TDS)
	}
	if !hasText(st.Warnings, "Section 397(2)") {
		t.Errorf("no PAN warning: %v", st.Warnings)
	}
}

// The individual/HUF payer test: below the turnover limit nothing is deducted; unanswered, nothing posts.
func TestPayerTest(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.b.Settings.PayerType = ""
	x.rate(t, PerSession, 60_000_00, 0, Professional, "2026-04-01")
	x.delivered(t, "2026-04-02", 60)
	req := Request{FacultyID: x.fac.ID, Period: "2026-04", CreditDate: "2026-04-30"}
	if st := x.b.Preview(req); !hasText(st.Problems, "payer test") {
		t.Errorf("unanswered payer test did not block: %v", st.Problems)
	}
	x.b.Settings.PayerType = "individual"
	if st := x.b.Preview(req); !hasText(st.Problems, "payer test") {
		t.Errorf("unanswered turnover question did not block")
	}
	x.b.Settings.TurnoverAbove["2026-27"] = "no"
	st := x.b.Preview(req)
	if len(st.Problems) != 0 || st.TDS != 0 || !strings.Contains(cat(t, &st, Professional).Reason, "not above Rs 1 crore") {
		t.Errorf("small proprietor: %v TDS %s", st.Problems, st.TDS)
	}
	x.b.Settings.TurnoverAbove["2026-27"] = "yes"
	if st := x.b.Preview(req); st.TDS != 6_000_00 {
		t.Errorf("proprietor over the limit: TDS %s", st.TDS)
	}
}

// The nature of payment is never assumed.
func TestNatureRequired(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	if _, err := x.b.AddRate(Rate{FacultyID: x.fac.ID, BatchID: x.batch.ID, Basis: PerSession, Unit: 100, From: "2026-04-01"}, t0); err == nil {
		t.Error("a rate with no nature of payment was accepted")
	}
	if _, err := x.b.AddRate(Rate{FacultyID: x.fac.ID, BatchID: x.batch.ID, Basis: PerSession, Unit: 100, Nature: Custom, From: "2026-04-01"}, t0); err == nil {
		t.Error("a custom nature was accepted before it was defined")
	}
}

// Mislead 4: unresolved or unpriced sessions block posting rather than paying zero.
func TestGrossGuards(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.delivered(t, "2026-04-02", 60)
	st := x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-04", CreditDate: "2026-04-30"})
	if !hasText(st.Problems, "has no rate in force") {
		t.Errorf("an unpriced session did not block: %v", st.Problems)
	}
	x.rate(t, PerSession, 1_000_00, 0, Professional, "2026-04-01")
	if _, err := x.b.AddSession(Session{Date: "2026-04-20", BatchID: x.batch.ID, FacultyID: x.fac.ID, Minutes: 60}, t0); err != nil {
		t.Fatal(err)
	}
	st = x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-04", CreditDate: "2026-04-30"})
	if !hasText(st.Problems, "still marked scheduled") {
		t.Errorf("a scheduled session did not block: %v", st.Problems)
	}
	if _, err := x.b.Post(Request{FacultyID: x.fac.ID, Period: "2026-04", CreditDate: "2026-04-30"}, t0); err == nil {
		t.Error("posted with problems")
	}
}

// Rates are picked by the session's date; a batch card beats an any-batch card; a same-day correction wins.
func TestRateResolution(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	if _, err := x.b.AddRate(Rate{FacultyID: x.fac.ID, Basis: PerSession, Unit: 9_999_00, Nature: Professional, From: "2026-04-01"}, t0); err != nil {
		t.Fatal(err)
	}
	x.rate(t, PerSession, 1_000_00, 0, Professional, "2026-04-01")
	x.rate(t, PerSession, 1_200_00, 0, Professional, "2026-04-01") // correction, same date
	x.rate(t, PerHour, 1_500_00, 0, Professional, "2026-04-16")
	x.delivered(t, "2026-04-10", 60)
	x.delivered(t, "2026-04-20", 90)
	st := x.pay(t, "2026-04")
	if st.Gross != 1_200_00+2_250_00 {
		t.Errorf("gross %s, want 1,200 + 2,250", st.Gross)
	}
}

func TestShareOfCollections(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, Share, 0, 2500, Professional, "2026-05-01")
	if _, err := x.b.AddRate(Rate{FacultyID: x.fac.ID, BatchID: x.batch.ID, Basis: Share, ShareBP: 1000, Nature: Professional, From: "2026-05-15"}, t0); err == nil {
		t.Error("a share starting mid-month was accepted")
	}
	st := x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-05", CreditDate: "2026-05-31"})
	if !hasText(st.Problems, "no collection is recorded") {
		t.Errorf("a missing collection was not a problem: %v", st.Problems)
	}
	_, err := x.b.AddCollection(Collection{BatchID: x.batch.ID, Month: "2026-05", Amount: 1_80_000_00}, t0)
	must(t, err)
	_, err = x.b.AddCollection(Collection{BatchID: x.batch.ID, Month: "2026-05", Amount: 2_40_000_00, Note: "late fee receipts"}, t0)
	must(t, err)
	x.delivered(t, "2026-05-04", 120)
	st2 := x.pay(t, "2026-05")
	if st2.Gross != 60_000_00 || st2.TDS != 6_000_00 {
		t.Errorf("25%% of 2,40,000: gross %s TDS %s", st2.Gross, st2.TDS)
	}
	// A session card from mid-June, replacing the share, mixes two bases in one month.
	x.rate(t, PerSession, 1_000_00, 0, Professional, "2026-06-15")
	_, err = x.b.AddCollection(Collection{BatchID: x.batch.ID, Month: "2026-06", Amount: 0}, t0)
	must(t, err)
	st3 := x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-06", CreditDate: "2026-06-30"})
	if !hasText(st3.Problems, "part-way through") {
		t.Errorf("mid-month change from a share not caught: %v", st3.Problems)
	}
}

// A posted payout left at an old figure by a later change is named.
func TestStaleAfterCorrection(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, PerSession, 1_000_00, 0, Professional, "2026-04-01")
	s := x.delivered(t, "2026-04-02", 60)
	x.delivered(t, "2026-04-03", 60)
	x.pay(t, "2026-04")
	p := x.b.ActivePayouts()[0]
	if _, note := x.b.Stale(p); note != "" {
		t.Fatalf("fresh payout stale: %s", note)
	}
	_, err := x.b.SetSessionStatus(s.ID, Cancelled, "faculty did not come", t0)
	must(t, err)
	if now, note := x.b.Stale(p); now != 1_000_00 || !strings.Contains(note, "correct this payout") {
		t.Errorf("stale: %s %q", now, note)
	}
	if !hasText(x.b.CostLedger("2026-27").Stale, "correct this payout") {
		t.Error("cost ledger does not name the stale payout")
	}
	// Correct it: the new one supersedes the old.
	np, err := x.b.Post(Request{FacultyID: x.fac.ID, Period: "2026-04", CreditDate: "2026-04-30", Supersedes: p.ID}, t0)
	must(t, err)
	if x.b.Active(p) || !x.b.Active(np) || np.Statement.Gross != 1_000_00 {
		t.Error("correction did not supersede")
	}
	if _, err := x.b.Post(Request{FacultyID: x.fac.ID, Period: "2026-04", CreditDate: "2026-04-30"}, t0); err == nil {
		t.Error("a second payout for the same month was accepted")
	}
}

// Mislead 6: catch-up larger than the payout leaves a loud shortfall, never a negative net.
func TestShortfallCarried(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, PerSession, 49_000_00, 0, Professional, "2026-04-01")
	x.delivered(t, "2026-04-02", 60)
	x.pay(t, "2026-04")
	x.rate(t, PerSession, 2_000_00, 0, Professional, "2026-05-01")
	x.delivered(t, "2026-05-02", 60)
	st := x.pay(t, "2026-05")
	c := cat(t, st, Professional)
	if st.TDS != 2_000_00 || st.Net != 0 || c.Shortfall != 3_100_00 {
		t.Fatalf("TDS %s net %s short %s; want 2,000 / 0 / 3,100", st.TDS, st.Net, c.Shortfall)
	}
	if !hasText(st.Warnings, "could not be taken from this payout") {
		t.Error("no shortfall warning")
	}
	sf := x.b.Shortfalls()
	if len(sf) != 1 || sf[0].Short != 3_100_00 {
		t.Fatalf("shortfalls %+v", sf)
	}
	x.delivered(t, "2026-06-02", 60)
	if st := x.pay(t, "2026-06"); st.TDS != 2_000_00 || cat(t, st, Professional).Shortfall != 1_300_00 {
		t.Errorf("June: TDS %s", st.TDS)
	}
}

// Replay order: a correction recorded late gives the same year as one recorded in order.
func TestReplayOrderIndependent(t *testing.T) {
	build := func(late bool) Shortfall {
		x := newFixture(t, "ABCPR1234K")
		x.rate(t, PerSession, 20_000_00, 0, Professional, "2026-04-01")
		x.delivered(t, "2026-04-02", 60)
		wrong := x.delivered(t, "2026-04-03", 60)
		if !late {
			_, err := x.b.SetSessionStatus(wrong.ID, Void, "entered twice", t0)
			must(t, err)
		}
		x.pay(t, "2026-04")
		x.sessions(t, "2026-05", 2)
		x.pay(t, "2026-05")
		if late {
			_, err := x.b.SetSessionStatus(wrong.ID, Void, "entered twice", t0)
			must(t, err)
			april := x.b.ActivePayouts()[0]
			_, err = x.b.Post(Request{FacultyID: x.fac.ID, Period: "2026-04", CreditDate: "2026-04-30", PaidDate: "2026-04-30", Supersedes: april.ID}, t0)
			must(t, err)
		}
		s := x.b.yearStatus(x.fac.ID, "2026-27", Professional)
		var gross Paise
		for _, p := range x.b.ActivePayouts() {
			gross += p.Statement.Gross
		}
		s.Section = gross.Plain()
		return s
	}
	inOrder, late := build(false), build(true)
	if inOrder.Section != late.Section || inOrder.Required != late.Required {
		t.Errorf("in order: gross %s required %s; late: gross %s required %s", inOrder.Section, inOrder.Required, late.Section, late.Required)
	}
	if inOrder.Section != "60000.00" || inOrder.Required != 6_000_00 {
		t.Errorf("year: %+v", inOrder)
	}
}

// DRAFT until the figures are confirmed; changing a figure drops the confirmation.
func TestDraftUntilConfirmed(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, PerSession, 1_000_00, 0, Professional, "2026-04-01")
	x.delivered(t, "2026-04-02", 60)
	f := x.b.FiguresFor(Act2025)
	f.Threshold = 30_000_00
	must(t, x.b.SetFigures(Act2025, f))
	st := x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-04", CreditDate: "2026-04-30"})
	if !st.Draft || !hasText(st.Problems, "not confirmed") {
		t.Fatalf("changed figures did not drop the confirmation")
	}
	must(t, x.b.Confirm(Act2025, "Owner", t0))
	if st := x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-04", CreditDate: "2026-04-30"}); st.Draft {
		t.Error("still draft after confirming")
	}
	if err := x.b.SetFigures(Act2025, Figures{}); err == nil {
		t.Error("zero figures accepted")
	}
}

// Voiding takes a payout out of the year.
func TestVoid(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, PerSession, 60_000_00, 0, Professional, "2026-04-01")
	x.delivered(t, "2026-04-02", 60)
	x.pay(t, "2026-04")
	p := x.b.ActivePayouts()[0]
	if _, err := x.b.VoidPayout(p.ID, "", t0); err == nil {
		t.Error("void without a reason accepted")
	}
	_, err := x.b.VoidPayout(p.ID, "paid in error", t0)
	must(t, err)
	if len(x.b.ActivePayouts()) != 0 || len(x.b.Payouts) != 2 {
		t.Error("void did not keep the original and withdraw it")
	}
}

func TestOldRateRefused(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	if _, err := x.b.AddRate(Rate{FacultyID: x.fac.ID, BatchID: x.batch.ID, Basis: PerSession, Unit: 100, Nature: Professional, From: "2025-03-31"}, t0); err == nil {
		t.Error("a rate before FY 2025-26 was accepted")
	}
}

// Review: the catch-up on earlier fees uses the rate at the time tax is
// deducted, not the rate stored on a payout posted below the limit.
func TestCatchUpAtRateWhenDeducted(t *testing.T) {
	// No PAN in April, PAN given in May, the year crosses in June: 10% on all of it.
	x := newFixture(t, "")
	x.rate(t, PerSession, 2_500_00, 0, Professional, "2026-04-01")
	x.sessions(t, "2026-04", 8)
	x.pay(t, "2026-04")
	x.fac.PAN = "ABCPR1234K"
	_, err := x.b.PutFaculty(x.fac)
	must(t, err)
	x.sessions(t, "2026-05", 10)
	x.pay(t, "2026-05")
	x.sessions(t, "2026-06", 6)
	if st := x.pay(t, "2026-06"); st.TDS != 6_000_00 {
		t.Errorf("PAN given before crossing: TDS %s, want 6,000 (10%% of 60,000)", st.TDS)
	}
	if s := x.b.Shortfalls(); len(s) != 0 {
		t.Errorf("phantom shortfall: %+v", s)
	}

	// Valid PAN in April and May, marked inoperative before the crossing payout: 20% on all of it.
	y := newFixture(t, "ABCPR1234K")
	y.rate(t, PerSession, 2_500_00, 0, Professional, "2026-04-01")
	y.sessions(t, "2026-04", 8)
	y.pay(t, "2026-04")
	y.sessions(t, "2026-05", 10)
	y.pay(t, "2026-05")
	y.fac.PANInoperative = true
	_, err = y.b.PutFaculty(y.fac)
	must(t, err)
	y.sessions(t, "2026-06", 6)
	if st := y.pay(t, "2026-06"); st.TDS != 12_000_00 {
		t.Errorf("PAN inoperative at crossing: TDS %s, want 12,000 (20%% of 60,000)", st.TDS)
	}
	// A later payout does not catch the waiting fees up again at its own rate.
	y.fac.PANInoperative = false
	_, err = y.b.PutFaculty(y.fac)
	must(t, err)
	y.sessions(t, "2026-07", 4)
	if st := y.pay(t, "2026-07"); st.TDS != 1_000_00 {
		t.Errorf("after the crossing: TDS %s, want 1,000 (10%% of this payout only)", st.TDS)
	}
	if s := y.b.Shortfalls(); len(s) != 0 {
		t.Errorf("phantom shortfall: %+v", s)
	}
}

// Review: a correction of a paid payout says what is left to pay or recover,
// so the month is not paid twice.
func TestCorrectionShowsDifference(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, PerSession, 2_500_00, 0, Professional, "2026-11-01")
	var first Session
	for i := 1; i <= 24; i++ {
		s := x.delivered(t, Date("2026-11-"+twoDigit(i)), 60)
		if i == 1 {
			first = s
		}
	}
	p, err := x.b.Post(Request{FacultyID: x.fac.ID, Period: "2026-11", CreditDate: "2026-11-30", PaidDate: "2026-12-02"}, t0)
	must(t, err)
	if p.Statement.Net != 54_000_00 || p.Statement.ToPay != 54_000_00 {
		t.Fatalf("first payout net %s to pay %s, want 54,000", p.Statement.Net, p.Statement.ToPay)
	}
	_, err = x.b.SetSessionStatus(first.ID, Cancelled, "not held", t0)
	must(t, err)
	st := x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-11", CreditDate: "2026-11-30", PaidDate: "2026-12-02", Supersedes: p.ID})
	if st.Net != 51_750_00 || st.PriorNet != 54_000_00 || st.ToPay != -2_250_00 {
		t.Errorf("net %s prior %s to pay %s, want 51,750 / 54,000 / -2,250", st.Net, st.PriorNet, st.ToPay)
	}
	if !hasText(st.Warnings, "2,250.00 too much") {
		t.Errorf("no overpaid warning: %v", st.Warnings)
	}
	// The same correction of a payout not marked paid leaves the whole net to pay, and says so.
	q, err := x.b.Post(Request{FacultyID: x.fac.ID, Period: "2026-11", CreditDate: "2026-11-30", Supersedes: p.ID}, t0)
	must(t, err)
	_, err = x.b.SetSessionStatus(first.ID, Delivered, "it was held after all", t0)
	must(t, err)
	st = x.b.Preview(Request{FacultyID: x.fac.ID, Period: "2026-11", CreditDate: "2026-11-30", Supersedes: q.ID})
	if st.ToPay != st.Net || !hasText(st.Warnings, "not marked paid") {
		t.Errorf("unpaid prior: to pay %s net %s, warnings %v", st.ToPay, st.Net, st.Warnings)
	}
}
