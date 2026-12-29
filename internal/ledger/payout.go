package ledger

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Request asks for one faculty member's statement for one month.
type Request struct {
	FacultyID  string `json:"facultyId"`
	Period     Month  `json:"period"`
	CreditDate Date   `json:"creditDate"`
	PaidDate   Date   `json:"paidDate"`
	Supersedes string `json:"supersedes"` // correcting a posted payout
	Today      Date   `json:"today"`
}

// Line is one priced part of a statement.
type Line struct {
	Basis      Basis    `json:"basis"`
	BatchID    string   `json:"batchId"`
	BatchName  string   `json:"batchName"`
	RateID     string   `json:"rateId"`
	Nature     Nature   `json:"nature"`
	Sessions   int      `json:"sessions"`
	Minutes    int      `json:"minutes"`
	Unit       Paise    `json:"unit"`
	ShareBP    BP       `json:"shareBP"`
	Collection Paise    `json:"collection"`
	Amount     Paise    `json:"amount"`
	SessionIDs []string `json:"sessionIds"`
	Detail     string   `json:"detail"`
}

// Category is the tax worked on one nature of fee in a statement.
type Category struct {
	Nature         Nature `json:"nature"`
	Label          string `json:"label"`
	Section        string `json:"section"`
	Code           string `json:"code"`
	Gross          Paise  `json:"gross"`
	EarlierGross   Paise  `json:"earlierGross"` // this FY before this payout, incl. opening amounts
	YearGross      Paise  `json:"yearGross"`
	Threshold      Paise  `json:"threshold"`
	Crossed        bool   `json:"crossed"`
	Expected       bool   `json:"expected"`
	PayerExempt    bool   `json:"payerExempt"`
	NormalBP       BP     `json:"normalBP"`
	RateBP         BP     `json:"rateBP"` // applied, after the no-PAN rule
	NoPAN          bool   `json:"noPan"`
	RequiredToDate Paise  `json:"requiredToDate"`
	DeductedBefore Paise  `json:"deductedBefore"`
	Deducted       Paise  `json:"deducted"`
	Shortfall      Paise  `json:"shortfall"`
	OverDeducted   Paise  `json:"overDeducted"`
	Reason         string `json:"reason"`
}

// Statement is the worked payout: what a preview shows and what a posted
// payout keeps.
type Statement struct {
	Draft         bool       `json:"draft"`
	Problems      []string   `json:"problems"`
	Warnings      []string   `json:"warnings"`
	FacultyID     string     `json:"facultyId"`
	FacultyName   string     `json:"facultyName"`
	PAN           string     `json:"pan"`
	PANStatus     string     `json:"panStatus"`
	Period        Month      `json:"period"`
	CreditDate    Date       `json:"creditDate"`
	PaidDate      Date       `json:"paidDate"`
	DeductionDate Date       `json:"deductionDate"`
	DepositDue    Date       `json:"depositDue"`
	FY            string     `json:"fy"`
	Act           Act        `json:"act"`
	ActName       string     `json:"actName"`
	ReturnForm    string     `json:"returnForm"`
	CertForm      string     `json:"certificateForm"`
	NoPANSection  string     `json:"noPanSection"`
	PayerTest     string     `json:"payerTest"`
	Lines         []Line     `json:"lines"`
	Categories    []Category `json:"categories"`
	Gross         Paise      `json:"gross"`
	TDS           Paise      `json:"tds"`
	Net           Paise      `json:"net"`
	Figures       Figures    `json:"figures"`
	Supersedes    string     `json:"supersedes"`
	PriorNet      Paise      `json:"priorNet"`  // correcting: the net of the payout replaced
	PriorPaid     Date       `json:"priorPaid"` // and the day it was paid, if it was
	ToPay         Paise      `json:"toPay"`     // what is left to pay now; below zero, paid too much
	Centre        string     `json:"centre"`
	TAN           string     `json:"tan"`
}

