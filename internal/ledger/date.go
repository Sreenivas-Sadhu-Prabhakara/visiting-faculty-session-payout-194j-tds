package ledger

import (
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day as "YYYY-MM-DD". The empty string means not given.
type Date string

// Month is a calendar month as "YYYY-MM".
type Month string

// ParseDate reads a YYYY-MM-DD date. Blank gives the empty Date.
func ParseDate(raw string) (Date, error) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return "", nil
	}
	parsed, err := time.Parse("2006-01-02", t)
	if err != nil {
		return "", fmt.Errorf("%q is not a date: use YYYY-MM-DD", raw)
	}
	return Date(parsed.Format("2006-01-02")), nil
}

// ParseMonth reads a YYYY-MM month.
func ParseMonth(raw string) (Month, error) {
	t := strings.TrimSpace(raw)
	parsed, err := time.Parse("2006-01", t)
	if err != nil {
		return "", fmt.Errorf("%q is not a month: use YYYY-MM", raw)
	}
	return Month(parsed.Format("2006-01")), nil
}

func (d Date) time() time.Time {
	t, _ := time.Parse("2006-01-02", string(d))
	return t
}

func dateOf(t time.Time) Date { return Date(t.Format("2006-01-02")) }

// Before reports d < o. Dates compare as strings because the format is fixed.
func (d Date) Before(o Date) bool { return d < o }

// Month is the month the date falls in.
func (d Date) Month() Month { return Month(string(d)[:7]) }

// First is the first day of the month.
func (m Month) First() Date { return Date(string(m) + "-01") }

// Last is the last day of the month.
func (m Month) Last() Date {
	return dateOf(m.First().time().AddDate(0, 1, -1))
}

// Contains reports whether d falls in the month.
func (m Month) Contains(d Date) bool { return d != "" && d.Month() == m }

// FY is the Indian financial year (tax year) the date falls in, "2026-27".
func (d Date) FY() string {
	t := d.time()
	y := t.Year()
	if t.Month() < time.April {
		y--
	}
	return fmt.Sprintf("%d-%02d", y, (y+1)%100)
}

// fyStartYear reads the first calendar year of "2026-27".
func fyStartYear(fy string) (int, error) {
	var a, b int
	if _, err := fmt.Sscanf(fy, "%4d-%2d", &a, &b); err != nil || (a+1)%100 != b {
		return 0, fmt.Errorf("%q is not a financial year: use 2026-27", fy)
	}
	return a, nil
}

// ParseFY checks a "2026-27" financial year.
func ParseFY(raw string) (string, error) {
	t := strings.TrimSpace(raw)
	if _, err := fyStartYear(t); err != nil {
		return "", err
	}
	return t, nil
}

// Quarter is the quarter of the financial year, 1 (Apr–Jun) to 4 (Jan–Mar).
func (d Date) Quarter() int {
	m := int(d.time().Month())
	return ((m+8)%12)/3 + 1
}

// QuarterMonths lists the three months of a quarter of a financial year.
func QuarterMonths(fy string, q int) ([]Month, error) {
	y, err := fyStartYear(fy)
	if err != nil {
		return nil, err
	}
	if q < 1 || q > 4 {
		return nil, fmt.Errorf("quarter %d is not 1 to 4", q)
	}
	start := time.Date(y, time.April, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 3*(q-1), 0)
	var out []Month
	for i := 0; i < 3; i++ {
		out = append(out, Month(start.AddDate(0, i, 0).Format("2006-01")))
	}
	return out, nil
}

// DepositDue is the last day to deposit tax deducted on d: the 7th of the
// next month, or 30 April for tax deducted in March.
func DepositDue(d Date) Date {
	t := d.time()
	if t.Month() == time.March {
		return Date(fmt.Sprintf("%d-04-30", t.Year()))
	}
	return dateOf(time.Date(t.Year(), t.Month(), 7, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0))
}

// ReturnDue and CertificateDue are the quarterly statement and certificate
// dates: 31 Jul / 31 Oct / 31 Jan / 31 May and 15 Aug / 15 Nov / 15 Feb / 15 Jun.
func ReturnDue(fy string, q int) Date      { return quarterDate(fy, q, 31, [4]time.Month{7, 10, 1, 5}) }
func CertificateDue(fy string, q int) Date { return quarterDate(fy, q, 15, [4]time.Month{8, 11, 2, 6}) }

func quarterDate(fy string, q, day int, months [4]time.Month) Date {
	y, err := fyStartYear(fy)
	if err != nil || q < 1 || q > 4 {
		return ""
	}
	if q >= 3 {
		y++
	}
	return dateOf(time.Date(y, months[q-1], day, 0, 0, 0, 0, time.UTC))
}

// MonthsOrPart counts "months or part of a month" from one date to a later
// one, two ways, because the phrase is read both ways:
//   - from the date: each month counted from the starting day, a part month
//     counted whole (10 Jan to 12 Feb is 2);
//   - calendar months touched: every calendar month the period falls in
//     (31 Jan to 1 Feb is 2).
//
// A period of a day or more is at least one month either way. to on or
// before from gives 0.
func MonthsOrPart(from, to Date) (fromDate, calendar int) {
	if from == "" || to == "" || !from.Before(to) {
		return 0, 0
	}
	a, b := from.time(), to.time()
	calendar = (b.Year()-a.Year())*12 + int(b.Month()-a.Month()) + 1
	n := (b.Year()-a.Year())*12 + int(b.Month()-a.Month())
	// how far past the anniversary in the last month
	if addMonthsClamped(a, n).Before(b) {
		n++
	}
	if n < 1 {
		n = 1
	}
	return n, calendar
}

// addMonthsClamped moves t on by n months, landing on the last day of a
// shorter month rather than spilling into the next (31 Jan + 1 = 28/29 Feb).
func addMonthsClamped(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	day := t.Day()
	if day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}
