package ledger

import (
	"strings"
	"testing"
)

// A centre that pays Rs 60,000 professional fees on the given date (one session).
func paidOn(t *testing.T, d Date) *fixture {
	t.Helper()
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, PerSession, 60_000_00, 0, Professional, d.Month().First())
	x.delivered(t, d.Month().First(), 60)
	_, err := x.b.Post(Request{FacultyID: x.fac.ID, Period: d.Month(), CreditDate: d, PaidDate: d}, t0)
	must(t, err)
	return x
}

func challan(t *testing.T, x *fixture, m Month, d Date, amt Paise) {
	t.Helper()
	_, err := x.b.AddChallan(Challan{Month: m, Nature: Professional, Date: d, Amount: amt, BSR: "0510308", Serial: "00042"}, t0)
	must(t, err)
}

// Mislead 5: tax deducted is not "fine" until it is deposited.
func TestDepositOverdueIsLoud(t *testing.T) {
	x := paidOn(t, "2027-01-10")
	m := x.b.Deposits("2027-02-08")
	if len(m) != 1 || m[0].State != "overdue" || m[0].Outstanding != 6_000_00 {
		t.Fatalf("%+v", m)
	}
	// running interest to the as-of day: 10 Jan to 8 Feb is 1 month from the date, 2 calendar months
	if m[0].InterestLow != 90_00 || m[0].InterestHigh != 180_00 {
		t.Errorf("interest %s / %s, want 90 / 180", m[0].InterestLow, m[0].InterestHigh)
	}
	if m[0].AtRisk != 18_000_00 {
		t.Errorf("at risk %s, want 30%% of 60,000", m[0].AtRisk)
	}
	if s := x.b.Deposits("2027-02-07"); s[0].State != "not-due" || s[0].InterestHigh != 0 {
		t.Errorf("on the due day: %+v", s[0])
	}
}

func TestDepositOnTimeAndLate(t *testing.T) {
	x := paidOn(t, "2027-01-10")
	challan(t, x, "2027-01", "2027-02-07", 6_000_00)
	if m := x.b.Deposits("2027-06-01"); m[0].State != "on-time" || m[0].InterestHigh != 0 {
		t.Errorf("on time: %+v", m[0])
	}
	y := paidOn(t, "2027-01-31")
	challan(t, y, "2027-01", "2027-03-08", 6_000_00)
	m := y.b.Deposits("2027-06-01")[0]
	// 31 Jan to 8 Mar: 2 months from the date, 3 calendar months; 1.5% a month on 6,000
	if m.State != "late" || m.InterestLow != 180_00 || m.InterestHigh != 270_00 {
		t.Errorf("late: %s %s / %s", m.State, m.InterestLow, m.InterestHigh)
	}
	if !strings.Contains(m.InterestNote, "Section 398") {
		t.Errorf("note: %s", m.InterestNote)
	}
}

func TestMarchDueEndApril(t *testing.T) {
	x := paidOn(t, "2026-03-20")
	challan(t, x, "2026-03", "2026-04-29", 6_000_00)
	m := x.b.Deposits("2026-06-01")[0]
	if m.Due != "2026-04-30" || m.State != "on-time" || m.Act != Act1961 || m.DepositRule != "Rule 30, Income-tax Rules 1962" {
		t.Errorf("March: %+v", m)
	}
}

func TestDepositSplitAndExcess(t *testing.T) {
	x := paidOn(t, "2027-01-10")
	challan(t, x, "2027-01", "2027-02-05", 4_000_00)
	challan(t, x, "2027-01", "2027-02-20", 3_000_00)
	m := x.b.Deposits("2027-06-01")[0]
	if m.State != "late" || m.Excess != 1_000_00 || m.Outstanding != 0 {
		t.Errorf("split: %+v", m)
	}
	// only the late Rs 2,000 draws interest: 10 Jan to 20 Feb = 2 months either way
	if m.InterestHigh != 60_00 || m.InterestLow != 60_00 {
		t.Errorf("interest on the late part: %s / %s", m.InterestLow, m.InterestHigh)
	}
	if _, err := x.b.AddChallan(Challan{Month: "2027-01", Nature: Professional, Date: "2027-02-05", Amount: 1}, t0); err == nil {
		t.Error("a challan without BSR code and serial was accepted")
	}
}

