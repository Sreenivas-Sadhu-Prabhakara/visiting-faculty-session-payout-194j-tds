package ledger

import (
	"fmt"
	"sort"
)

// Deduction is tax taken from one payout in one nature.
type Deduction struct {
	PayoutID    string  `json:"payoutId"`
	FacultyID   string  `json:"facultyId"`
	FacultyName string  `json:"facultyName"`
	PAN         string  `json:"pan"`
	Date        Date    `json:"date"`
	Gross       Paise   `json:"gross"`
	Amount      Paise   `json:"amount"`
	RateBP      BP      `json:"rateBP"`
	Deposited   Paise   `json:"deposited"`
	Slices      []Slice `json:"slices"`
}

// Slice is the part of a deduction paid by one challan.
type Slice struct {
	ChallanID string `json:"challanId"`
	Date      Date   `json:"date"`
	Amount    Paise  `json:"amount"`
	Late      bool   `json:"late"`
	MonthsA   int    `json:"monthsFromDate"`
	MonthsB   int    `json:"monthsCalendar"`
	Interest  Paise  `json:"interest"`
	Running   bool   `json:"running"` // not deposited yet: interest to the as-of day
}

// MonthStatus is one month's deductions of one nature against the deposits made for them.
type MonthStatus struct {
	Month        Month       `json:"month"`
	Nature       Nature      `json:"nature"`
	Label        string      `json:"label"`
	Act          Act         `json:"act"`
	Code         string      `json:"code"`
	Due          Date        `json:"due"`
	DepositRule  string      `json:"depositRule"`
	Deducted     Paise       `json:"deducted"`
	Deposited    Paise       `json:"deposited"`
	Outstanding  Paise       `json:"outstanding"`
	Excess       Paise       `json:"excess"`
	State        string      `json:"state"` // on-time, late, overdue, not-due, nothing
	Text         string      `json:"text"`
	InterestHigh Paise       `json:"interestHigh"`
	InterestLow  Paise       `json:"interestLow"`
	InterestNote string      `json:"interestNote"`
	AtRisk       Paise       `json:"atRisk"` // about 30% of the fees whose tax is not deposited
	Deductions   []Deduction `json:"deductions"`
	Challans     []Challan   `json:"challans"`
}

// Shortfall is tax due in a year that no payout has deducted.
type Shortfall struct {
	FacultyID   string `json:"facultyId"`
	FacultyName string `json:"facultyName"`
	FY          string `json:"fy"`
	Nature      Nature `json:"nature"`
	Label       string `json:"label"`
	Required    Paise  `json:"required"`
	Deducted    Paise  `json:"deducted"`
	Short       Paise  `json:"short"`
	Section     string `json:"section"`
}

// Deductions lists every deduction in force, oldest first.
func (b *Book) Deductions() map[string][]Deduction {
	out := map[string][]Deduction{}
	for _, p := range b.ActivePayouts() {
		st := p.Statement
		for _, c := range st.Categories {
			if c.Deducted <= 0 {
				continue
			}
			key := string(st.DeductionDate.Month()) + "|" + string(c.Nature)
			out[key] = append(out[key], Deduction{PayoutID: p.ID, FacultyID: st.FacultyID, FacultyName: st.FacultyName,
				PAN: st.PAN, Date: st.DeductionDate, Gross: c.Gross, Amount: c.Deducted, RateBP: c.RateBP, Slices: []Slice{}})
		}
	}
	for k := range out {
		sort.SliceStable(out[k], func(i, j int) bool { return out[k][i].Date < out[k][j].Date })
	}
	return out
}

