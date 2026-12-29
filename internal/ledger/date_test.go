package ledger

import "testing"

func TestFYAndQuarter(t *testing.T) {
	cases := []struct {
		d  Date
		fy string
		q  int
	}{{"2026-03-31", "2025-26", 4}, {"2026-04-01", "2026-27", 1}, {"2026-06-30", "2026-27", 1}, {"2026-07-01", "2026-27", 2}, {"2027-01-15", "2026-27", 4}, {"2027-02-01", "2026-27", 4}}
	for _, c := range cases {
		if c.d.FY() != c.fy || c.d.Quarter() != c.q {
			t.Errorf("%s: FY %s Q%d, want %s Q%d", c.d, c.d.FY(), c.d.Quarter(), c.fy, c.q)
		}
	}
}

func TestDepositDue(t *testing.T) {
	cases := map[Date]Date{"2026-03-05": "2026-04-30", "2026-03-31": "2026-04-30", "2026-04-30": "2026-05-07", "2026-12-31": "2027-01-07", "2027-01-10": "2027-02-07"}
	for in, want := range cases {
		if got := DepositDue(in); got != want {
			t.Errorf("DepositDue(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestQuarterDates(t *testing.T) {
	want := [][2]Date{{"2026-07-31", "2026-08-15"}, {"2026-10-31", "2026-11-15"}, {"2027-01-31", "2027-02-15"}, {"2027-05-31", "2027-06-15"}}
	for q := 1; q <= 4; q++ {
		if r, c := ReturnDue("2026-27", q), CertificateDue("2026-27", q); r != want[q-1][0] || c != want[q-1][1] {
			t.Errorf("Q%d: %s %s", q, r, c)
		}
	}
	m, _ := QuarterMonths("2026-27", 4)
	if m[0] != "2027-01" || m[2] != "2027-03" {
		t.Errorf("Q4 months %v", m)
	}
}

func TestMonthsOrPart(t *testing.T) {
	cases := []struct {
		a, b      Date
		from, cal int
	}{
		{"2027-01-10", "2027-02-12", 2, 2},
		{"2027-01-31", "2027-02-01", 1, 2},
		{"2027-01-31", "2027-03-08", 2, 3},
		{"2027-01-15", "2027-03-14", 2, 3},
		{"2027-01-15", "2027-03-15", 2, 3},
		{"2027-01-15", "2027-03-16", 3, 3},
		{"2027-01-31", "2027-02-28", 1, 2}, // clamped anniversary: 28 Feb is one month on
		{"2027-01-10", "2027-01-10", 0, 0},
	}
	for _, c := range cases {
		f, k := MonthsOrPart(c.a, c.b)
		if f != c.from || k != c.cal {
			t.Errorf("%s to %s: %d / %d, want %d / %d", c.a, c.b, f, k, c.from, c.cal)
		}
		if k < f {
			t.Errorf("calendar reading below from-date reading for %s to %s", c.a, c.b)
		}
	}
}
