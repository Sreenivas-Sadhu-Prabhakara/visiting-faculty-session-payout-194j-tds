package ledger

import (
	"fmt"
	"sort"
)

// CertRow is one deduction as it goes on a quarterly certificate.
type CertRow struct {
	PayoutID  string  `json:"payoutId"`
	Period    Month   `json:"period"`
	Date      Date    `json:"date"`
	Gross     Paise   `json:"gross"`
	TDS       Paise   `json:"tds"`
	RateBP    BP      `json:"rateBP"`
	Deposited Paise   `json:"deposited"`
	Challans  []Slice `json:"challans"`
}

// Certificate is the inputs for one faculty member's quarterly certificate in one nature.
type Certificate struct {
	FacultyID   string    `json:"facultyId"`
	FacultyName string    `json:"facultyName"`
	PAN         string    `json:"pan"`
	PANStatus   string    `json:"panStatus"`
	Nature      Nature    `json:"nature"`
	Label       string    `json:"label"`
	Section     string    `json:"section"`
	Code        string    `json:"code"`
	Rows        []CertRow `json:"rows"`
	Gross       Paise     `json:"gross"`
	TDS         Paise     `json:"tds"`
	Deposited   Paise     `json:"deposited"`
	Ready       bool      `json:"ready"`
	Problems    []string  `json:"problems"`
	ChallanList []Challan `json:"challanList"`
}

// Quarter is the certificate inputs for a quarter.
type Quarter struct {
	FY           string        `json:"fy"`
	Q            int           `json:"q"`
	Act          Act           `json:"act"`
	ActName      string        `json:"actName"`
	ReturnForm   string        `json:"returnForm"`
	CertForm     string        `json:"certificateForm"`
	ReturnDue    Date          `json:"returnDue"`
	CertDue      Date          `json:"certificateDue"`
	LateFee      string        `json:"lateFee"`
	Certificates []Certificate `json:"certificates"`
	NilDeduction []string      `json:"nilDeduction"` // paid in the quarter with nothing deducted
	Centre       string        `json:"centre"`
	TAN          string        `json:"tan"`
}

// QuarterInputs gathers what each faculty member's quarterly certificate and
// the quarter's statement need: every deduction made in the quarter, and the
// deposit (BSR code, date, serial) that paid it.
func (b *Book) QuarterInputs(fy string, q int, asOf Date) (Quarter, error) {
	months, err := QuarterMonths(fy, q)
	if err != nil {
		return Quarter{}, err
	}
	out := Quarter{FY: fy, Q: q, ReturnDue: ReturnDue(fy, q), CertDue: CertificateDue(fy, q),
		Certificates: []Certificate{}, NilDeduction: []string{}, Centre: b.Settings.Centre, TAN: b.Settings.TAN}
	out.Act = ActFor(months[0].First())
	r := RulesFor(out.Act)
	out.ActName, out.ReturnForm, out.CertForm = r.Name, r.ReturnForm, r.CertificateForm
	out.LateFee = fmt.Sprintf("A statement filed after %s draws a fee of Rs 200 a day, capped at the tax (%s).", out.ReturnDue, r.LateFeeSection)
	inQuarter := map[Month]bool{months[0]: true, months[1]: true, months[2]: true}

	alloc := map[string][]Slice{} // payoutID|nature -> slices
	chByKey := map[string][]Challan{}
	for _, m := range b.Deposits(asOf) {
		for _, d := range m.Deductions {
			alloc[d.PayoutID+"|"+string(m.Nature)] = d.Slices
		}
		chByKey[string(m.Month)+"|"+string(m.Nature)] = m.Challans
	}

	certs := map[string]*Certificate{}
	var order []string
	nil0 := map[string]bool{}
	for _, p := range b.ActivePayouts() {
		st := p.Statement
		if !inQuarter[st.DeductionDate.Month()] {
			continue
		}
		for _, c := range st.Categories {
			if c.Deducted == 0 {
				if !nil0[st.FacultyName] {
					nil0[st.FacultyName] = true
					out.NilDeduction = append(out.NilDeduction, st.FacultyName)
				}
				continue
			}
			key := st.FacultyID + "|" + string(c.Nature)
			ct, ok := certs[key]
			if !ok {
				ct = &Certificate{FacultyID: st.FacultyID, FacultyName: st.FacultyName, PAN: st.PAN, PANStatus: st.PANStatus,
					Nature: c.Nature, Label: c.Label, Section: c.Section, Code: c.Code, Rows: []CertRow{}, Problems: []string{}, ChallanList: []Challan{}}
				certs[key] = ct
				order = append(order, key)
			}
			row := CertRow{PayoutID: p.ID, Period: st.Period, Date: st.DeductionDate, Gross: c.Gross, TDS: c.Deducted, RateBP: c.RateBP, Challans: []Slice{}}
			for _, s := range alloc[p.ID+"|"+string(c.Nature)] {
				if !s.Running {
					row.Challans = append(row.Challans, s)
					row.Deposited += s.Amount
				}
			}
			ct.Rows = append(ct.Rows, row)
			ct.Gross += c.Gross
			ct.TDS += c.Deducted
			ct.Deposited += row.Deposited
		}
	}
	sort.Strings(out.NilDeduction)
	for _, key := range order {
		ct := certs[key]
		seen := map[string]bool{}
		for _, row := range ct.Rows {
			for _, s := range row.Challans {
				if seen[s.ChallanID] {
					continue
				}
				seen[s.ChallanID] = true
				for _, c := range chByKey[string(row.Date.Month())+"|"+string(ct.Nature)] {
					if c.ID == s.ChallanID {
						ct.ChallanList = append(ct.ChallanList, c)
					}
				}
			}
		}
		if ct.PANStatus != PANValid {
			ct.Problems = append(ct.Problems, "no valid PAN: the statement will show the deduction against no PAN and the faculty member gets no credit until a PAN is given")
		}
		if ct.Deposited < ct.TDS {
			ct.Problems = append(ct.Problems, fmt.Sprintf("Rs %s of the tax deducted is not deposited yet: a certificate can only show tax that has been deposited", ct.TDS-ct.Deposited))
		}
		ct.Ready = len(ct.Problems) == 0
		out.Certificates = append(out.Certificates, *ct)
	}
	sort.SliceStable(out.Certificates, func(i, j int) bool { return out.Certificates[i].FacultyName < out.Certificates[j].FacultyName })
	return out, nil
}