// Deposits matches each month's deductions with the deposits made for them,
// oldest deduction first, and works the interest on anything late. asOf is
// the day to work interest to on tax still not deposited.
func (b *Book) Deposits(asOf Date) []MonthStatus {
	deds := b.Deductions()
	chs := map[string][]Challan{}
	for _, c := range b.ActiveChallans() {
		key := string(c.Month) + "|" + string(c.Nature)
		chs[key] = append(chs[key], c)
		if _, ok := deds[key]; !ok {
			deds[key] = []Deduction{}
		}
	}
	var out []MonthStatus
	for key, list := range deds {
		var m MonthStatus
		ch := chs[key]
		sort.SliceStable(ch, func(i, j int) bool { return ch[i].Date < ch[j].Date })
		if len(list) > 0 {
			m.Month, m.Nature = list[0].Date.Month(), natureOfKey(key)
		} else {
			m.Month, m.Nature = ch[0].Month, ch[0].Nature
		}
		m.Act = ActFor(m.Month.First())
		rules := RulesFor(m.Act)
		m.Label = NatureLabel(m.Nature, b.FiguresFor(m.Act))
		m.Code = rules.Code[m.Nature]
		m.Due = DepositDue(m.Month.First())
		m.DepositRule = rules.DepositRule
		m.Challans = ch
		if m.Challans == nil {
			m.Challans = []Challan{}
		}
		for _, c := range ch {
			m.Deposited += c.Amount
		}

		// Allocate the deposits, oldest first, across the deductions, oldest first.
		ci, left := 0, Paise(0)
		if len(ch) > 0 {
			left = ch[0].Amount
		}
		lateBP := rules.InterestLateBP
		for i := range list {
			d := &list[i]
			m.Deducted += d.Amount
			need := d.Amount
			for need > 0 && ci < len(ch) {
				if left == 0 {
					ci++
					if ci < len(ch) {
						left = ch[ci].Amount
					}
					continue
				}
				take := min(need, left)
				s := Slice{ChallanID: ch[ci].ID, Date: ch[ci].Date, Amount: take}
				b.interest(&s, d.Date, ch[ci].Date, m.Due, lateBP)
				d.Slices = append(d.Slices, s)
				d.Deposited += take
				need -= take
				left -= take
			}
			if need > 0 {
				s := Slice{Amount: need, Running: true}
				if m.Due.Before(asOf) {
					b.interest(&s, d.Date, asOf, m.Due, lateBP)
				}
				d.Slices = append(d.Slices, s)
				m.Outstanding += need
				if d.RateBP > 0 {
					// the fee whose tax is not deposited, scaled from the tax
					fee := Paise(int64(need) * 10000 / int64(d.RateBP))
					m.AtRisk += ApplyBP(fee, rules.DisallowBP)
				}
			}
			for _, s := range d.Slices {
				// Calendar months touched is never fewer than months counted
				// from the date, so it is the high reading.
				m.InterestHigh += ApplyBP(s.Amount, BP(int64(lateBP)*int64(s.MonthsB)))
				m.InterestLow += ApplyBP(s.Amount, BP(int64(lateBP)*int64(s.MonthsA)))
			}
		}
		if m.Deposited > m.Deducted {
			m.Excess = m.Deposited - m.Deducted
		}
		m.Deductions = list
		late := false
		for _, d := range list {
			for _, s := range d.Slices {
				if s.Late {
					late = true
				}
			}
		}
		switch {
		case m.Deducted == 0:
			m.State, m.Text = "nothing", "Deposits are recorded for this month but no deduction in force matches them."
		case m.Outstanding > 0 && m.Due.Before(asOf):
			m.State = "overdue"
			m.Text = fmt.Sprintf("Rs %s deducted in %s is NOT deposited and was due by %s.", m.Outstanding, m.Month, m.Due)
		case m.Outstanding > 0:
			m.State = "not-due"
			m.Text = fmt.Sprintf("Rs %s deducted in %s is still to be deposited, by %s.", m.Outstanding, m.Month, m.Due)
		case late:
			m.State, m.Text = "late", fmt.Sprintf("Deposited in full, but after %s.", m.Due)
		default:
			m.State, m.Text = "on-time", fmt.Sprintf("Deposited in full by %s.", m.Due)
		}
		if m.InterestHigh > 0 {
			m.InterestNote = fmt.Sprintf("Interest at %s%% a month or part of a month from the date of deduction (%s). The phrase is read two ways: counting months from the date of deduction gives Rs %s; counting every calendar month touched gives Rs %s. The higher is shown; settle the figure with your accountant or TRACES.",
				lateBP.Plain(), rules.InterestSection, m.InterestLow, m.InterestHigh)
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Month != out[j].Month {
			return out[i].Month > out[j].Month
		}
		return out[i].Nature < out[j].Nature
	})
	return out
}