// NatureLabel is how a nature reads on a statement.
func NatureLabel(n Nature, f Figures) string {
	switch n {
	case Professional:
		return "Fees for professional services"
	case Technical:
		return "Fees for technical services"
	case Custom:
		if f.CustomLabel != "" {
			return f.CustomLabel + " (your own classification)"
		}
		return "Your own classification (not defined)"
	}
	return string(n)
}

// Lines prices a faculty member's month from the timetable and the rate
// cards. It reports every reason the month cannot be paid yet, and never
// prices a session at zero for want of a rate.
func (b *Book) Lines(facultyID string, period Month) ([]Line, []string) {
	var lines []Line
	var problems []string
	byKey := map[string]int{}
	shareBatches := map[string]Rate{}
	unpriced := 0
	scheduled := 0

	// Revenue-share cards in force at the month end, one per batch.
	for _, bt := range b.Batches {
		if r, ok := b.RateOn(facultyID, bt.ID, period.Last()); ok && r.Basis == Share && r.BatchID == bt.ID {
			shareBatches[bt.ID] = r
		}
		// A card for this batch that starts part-way through the month, where
		// a share is involved, would mix two ways of paying in one month.
		for _, r := range b.Rates {
			if r.FacultyID == facultyID && r.BatchID == bt.ID && period.Contains(r.From) && r.From != period.First() {
				_, shareEnd := shareBatches[bt.ID]
				start, ok := b.RateOn(facultyID, bt.ID, period.First())
				shareStart := ok && start.Basis == Share && start.BatchID == bt.ID
				if shareEnd || shareStart || r.Basis == Share {
					problems = append(problems, fmt.Sprintf("batch %s changes to or from a share of collections on %s, part-way through %s: start the new card on the 1st of a month", bt.Name, r.From, period))
				}
			}
		}
	}

	for _, s := range b.SessionsIn(facultyID, period) {
		switch s.Status {
		case Scheduled:
			scheduled++
			continue
		case Delivered:
		default:
			continue
		}
		bt, _ := b.FindBatch(s.BatchID)
		if _, share := shareBatches[s.BatchID]; share {
			key := "share:" + s.BatchID
			if _, ok := byKey[key]; !ok {
				r := shareBatches[s.BatchID]
				byKey[key] = len(lines)
				lines = append(lines, Line{Basis: Share, BatchID: s.BatchID, BatchName: bt.Name, RateID: r.ID, Nature: r.Nature, ShareBP: r.ShareBP})
			}
			l := &lines[byKey[key]]
			l.Sessions++
			l.Minutes += s.Minutes
			l.SessionIDs = append(l.SessionIDs, s.ID)
			continue
		}
		r, ok := b.RateOn(facultyID, s.BatchID, s.Date)
		if !ok || r.Basis == Share {
			unpriced++
			problems = append(problems, fmt.Sprintf("the session on %s in %s has no rate in force for this faculty member: add a rate card", s.Date, bt.Name))
			continue
		}
		key := r.ID + ":" + s.BatchID
		if _, ok := byKey[key]; !ok {
			byKey[key] = len(lines)
			lines = append(lines, Line{Basis: r.Basis, BatchID: s.BatchID, BatchName: bt.Name, RateID: r.ID, Nature: r.Nature, Unit: r.Unit})
		}
		l := &lines[byKey[key]]
		l.Sessions++
		l.Minutes += s.Minutes
		l.SessionIDs = append(l.SessionIDs, s.ID)
	}

	// Share cards pay on collections even in a month with no session logged.
	for batchID, r := range shareBatches {
		key := "share:" + batchID
		if _, ok := byKey[key]; !ok {
			bt, _ := b.FindBatch(batchID)
			byKey[key] = len(lines)
			lines = append(lines, Line{Basis: Share, BatchID: batchID, BatchName: bt.Name, RateID: r.ID, Nature: r.Nature, ShareBP: r.ShareBP})
		}
	}

	for i := range lines {
		l := &lines[i]
		switch l.Basis {
		case PerSession:
			l.Amount = Paise(int64(l.Unit) * int64(l.Sessions))
			l.Detail = fmt.Sprintf("%d session(s) × Rs %s", l.Sessions, l.Unit)
		case PerHour:
			l.Amount = PerMinutes(l.Unit, l.Minutes)
			l.Detail = fmt.Sprintf("%d min (%s h) × Rs %s an hour, rounded half up to the paisa", l.Minutes, hours(l.Minutes), l.Unit)
		case Share:
			c, ok := b.CollectionFor(l.BatchID, period)
			if !ok {
				problems = append(problems, fmt.Sprintf("no collection is recorded for %s in %s: the share cannot be worked (record 0 if it collected nothing)", l.BatchName, period))
				continue
			}
			l.Collection = c.Amount
			l.Amount = ApplyBP(c.Amount, l.ShareBP)
			l.Detail = fmt.Sprintf("%s%% of Rs %s collected in %s, rounded half up to the paisa (%d session(s) logged)", l.ShareBP.Plain(), c.Amount, period, l.Sessions)
		}
	}
	if scheduled > 0 {
		problems = append(problems, fmt.Sprintf("%d session(s) in %s are still marked scheduled: mark each delivered or cancelled first, so none is paid or dropped by accident", scheduled, period))
	}
	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].BatchName != lines[j].BatchName {
			return lines[i].BatchName < lines[j].BatchName
		}
		return lines[i].Basis < lines[j].Basis
	})
	return lines, problems
}