// CostRow is one faculty member's or one batch's cost for a year.
type CostRow struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Sessions int    `json:"sessions"`
	Minutes  int    `json:"minutes"`
	Gross    Paise  `json:"gross"`
	TDS      Paise  `json:"tds"`
	Net      Paise  `json:"net"`
	Payouts  int    `json:"payouts"`
}

// Unpaid is delivered teaching not covered by a payout in force.
type Unpaid struct {
	FacultyName string `json:"facultyName"`
	Month       Month  `json:"month"`
	Sessions    int    `json:"sessions"`
}

// Costs is the year's cost ledger.
type Costs struct {
	FY        string    `json:"fy"`
	ByFaculty []CostRow `json:"byFaculty"`
	ByBatch   []CostRow `json:"byBatch"`
	ByMonth   []CostRow `json:"byMonth"`
	Total     CostRow   `json:"total"`
	Unpaid    []Unpaid  `json:"unpaid"`
	Stale     []string  `json:"stale"`
}

// CostLedger adds up the payouts in force for a financial year, by faculty
// member, by batch and by month. The year is the year of the month paid for,
// which is how a centre reads its costs; the tax limit follows the credit or
// payment date instead.
func (b *Book) CostLedger(fy string) Costs {
	out := Costs{FY: fy, ByFaculty: []CostRow{}, ByBatch: []CostRow{}, ByMonth: []CostRow{}, Unpaid: []Unpaid{}, Stale: []string{}}
	fac, bat, mon := map[string]*CostRow{}, map[string]*CostRow{}, map[string]*CostRow{}
	get := func(m map[string]*CostRow, id, name string) *CostRow {
		if r, ok := m[id]; ok {
			return r
		}
		r := &CostRow{ID: id, Name: name}
		m[id] = r
		return r
	}
	paid := map[string]bool{}
	for _, p := range b.ActivePayouts() {
		st := p.Statement
		for _, l := range st.Lines {
			for _, id := range l.SessionIDs {
				paid[id] = true
			}
		}
		if st.Period.Last().FY() != fy {
			continue
		}
		if _, note := b.Stale(p); note != "" {
			out.Stale = append(out.Stale, fmt.Sprintf("%s %s (%s): %s", st.FacultyName, st.Period, p.ID, note))
		}
		f := get(fac, st.FacultyID, st.FacultyName)
		mo := get(mon, string(st.Period), string(st.Period))
		for _, r := range []*CostRow{f, mo, &out.Total} {
			r.Gross += st.Gross
			r.TDS += st.TDS
			r.Net += st.Net
			r.Payouts++
		}
		for _, l := range st.Lines {
			bt := get(bat, l.BatchID, l.BatchName)
			bt.Gross += l.Amount
			bt.Sessions += l.Sessions
			bt.Minutes += l.Minutes
			for _, r := range []*CostRow{f, mo, &out.Total} {
				r.Sessions += l.Sessions
				r.Minutes += l.Minutes
			}
		}
	}
	unpaid := map[string]*Unpaid{}
	var uorder []string
	for _, s := range b.Sessions {
		if s.Status != Delivered || paid[s.ID] || s.Date.Month().Last().FY() != fy {
			continue
		}
		f, _ := b.FindFaculty(s.FacultyID)
		k := s.FacultyID + "|" + string(s.Date.Month())
		if _, ok := unpaid[k]; !ok {
			unpaid[k] = &Unpaid{FacultyName: f.Name, Month: s.Date.Month()}
			uorder = append(uorder, k)
		}
		unpaid[k].Sessions++
	}
	for _, k := range uorder {
		out.Unpaid = append(out.Unpaid, *unpaid[k])
	}
	flat := func(m map[string]*CostRow) []CostRow {
		var rows []CostRow
		for _, r := range m {
			rows = append(rows, *r)
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
		if rows == nil {
			rows = []CostRow{}
		}
		return rows
	}
	out.ByFaculty, out.ByBatch, out.ByMonth = flat(fac), flat(bat), flat(mon)
	return out
}