func TestQuarterCertificateInputs(t *testing.T) {
	x := paidOn(t, "2027-01-10")
	q, err := x.b.QuarterInputs("2026-27", 4, "2027-03-01")
	must(t, err)
	if q.CertForm != "Form 131" || q.ReturnForm != "Form 140" || q.CertDue != "2027-06-15" || len(q.Certificates) != 1 {
		t.Fatalf("%+v", q)
	}
	c := q.Certificates[0]
	if c.Ready || !strings.Contains(strings.Join(c.Problems, " "), "not deposited") {
		t.Errorf("undeposited tax reads as ready: %+v", c)
	}
	challan(t, x, "2027-01", "2027-02-06", 6_000_00)
	q, _ = x.b.QuarterInputs("2026-27", 4, "2027-03-01")
	c = q.Certificates[0]
	if !c.Ready || c.Code != "1027" || len(c.ChallanList) != 1 || c.ChallanList[0].BSR != "0510308" {
		t.Errorf("deposited: %+v", c)
	}
	var sb strings.Builder
	must(t, WriteCertificatesCSV(&sb, q))
	out := sb.String()
	if !strings.HasPrefix(out, "Working layout of this tool only") || !strings.Contains(out, "60000.00,10,6000.00,6000.00,0510308,2027-02-06,00042") {
		t.Errorf("csv:\n%s", out)
	}
	old := paidOn(t, "2026-02-10")
	q, _ = old.b.QuarterInputs("2025-26", 4, "2026-03-01")
	if q.CertForm != "Form 16A" || q.ReturnForm != "Form 26Q" {
		t.Errorf("2025-26 Q4 forms: %s %s", q.CertForm, q.ReturnForm)
	}
}

func TestCostLedgerAndUnpaid(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	x.rate(t, PerSession, 2_000_00, 0, Professional, "2026-04-01")
	x.sessions(t, "2026-04", 3)
	x.pay(t, "2026-04")
	x.delivered(t, "2026-05-04", 60)
	c := x.b.CostLedger("2026-27")
	if c.Total.Gross != 6_000_00 || len(c.ByBatch) != 1 || c.ByBatch[0].Sessions != 3 {
		t.Errorf("costs %+v", c)
	}
	if len(c.Unpaid) != 1 || c.Unpaid[0].Month != "2026-05" {
		t.Errorf("delivered but unpaid session not listed: %+v", c.Unpaid)
	}
}

func TestImportSessionsAllOrNothing(t *testing.T) {
	x := newFixture(t, "ABCPR1234K")
	bad := "date,batch,faculty,minutes\n2026-04-02,jee 2027 morning,ASHA RAO,60\n2026-04-03,Nope,Asha Rao,60\n"
	if _, err := x.b.ImportSessions(strings.NewReader(bad), t0); err == nil || len(x.b.Sessions) != 0 {
		t.Fatalf("a bad file was partly imported: %v", err)
	}
	good := "\ufeffDate,Batch,Faculty,Minutes,Topic,Status\n2026-04-02,jee 2027 morning,ASHA RAO,60,Kinematics,delivered\n2026-04-03,JEE 2027 Morning,Asha Rao,90,,\n"
	n, err := x.b.ImportSessions(strings.NewReader(good), t0)
	must(t, err)
	if n != 2 || x.b.Sessions[0].Status != Delivered || x.b.Sessions[1].Status != Scheduled {
		t.Errorf("imported %d %+v", n, x.b.Sessions)
	}
}