func hours(minutes int) string {
	s := fmt.Sprintf("%d.%02d", minutes/60, (minutes%60)*100/60)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

// payerExempt answers the individual/HUF payer test for a year. ok is false
// while the question is unanswered.
func (b *Book) payerExempt(fy string) (exempt bool, text string, ok bool) {
	switch b.Settings.PayerType {
	case "entity":
		return false, "The centre is not an individual or HUF, so it deducts whatever its turnover.", true
	case "individual":
		switch b.Settings.TurnoverAbove[fy] {
		case "yes":
			return false, fmt.Sprintf("The centre is an individual or HUF whose turnover in the year before %s was above the limit, so it deducts.", fy), true
		case "no":
			return true, fmt.Sprintf("The centre is an individual or HUF whose turnover in the year before %s was not above Rs 1 crore (business) or Rs 50 lakh (profession), so it does not deduct under this rule.", fy), true
		}
		return false, "", false
	}
	return false, "", false
}

// Preview works out a statement. Problems block posting; warnings do not.
func (b *Book) Preview(req Request) Statement {
	st := Statement{Period: req.Period, CreditDate: req.CreditDate, PaidDate: req.PaidDate, Supersedes: req.Supersedes,
		Centre: b.Settings.Centre, TAN: b.Settings.TAN, Problems: []string{}, Warnings: []string{}, Lines: []Line{}, Categories: []Category{}}
	problem := func(format string, args ...any) { st.Problems = append(st.Problems, fmt.Sprintf(format, args...)) }
	warn := func(format string, args ...any) { st.Warnings = append(st.Warnings, fmt.Sprintf(format, args...)) }

	f, ok := b.FindFaculty(req.FacultyID)
	if !ok {
		problem("choose a faculty member")
		return st
	}
	st.FacultyID, st.FacultyName, st.PAN = f.ID, f.Name, f.PAN
	st.PANStatus = PANStatus(f.PAN, f.PANInoperative)
	if req.Period == "" {
		problem("choose the month being paid")
		return st
	}
	if req.CreditDate == "" {
		problem("enter the date the fee is credited (booked) in the accounts")
		return st
	}
	st.DeductionDate = req.CreditDate
	if req.PaidDate != "" && req.PaidDate.Before(req.CreditDate) {
		st.DeductionDate = req.PaidDate
	}
	if st.DeductionDate.Before(EarliestDate) {
		problem("%s is before 1 April 2025: this tool holds figures from FY 2025-26 only, when the limit was raised to Rs 50,000", st.DeductionDate)
		return st
	}
	if req.Period.Last().Before(EarliestDate) {
		problem("%s is before FY 2025-26", req.Period)
		return st
	}
	st.FY = st.DeductionDate.FY()
	st.Act = ActFor(st.DeductionDate)
	rules := RulesFor(st.Act)
	st.ActName, st.ReturnForm, st.CertForm, st.NoPANSection = rules.Name, rules.ReturnForm, rules.CertificateForm, rules.NoPANSection
	st.DepositDue = DepositDue(st.DeductionDate)
	st.Figures = b.FiguresFor(st.Act)
	st.Draft = !b.Confirmed(st.Act)
	if st.Draft {
		problem("the %s figures (rates and limit) are not confirmed: check them under Rules & settings and confirm them; until then every statement is a DRAFT", rules.Name)
	}
	if req.Today != "" && req.Today.Before(st.DeductionDate) {
		warn("the credit or payment date %s is after today (%s)", st.DeductionDate, req.Today)
	}
	if st.DeductionDate.FY() != req.Period.Last().FY() {
		warn("the fees for %s are credited or paid in %s, so they count towards the %s limit and are reported in that year", req.Period, st.FY, st.FY)
	}

	// One payout in force per faculty member and month.
	var prior *Statement
	if req.Supersedes != "" {
		target, ok := b.FindPayout(req.Supersedes)
		if !ok || !b.Active(target) || target.Statement.FacultyID != f.ID {
			problem("the payout being corrected is not one in force for %s", f.Name)
		} else {
			prior = target.Statement
		}
	}
	for _, p := range b.ActivePayouts() {
		if p.ID != req.Supersedes && p.Statement.FacultyID == f.ID && p.Statement.Period == req.Period {
			problem("%s already has payout %s for %s: correct that one instead of posting a second", f.Name, p.ID, req.Period)
		}
	}

	lines, lineProblems := b.Lines(f.ID, req.Period)
	st.Lines = lines
	st.Problems = append(st.Problems, lineProblems...)

	exempt, payerText, answered := b.payerExempt(st.FY)
	st.PayerTest = payerText
	if !answered {
		problem("answer the payer test under Rules & settings: is the centre an individual or HUF, and if so was its turnover in the year before %s above the limit?", st.FY)
	}

	switch st.PANStatus {
	case PANMissing:
		warn("no PAN on record: once tax is due it is deducted at %s%% or the normal rate if higher (%s)", st.Figures.NoPANBP.Plain(), rules.NoPANSection)
	case PANInvalid:
		warn("the PAN %q is not in the AAAAA9999A shape, so it is treated as no PAN (%s)", f.PAN, rules.NoPANSection)
	case PANInoperative:
		warn("the PAN is marked inoperative, so it is treated as no PAN (%s) — check current rules", rules.NoPANSection)
	}
	if others := b.LookAlikes(f.ID, f.Name); len(others) > 0 {
		warn("%s looks like %s: if they are one person, the yearly limit is being split across records and tax may be due that this statement does not show", f.Name, strings.Join(others, ", "))
	}

	natures := []Nature{}
	gross := map[Nature]Paise{}
	for _, l := range lines {
		if _, seen := gross[l.Nature]; !seen {
			natures = append(natures, l.Nature)
		}
		gross[l.Nature] += l.Amount
		st.Gross += l.Amount
	}
	if len(lines) == 0 {
		problem("there is nothing to pay %s for %s: no delivered session and no share of collections", f.Name, req.Period)
	}

	for _, n := range natures {
		c := b.category(f, n, st, gross[n], req.Supersedes, exempt)
		if n == Custom {
			if st.Figures.CustomLabel == "" {
				problem("your own classification is not defined for the %s", rules.Name)
			}
			warn("%s is your own classification: no section is printed for it and its rate and limit are yours — check current rules", st.Figures.CustomLabel)
		}
		if c.Shortfall > 0 {
			warn("%s: Rs %s of tax due this year could not be taken from this payout (it is only Rs %s). Deduct it from the next payment, or pay it from the centre's own funds; interest at 1%% a month or part runs on tax not deducted (%s)", c.Label, c.Shortfall, c.Gross, rules.InterestSection)
		}
		if c.OverDeducted > 0 {
			warn("%s: Rs %s more has been deducted this year than is due (after a correction): nothing is deducted now; the excess is a matter between the centre, the faculty member and the department", c.Label, c.OverDeducted)
		}
		st.Categories = append(st.Categories, c)
		st.TDS += c.Deducted
	}
	st.Net = st.Gross - st.TDS
	st.ToPay = st.Net
	// A correction's net is the month's whole net. If the payout it replaces was
	// paid, paying this net again would pay the month twice: only the difference is due.
	if prior != nil {
		st.PriorNet, st.PriorPaid = prior.Net, prior.PaidDate
		switch {
		case prior.PaidDate == "":
			warn("this corrects %s, whose net of Rs %s is not marked paid: if it was paid, settle only the difference, Rs %s, not the corrected net", req.Supersedes, prior.Net, st.Net-prior.Net)
		case st.Net >= prior.Net:
			st.ToPay = st.Net - prior.Net
			warn("this corrects %s, paid on %s at a net of Rs %s: pay only the difference, Rs %s, not the corrected net", req.Supersedes, prior.PaidDate, prior.Net, st.ToPay)
		default:
			st.ToPay = st.Net - prior.Net
			warn("this corrects %s, paid on %s at a net of Rs %s: the faculty member has been paid Rs %s too much; recover it or set it against the next payment, and do not pay the corrected net", req.Supersedes, prior.PaidDate, prior.Net, -st.ToPay)
		}
	}
	return st
}

// yearTotals adds up a faculty member's year in one nature from the payouts
// in force (leaving out one being corrected) and the opening amounts.
type yearTotals struct {
	gross, deducted, required Paise // required: tax on payouts posted while tax was due, at their own rate
	openGross                 Paise
	// Fees posted while no tax was due yet are taxed when the year crosses the
	// limit, at the rate in force then (a PAN given or lost since counts), not
	// at the rate stored on the earlier payout.
	waiting    []Paise
	firstDue   Date // deduction date of the earliest payout in force that had tax due
	firstDueBP BP   // its rate: the rate the waiting fees were caught up at
}

// caughtUp is the tax on the waiting fees and the opening amounts at rate.
func (t yearTotals) caughtUp(rate BP) Paise {
	sum := ApplyBP(t.openGross, rate)
	for _, g := range t.waiting {
		sum += ApplyBP(g, rate)
	}
	return sum
}

func (b *Book) yearFor(facultyID, fy string, n Nature, exclude string) yearTotals {
	var t yearTotals
	for _, p := range b.ActivePayouts() {
		if p.ID == exclude || p.Statement.FacultyID != facultyID || p.Statement.FY != fy {
			continue
		}
		for _, c := range p.Statement.Categories {
			if c.Nature != n {
				continue
			}
			t.gross += c.Gross
			t.deducted += c.Deducted
			if !c.Crossed && !c.Expected {
				t.waiting = append(t.waiting, c.Gross)
				continue
			}
			t.required += ApplyBP(c.Gross, c.RateBP)
			if t.firstDue == "" || p.Statement.DeductionDate.Before(t.firstDue) {
				t.firstDue, t.firstDueBP = p.Statement.DeductionDate, c.RateBP
			}
		}
	}
	for _, o := range b.ActiveOpenings() {
		if o.FacultyID == facultyID && o.FY == fy && o.Nature == n {
			t.openGross += o.Gross
			t.deducted += o.TDS
		}
	}
	return t
}

// category works the tax on one nature of fee.
//
// The yearly limit is tested on everything paid or credited to the person in
// the year in this nature, this payout included. Once that total is over the
// limit (or the centre expects it to be), tax is due on the whole year's
// amount, not only the part above the limit, so the payout that crosses the
// limit catches up the tax on the earlier ones. What has already been
// deducted is taken off, and no payout gives up more than its own fee.
func (b *Book) category(f Faculty, n Nature, st Statement, gross Paise, exclude string, exempt bool) Category {
	rules := RulesFor(st.Act)
	c := Category{Nature: n, Label: NatureLabel(n, st.Figures), Section: rules.Section[n], Code: rules.Code[n], Gross: gross}
	c.Threshold = st.Figures.ThresholdFor(n)
	c.NormalBP = st.Figures.RateFor(n)
	c.RateBP = c.NormalBP
	if st.PANStatus != PANValid {
		c.NoPAN = true
		if st.Figures.NoPANBP > c.RateBP {
			c.RateBP = st.Figures.NoPANBP
		}
	}
	y := b.yearFor(f.ID, st.FY, n, exclude)
	c.EarlierGross = y.gross + y.openGross
	c.YearGross = c.EarlierGross + gross
	c.Crossed = c.YearGross > c.Threshold
	for _, fy := range f.ExpectAbove {
		if fy == st.FY {
			c.Expected = true
		}
	}
	c.DeductedBefore = y.deducted
	c.PayerExempt = exempt
	switch {
	case exempt:
		c.Reason = "No tax is due under this rule: " + st.PayerTest
	case c.Crossed || c.Expected:
		catchUp := c.RateBP // this payout catches up the waiting fees, unless an earlier one in force already did
		if y.firstDue != "" && !st.DeductionDate.Before(y.firstDue) {
			catchUp = y.firstDueBP
		}
		c.RequiredToDate = y.required + y.caughtUp(catchUp) + ApplyBP(gross, c.RateBP)
		if c.Crossed {
			c.Reason = fmt.Sprintf("Fees of this nature to %s in %s come to Rs %s with this payout, over the Rs %s limit, so tax at %s%% is due on the whole year's amount.", f.Name, st.FY, c.YearGross, c.Threshold, c.RateBP.Plain())
		} else {
			c.Reason = fmt.Sprintf("Fees of this nature to %s in %s come to Rs %s so far, not yet over the Rs %s limit, but you have said you expect them to go over it, so tax at %s%% is deducted from the start.", f.Name, st.FY, c.YearGross, c.Threshold, c.RateBP.Plain())
		}
	default:
		c.Reason = fmt.Sprintf("Fees of this nature to %s in %s come to Rs %s with this payout, not over the Rs %s limit, so nothing is deducted yet. The payout that takes the year past the limit deducts on the whole year, Rs %s of it from earlier payouts.", f.Name, st.FY, c.YearGross, c.Threshold, c.YearGross)
	}
	due := c.RequiredToDate - c.DeductedBefore
	if due < 0 {
		c.OverDeducted = -due
		due = 0
	}
	c.Deducted = due
	if c.Deducted > gross {
		c.Deducted = gross
	}
	c.Shortfall = due - c.Deducted
	return c
}

// Post records a statement as a payout. It refuses a statement with any problem.
func (b *Book) Post(req Request, now time.Time) (Payout, error) {
	st := b.Preview(req)
	if len(st.Problems) > 0 {
		return Payout{}, fmt.Errorf("not posted: %s", strings.Join(st.Problems, "; "))
	}
	p := Payout{Kind: KindPayout, Supersedes: req.Supersedes, Statement: &st}
	p.ID, p.Seq = b.next("P")
	p.Recorded = stamp(now)
	b.Payouts = append(b.Payouts, p)
	return p, nil
}

// Stale compares a posted payout with what its month works out to now. A
// session cancelled after posting, a collection corrected, a rate card
// corrected — each leaves the payout at the old figure, and this names it.
func (b *Book) Stale(p Payout) (now Paise, note string) {
	if !b.Active(p) {
		return 0, ""
	}
	lines, problems := b.Lines(p.Statement.FacultyID, p.Statement.Period)
	for _, l := range lines {
		now += l.Amount
	}
	if len(problems) > 0 {
		return now, "the month can no longer be worked as it stands: " + strings.Join(problems, "; ")
	}
	if now != p.Statement.Gross {
		return now, fmt.Sprintf("posted at Rs %s, but the timetable, rates and collections now give Rs %s: correct this payout", p.Statement.Gross, now)
	}
	return now, ""
}