func natureOfKey(key string) Nature {
	for i := len(key) - 1; i >= 0; i-- {
		if key[i] == '|' {
			return Nature(key[i+1:])
		}
	}
	return ""
}

// interest fills a slice's months and interest. Nothing is owed on a deposit
// made by the due date; after it, interest runs from the date of deduction.
// The higher of the two readings of "month or part of a month" is charged.
func (b *Book) interest(s *Slice, deducted, paid, due Date, rate BP) {
	if !due.Before(paid) {
		return
	}
	s.Late = !s.Running
	s.MonthsA, s.MonthsB = MonthsOrPart(deducted, paid)
	high := max(s.MonthsA, s.MonthsB)
	s.Interest = ApplyBP(s.Amount, BP(int64(rate)*int64(high)))
}

// Shortfalls lists tax due in a year that no payout has deducted, worked by
// replaying every payout and opening amount in force. A correction recorded
// late gives the same answer as one recorded in order.
func (b *Book) Shortfalls() []Shortfall {
	type key struct {
		f, fy string
		n     Nature
	}
	seen := map[key]bool{}
	var out []Shortfall
	for _, p := range b.ActivePayouts() {
		for _, c := range p.Statement.Categories {
			k := key{p.Statement.FacultyID, p.Statement.FY, c.Nature}
			if seen[k] {
				continue
			}
			seen[k] = true
			s := b.yearStatus(k.f, k.fy, k.n)
			if s.Short > 0 {
				s.Section = RulesFor(p.Statement.Act).InterestSection
				s.FacultyName = p.Statement.FacultyName
				if f, ok := b.FindFaculty(k.f); ok {
					s.FacultyName = f.Name
				}
				s.Label = NatureLabel(k.n, b.FiguresFor(p.Statement.Act))
				out = append(out, s)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].FacultyName < out[j].FacultyName })
	return out
}

// yearStatus works out what was due and what was deducted for one person,
// year and nature, from the entries in force.
func (b *Book) yearStatus(facultyID, fy string, n Nature) Shortfall {
	s := Shortfall{FacultyID: facultyID, FY: fy, Nature: n}
	y := b.yearFor(facultyID, fy, n, "")
	total := y.gross + y.openGross
	var act Act = Act2025
	if start, err := fyStartYear(fy); err == nil && start < 2026 {
		act = Act1961
	}
	fig := b.FiguresFor(act)
	expected := false
	if f, ok := b.FindFaculty(facultyID); ok {
		for _, e := range f.ExpectAbove {
			expected = expected || e == fy
		}
	}
	exempt, _, _ := b.payerExempt(fy)
	if !exempt && (total > fig.ThresholdFor(n) || expected) {
		openRate := fig.RateFor(n)
		if f, ok := b.FindFaculty(facultyID); ok && PANStatus(f.PAN, f.PANInoperative) != PANValid && fig.NoPANBP > openRate {
			openRate = fig.NoPANBP
		}
		if y.firstDue != "" {
			openRate = y.firstDueBP // the rate the payout that crossed caught them up at
		}
		s.Required = y.required + y.caughtUp(openRate)
	}
	s.Deducted = y.deducted
	if s.Required > s.Deducted {
		s.Short = s.Required - s.Deducted
	}
	return s
}
