package ledger

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Book is the whole data file: the masters (faculty, batches), the rate cards
// and timetable that drive pay, and the ledger of payouts and deposits.
//
// Rate cards, collections, opening balances, payouts and challans are
// append-only. Nothing in them is edited or deleted: a correction is a new
// entry that names the one it supersedes, and every total is worked out by
// replaying the entries in force. Faculty and batch details can be edited,
// but each payout keeps its own copy of the name, PAN and rate it was worked
// on, so an edit cannot rewrite a posted payout.
type Book struct {
	Version     int          `json:"version"`
	Seq         int64        `json:"seq"`
	Settings    Settings     `json:"settings"`
	Faculty     []Faculty    `json:"faculty"`
	Batches     []Batch      `json:"batches"`
	Rates       []Rate       `json:"rates"`
	Sessions    []Session    `json:"sessions"`
	Collections []Collection `json:"collections"`
	Openings    []Opening    `json:"openings"`
	Payouts     []Payout     `json:"payouts"`
	Challans    []Challan    `json:"challans"`
}

// FileVersion is written into every data file.
const FileVersion = 1

// Settings are the centre's own answers.
type Settings struct {
	Centre string `json:"centre"`
	TAN    string `json:"tan"`
	// PayerType is "entity" (company, firm, LLP, trust, society) or
	// "individual" (a proprietor or HUF). Blank until answered; nothing can be
	// posted while it is blank.
	PayerType string `json:"payerType"`
	// TurnoverAbove answers, per financial year, whether an individual or HUF
	// payer's turnover in the year before was above the limit: "yes" or "no".
	TurnoverAbove map[string]string    `json:"turnoverAbove"`
	Overrides     map[Act]Figures      `json:"overrides"`
	Confirmed     map[Act]Confirmation `json:"confirmed"`
}

// Confirmation records that the operator checked an Act's figures.
type Confirmation struct {
	By      string  `json:"by"`
	At      string  `json:"at"`
	Figures Figures `json:"figures"`
}

// Faculty is one visiting faculty member.
type Faculty struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	PAN            string   `json:"pan"`
	PANInoperative bool     `json:"panInoperative"`
	ExpectAbove    []string `json:"expectAbove"` // FYs where the centre expects to pay over the limit
	Note           string   `json:"note"`
}

// Batch is one batch of students.
type Batch struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Course string `json:"course"`
}

// Basis is how a rate card pays.
type Basis string

const (
	PerSession Basis = "session"
	PerHour    Basis = "hour"
	Share      Basis = "share"
)

// Rate is a rate card: what one faculty member is paid, for one batch or for
// any batch, from a date. A later card replaces an earlier one from its own
// date; a card recorded later with the same date corrects it.
type Rate struct {
	ID        string `json:"id"`
	Seq       int64  `json:"seq"`
	Recorded  string `json:"recorded"`
	FacultyID string `json:"facultyId"`
	BatchID   string `json:"batchId"` // "" = any batch
	Basis     Basis  `json:"basis"`
	Unit      Paise  `json:"unit"`    // per session or per hour
	ShareBP   BP     `json:"shareBP"` // share of the batch's collections
	Nature    Nature `json:"nature"`
	From      Date   `json:"from"`
	Note      string `json:"note"`
}

// Session statuses.
const (
	Scheduled = "scheduled"
	Delivered = "delivered"
	Cancelled = "cancelled"
	Void      = "void" // entered in error
)

// Session is one timetabled lecture.
type Session struct {
	ID        string        `json:"id"`
	Seq       int64         `json:"seq"`
	Recorded  string        `json:"recorded"`
	Date      Date          `json:"date"`
	BatchID   string        `json:"batchId"`
	FacultyID string        `json:"facultyId"`
	Minutes   int           `json:"minutes"`
	Topic     string        `json:"topic"`
	Status    string        `json:"status"`
	History   []StatusEvent `json:"history"`
}

// StatusEvent is one change to a session's status, kept in order.
type StatusEvent struct {
	Status string `json:"status"`
	At     string `json:"at"`
	Note   string `json:"note"`
}

// Collection is what a batch collected in fees in a month. The latest entry
// for a batch and month is the one in force; earlier ones stay as history.
type Collection struct {
	ID       string `json:"id"`
	Seq      int64  `json:"seq"`
	Recorded string `json:"recorded"`
	BatchID  string `json:"batchId"`
	Month    Month  `json:"month"`
	Amount   Paise  `json:"amount"`
	Note     string `json:"note"`
}

// Opening is what was paid to and deducted from a faculty member earlier in
// a financial year, before this tool was used. It counts towards the limit.
type Opening struct {
	ID        string `json:"id"`
	Seq       int64  `json:"seq"`
	Recorded  string `json:"recorded"`
	FacultyID string `json:"facultyId"`
	FY        string `json:"fy"`
	Nature    Nature `json:"nature"`
	Gross     Paise  `json:"gross"`
	TDS       Paise  `json:"tds"`
	Note      string `json:"note"`
	VoidOf    string `json:"voidOf"`
}

// Payout kinds.
const (
	KindPayout = "payout"
	KindVoid   = "void"
)

// Payout is one posted monthly statement, or a void of one. It carries a copy
// of everything it was worked on.
type Payout struct {
	ID         string     `json:"id"`
	Seq        int64      `json:"seq"`
	Recorded   string     `json:"recorded"`
	Kind       string     `json:"kind"`
	Supersedes string     `json:"supersedes"`
	Reason     string     `json:"reason"`
	Statement  *Statement `json:"statement,omitempty"`
}

// Challan is one TDS deposit, for one month's deductions of one nature.
type Challan struct {
	ID       string `json:"id"`
	Seq      int64  `json:"seq"`
	Recorded string `json:"recorded"`
	Month    Month  `json:"month"`
	Nature   Nature `json:"nature"`
	Date     Date   `json:"date"`
	Amount   Paise  `json:"amount"`
	BSR      string `json:"bsr"`
	Serial   string `json:"serial"`
	Note     string `json:"note"`
	VoidOf   string `json:"voidOf"`
}

// New is an empty book.
func New() *Book {
	b := &Book{Version: FileVersion}
	b.Normalise()
	return b
}

// Normalise fills nil maps and slices so the JSON and the code see the same shape.
func (b *Book) Normalise() {
	if b.Version == 0 {
		b.Version = FileVersion
	}
	if b.Settings.TurnoverAbove == nil {
		b.Settings.TurnoverAbove = map[string]string{}
	}
	if b.Settings.Overrides == nil {
		b.Settings.Overrides = map[Act]Figures{}
	}
	if b.Settings.Confirmed == nil {
		b.Settings.Confirmed = map[Act]Confirmation{}
	}
	if b.Faculty == nil {
		b.Faculty = []Faculty{}
	}
	if b.Batches == nil {
		b.Batches = []Batch{}
	}
	if b.Rates == nil {
		b.Rates = []Rate{}
	}
	if b.Sessions == nil {
		b.Sessions = []Session{}
	}
	if b.Collections == nil {
		b.Collections = []Collection{}
	}
	if b.Openings == nil {
		b.Openings = []Opening{}
	}
	if b.Payouts == nil {
		b.Payouts = []Payout{}
	}
	if b.Challans == nil {
		b.Challans = []Challan{}
	}
}

func (b *Book) next(prefix string) (string, int64) {
	b.Seq++
	return fmt.Sprintf("%s%d", prefix, b.Seq), b.Seq
}

func stamp(now time.Time) string { return now.UTC().Format(time.RFC3339) }

// ---------- figures ----------

// FiguresFor are the figures in force for an Act: the operator's override, or the defaults.
func (b *Book) FiguresFor(a Act) Figures {
	if f, ok := b.Settings.Overrides[a]; ok {
		return f
	}
	return RulesFor(a).Defaults
}

// Confirmed reports whether the operator has confirmed the figures now in force for an Act.
func (b *Book) Confirmed(a Act) bool {
	c, ok := b.Settings.Confirmed[a]
	return ok && c.Figures == b.FiguresFor(a)
}

// SetFigures overrides an Act's figures. Any change drops the confirmation.
func (b *Book) SetFigures(a Act, f Figures) error {
	if _, ok := rules[a]; !ok {
		return fmt.Errorf("%q is not an Act this tool knows", a)
	}
	f.CustomLabel = strings.TrimSpace(f.CustomLabel)
	if problems := f.Validate(); len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	b.Settings.Overrides[a] = f
	return nil
}

// Confirm records that the operator checked an Act's figures.
func (b *Book) Confirm(a Act, by string, now time.Time) error {
	if _, ok := rules[a]; !ok {
		return fmt.Errorf("%q is not an Act this tool knows", a)
	}
	by = strings.TrimSpace(by)
	if by == "" {
		return fmt.Errorf("say who checked the figures")
	}
	b.Settings.Confirmed[a] = Confirmation{By: by, At: stamp(now), Figures: b.FiguresFor(a)}
	return nil
}

// ---------- faculty ----------

var panPattern = regexp.MustCompile(`^[A-Z]{5}[0-9]{4}[A-Z]$`)

// PAN statuses.
const (
	PANValid       = "valid"
	PANMissing     = "missing"
	PANInvalid     = "invalid"
	PANInoperative = "inoperative"
)

// PANStatus says whether a PAN can be relied on. A PAN that is not ten
// characters in the AAAAA9999A shape, or whose fourth letter is not a known
// holder type, is invalid and treated as no PAN at all. The tool cannot check
// that a well-formed PAN really exists or is operative; the operator marks an
// inoperative one.
func PANStatus(pan string, inoperative bool) string {
	p := strings.ToUpper(strings.TrimSpace(pan))
	switch {
	case p == "":
		return PANMissing
	case !panPattern.MatchString(p) || !strings.ContainsRune("ABCFGHJLPT", rune(p[3])):
		return PANInvalid
	case inoperative:
		return PANInoperative
	}
	return PANValid
}

// FindFaculty looks a faculty member up by ID.
func (b *Book) FindFaculty(id string) (Faculty, bool) {
	for _, f := range b.Faculty {
		if f.ID == id {
			return f, true
		}
	}
	return Faculty{}, false
}

// PutFaculty adds (empty ID) or updates a faculty member. Two records with
// the same PAN are refused: the yearly limit would be split between them.
func (b *Book) PutFaculty(in Faculty) (Faculty, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.PAN = strings.ToUpper(strings.TrimSpace(in.PAN))
	in.Note = strings.TrimSpace(in.Note)
	if in.Name == "" {
		return Faculty{}, fmt.Errorf("a faculty member needs a name")
	}
	if in.PAN != "" {
		for _, f := range b.Faculty {
			if f.ID != in.ID && f.PAN == in.PAN {
				return Faculty{}, fmt.Errorf("PAN %s is already on %s: one person is one record, or the Rs 50,000 limit is split between two", in.PAN, f.Name)
			}
		}
	}
	for _, fy := range in.ExpectAbove {
		if _, err := ParseFY(fy); err != nil {
			return Faculty{}, err
		}
	}
	if in.ExpectAbove == nil {
		in.ExpectAbove = []string{}
	}
	if in.ID == "" {
		in.ID, _ = b.next("F")
		b.Faculty = append(b.Faculty, in)
		return in, nil
	}
	for i := range b.Faculty {
		if b.Faculty[i].ID == in.ID {
			b.Faculty[i] = in
			return in, nil
		}
	}
	return Faculty{}, fmt.Errorf("no faculty member %s", in.ID)
}

// NameKey is a name with case, spaces and punctuation removed.
func NameKey(s string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func nameTokens(s string) []string {
	f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || r > 127)
	})
	var out []string
	for _, t := range f {
		if t == "dr" || t == "prof" || t == "mr" || t == "ms" || t == "mrs" || t == "sir" {
			continue
		}
		out = append(out, t)
	}
	return out
}

// LookAlike reports whether two names could be one person: the same letters
// once case, spaces and punctuation go ("A.Rao", "a rao"), or the same
// surname with the same first initial ("A. Rao", "Asha Rao").
func LookAlike(a, b string) bool {
	if NameKey(a) == NameKey(b) {
		return true
	}
	ta, tb := nameTokens(a), nameTokens(b)
	if len(ta) < 2 || len(tb) < 2 {
		return false
	}
	return ta[len(ta)-1] == tb[len(tb)-1] && ta[0][0] == tb[0][0]
}

// LookAlikes lists the other faculty records whose name looks like this one.
func (b *Book) LookAlikes(id, name string) []string {
	out := []string{}
	for _, f := range b.Faculty {
		if f.ID != id && LookAlike(f.Name, name) {
			out = append(out, f.Name)
		}
	}
	return out
}

// ---------- batches ----------

// FindBatch looks a batch up by ID.
func (b *Book) FindBatch(id string) (Batch, bool) {
	for _, x := range b.Batches {
		if x.ID == id {
			return x, true
		}
	}
	return Batch{}, false
}

// PutBatch adds or renames a batch. Two batches whose names differ only by
// case, spaces or punctuation are refused.
func (b *Book) PutBatch(in Batch) (Batch, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.Course = strings.TrimSpace(in.Course)
	if in.Name == "" {
		return Batch{}, fmt.Errorf("a batch needs a name")
	}
	for _, x := range b.Batches {
		if x.ID != in.ID && NameKey(x.Name) == NameKey(in.Name) {
			return Batch{}, fmt.Errorf("%q looks like the batch already called %q", in.Name, x.Name)
		}
	}
	if in.ID == "" {
		in.ID, _ = b.next("B")
		b.Batches = append(b.Batches, in)
		return in, nil
	}
	for i := range b.Batches {
		if b.Batches[i].ID == in.ID {
			b.Batches[i] = in
			return in, nil
		}
	}
	return Batch{}, fmt.Errorf("no batch %s", in.ID)
}

// ---------- rate cards ----------

// AddRate appends a rate card.
func (b *Book) AddRate(in Rate, now time.Time) (Rate, error) {
	if _, ok := b.FindFaculty(in.FacultyID); !ok {
		return Rate{}, fmt.Errorf("choose the faculty member this rate is for")
	}
	if in.BatchID != "" {
		if _, ok := b.FindBatch(in.BatchID); !ok {
			return Rate{}, fmt.Errorf("no batch %q", in.BatchID)
		}
	}
	if _, ok := ParseNature(string(in.Nature)); !ok {
		return Rate{}, fmt.Errorf("choose the nature of payment (professional, technical or your own classification): no source settles it for visiting faculty, so the tool will not assume one")
	}
	if in.Nature == Custom {
		for _, a := range []Act{Act1961, Act2025} {
			if b.FiguresFor(a).CustomLabel == "" {
				return Rate{}, fmt.Errorf("define your own classification under Rules & settings first (its rate and yearly limit for each Act)")
			}
		}
	}
	if in.From == "" {
		return Rate{}, fmt.Errorf("a rate needs the date it applies from")
	}
	if in.From.Before(EarliestDate) {
		return Rate{}, fmt.Errorf("start the rate on 2025-04-01 or later: this tool holds figures from FY 2025-26 only")
	}
	switch in.Basis {
	case PerSession, PerHour:
		if in.Unit <= 0 {
			return Rate{}, fmt.Errorf("a rate per %s needs an amount above zero", in.Basis)
		}
		in.ShareBP = 0
	case Share:
		if in.BatchID == "" {
			return Rate{}, fmt.Errorf("a share of collections must name the batch whose collections it shares")
		}
		if in.ShareBP <= 0 {
			return Rate{}, fmt.Errorf("a share needs a percentage above zero")
		}
		if in.From != in.From.Month().First() {
			return Rate{}, fmt.Errorf("a share of collections is worked by the month, so it must start on the 1st of a month")
		}
		in.Unit = 0
	default:
		return Rate{}, fmt.Errorf("choose how the rate pays: per session, per hour or a share of collections")
	}
	in.Note = strings.TrimSpace(in.Note)
	in.ID, in.Seq = b.next("R")
	in.Recorded = stamp(now)
	b.Rates = append(b.Rates, in)
	return in, nil
}

// RateOn is the card in force for a faculty member in a batch on a day. A
// card for that batch wins over an any-batch card; among those, the latest
// From wins, and for the same From the one recorded last.
func (b *Book) RateOn(facultyID, batchID string, d Date) (Rate, bool) {
	pick := func(batch string) (Rate, bool) {
		var best Rate
		found := false
		for _, r := range b.Rates {
			if r.FacultyID != facultyID || r.BatchID != batch || d.Before(r.From) {
				continue
			}
			if !found || best.From.Before(r.From) || (best.From == r.From && r.Seq > best.Seq) {
				best, found = r, true
			}
		}
		return best, found
	}
	if r, ok := pick(batchID); ok {
		return r, true
	}
	return pick("")
}

// Superseded reports whether a later card with the same faculty, batch and
// date has corrected this one.
func (b *Book) Superseded(r Rate) bool {
	for _, x := range b.Rates {
		if x.FacultyID == r.FacultyID && x.BatchID == r.BatchID && x.From == r.From && x.Seq > r.Seq {
			return true
		}
	}
	return false
}

// ---------- sessions ----------

// AddSession puts one lecture on the timetable.
func (b *Book) AddSession(in Session, now time.Time) (Session, error) {
	if _, ok := b.FindFaculty(in.FacultyID); !ok {
		return Session{}, fmt.Errorf("choose the faculty member")
	}
	if _, ok := b.FindBatch(in.BatchID); !ok {
		return Session{}, fmt.Errorf("choose the batch")
	}
	if in.Date == "" {
		return Session{}, fmt.Errorf("a session needs a date")
	}
	if in.Date.Before(EarliestDate) {
		return Session{}, fmt.Errorf("%s is before 1 April 2025: this tool holds figures from FY 2025-26 only", in.Date)
	}
	if in.Minutes <= 0 || in.Minutes > 24*60 {
		return Session{}, fmt.Errorf("a session's length must be 1 to 1440 minutes")
	}
	if in.Status == "" {
		in.Status = Scheduled
	}
	if in.Status != Scheduled && in.Status != Delivered {
		return Session{}, fmt.Errorf("a new session is scheduled or delivered")
	}
	in.Topic = strings.TrimSpace(in.Topic)
	in.ID, in.Seq = b.next("S")
	in.Recorded = stamp(now)
	in.History = []StatusEvent{{Status: in.Status, At: in.Recorded, Note: "added"}}
	b.Sessions = append(b.Sessions, in)
	return in, nil
}

// SetSessionStatus marks a session delivered, cancelled, back to scheduled,
// or void (entered in error). Every change is kept in its history.
func (b *Book) SetSessionStatus(id, status, note string, now time.Time) (Session, error) {
	switch status {
	case Scheduled, Delivered, Cancelled, Void:
	default:
		return Session{}, fmt.Errorf("%q is not a session status", status)
	}
	for i := range b.Sessions {
		s := &b.Sessions[i]
		if s.ID != id {
			continue
		}
		if s.Status == Void {
			return Session{}, fmt.Errorf("that session was voided as entered in error: add it again instead")
		}
		if s.Status == status {
			return *s, nil
		}
		s.Status = status
		s.History = append(s.History, StatusEvent{Status: status, At: stamp(now), Note: strings.TrimSpace(note)})
		return *s, nil
	}
	return Session{}, fmt.Errorf("no session %s", id)
}

// SessionsIn lists a faculty member's sessions in a month, in date order.
func (b *Book) SessionsIn(facultyID string, m Month) []Session {
	var out []Session
	for _, s := range b.Sessions {
		if (facultyID == "" || s.FacultyID == facultyID) && m.Contains(s.Date) {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

// ---------- collections ----------

// AddCollection records (or corrects) what a batch collected in a month.
func (b *Book) AddCollection(in Collection, now time.Time) (Collection, error) {
	if _, ok := b.FindBatch(in.BatchID); !ok {
		return Collection{}, fmt.Errorf("choose the batch")
	}
	if in.Month == "" {
		return Collection{}, fmt.Errorf("choose the month")
	}
	if in.Month.Last().Before(EarliestDate) {
		return Collection{}, fmt.Errorf("%s is before FY 2025-26", in.Month)
	}
	if in.Amount < 0 {
		return Collection{}, fmt.Errorf("a collection cannot be negative")
	}
	in.Note = strings.TrimSpace(in.Note)
	in.ID, in.Seq = b.next("C")
	in.Recorded = stamp(now)
	b.Collections = append(b.Collections, in)
	return in, nil
}

// CollectionFor is the figure in force for a batch and month: the latest entry.
func (b *Book) CollectionFor(batchID string, m Month) (Collection, bool) {
	var best Collection
	found := false
	for _, c := range b.Collections {
		if c.BatchID == batchID && c.Month == m && (!found || c.Seq > best.Seq) {
			best, found = c, true
		}
	}
	return best, found
}

// ---------- opening balances ----------

// AddOpening records fees paid and tax deducted earlier in a year, outside the tool.
func (b *Book) AddOpening(in Opening, now time.Time) (Opening, error) {
	if in.VoidOf != "" {
		for _, o := range b.Openings {
			if o.ID == in.VoidOf && o.VoidOf == "" {
				if b.openingVoided(o.ID) {
					return Opening{}, fmt.Errorf("that opening amount is already withdrawn")
				}
				v := Opening{VoidOf: o.ID, FacultyID: o.FacultyID, FY: o.FY, Nature: o.Nature, Note: strings.TrimSpace(in.Note)}
				if v.Note == "" {
					return Opening{}, fmt.Errorf("say why the opening amount is withdrawn")
				}
				v.ID, v.Seq = b.next("O")
				v.Recorded = stamp(now)
				b.Openings = append(b.Openings, v)
				return v, nil
			}
		}
		return Opening{}, fmt.Errorf("no opening amount %s", in.VoidOf)
	}
	if _, ok := b.FindFaculty(in.FacultyID); !ok {
		return Opening{}, fmt.Errorf("choose the faculty member")
	}
	fy, err := ParseFY(in.FY)
	if err != nil {
		return Opening{}, err
	}
	if fy < EarliestDate.FY() {
		return Opening{}, fmt.Errorf("this tool holds figures from FY 2025-26 only")
	}
	if _, ok := ParseNature(string(in.Nature)); !ok {
		return Opening{}, fmt.Errorf("choose the nature of payment")
	}
	if in.Gross <= 0 {
		return Opening{}, fmt.Errorf("an opening amount needs the fees paid or credited")
	}
	if in.TDS > in.Gross {
		return Opening{}, fmt.Errorf("the tax deducted is more than the fees")
	}
	in.FY = fy
	in.Note = strings.TrimSpace(in.Note)
	in.ID, in.Seq = b.next("O")
	in.Recorded = stamp(now)
	b.Openings = append(b.Openings, in)
	return in, nil
}

func (b *Book) openingVoided(id string) bool {
	for _, o := range b.Openings {
		if o.VoidOf == id {
			return true
		}
	}
	return false
}

// ActiveOpenings are the opening amounts not withdrawn.
func (b *Book) ActiveOpenings() []Opening {
	var out []Opening
	for _, o := range b.Openings {
		if o.VoidOf == "" && !b.openingVoided(o.ID) {
			out = append(out, o)
		}
	}
	return out
}

// ---------- payouts ----------

// replacedBy names the entry that supersedes or voids a payout, if any.
func (b *Book) replacedBy(id string) (Payout, bool) {
	for _, p := range b.Payouts {
		if p.Supersedes == id {
			return p, true
		}
	}
	return Payout{}, false
}

// FindPayout looks an entry up by ID.
func (b *Book) FindPayout(id string) (Payout, bool) {
	for _, p := range b.Payouts {
		if p.ID == id {
			return p, true
		}
	}
	return Payout{}, false
}

// Active reports whether a payout is in force: a payout, not voided or superseded.
func (b *Book) Active(p Payout) bool {
	if p.Kind != KindPayout || p.Statement == nil {
		return false
	}
	_, replaced := b.replacedBy(p.ID)
	return !replaced
}

// ActivePayouts are the payouts in force, in the order they were recorded.
func (b *Book) ActivePayouts() []Payout {
	var out []Payout
	for _, p := range b.Payouts {
		if b.Active(p) {
			out = append(out, p)
		}
	}
	return out
}

// VoidPayout withdraws a posted payout without a replacement.
func (b *Book) VoidPayout(id, reason string, now time.Time) (Payout, error) {
	target, ok := b.FindPayout(id)
	if !ok || !b.Active(target) {
		return Payout{}, fmt.Errorf("no payout %s in force to void", id)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Payout{}, fmt.Errorf("say why the payout is voided")
	}
	v := Payout{Kind: KindVoid, Supersedes: id, Reason: reason}
	v.ID, v.Seq = b.next("P")
	v.Recorded = stamp(now)
	b.Payouts = append(b.Payouts, v)
	return v, nil
}

// ---------- challans ----------

// AddChallan records a TDS deposit, or withdraws one entered in error (VoidOf).
func (b *Book) AddChallan(in Challan, now time.Time) (Challan, error) {
	in.Note = strings.TrimSpace(in.Note)
	if in.VoidOf != "" {
		for _, c := range b.Challans {
			if c.ID == in.VoidOf && c.VoidOf == "" && !b.challanVoided(c.ID) {
				if in.Note == "" {
					return Challan{}, fmt.Errorf("say why the deposit entry is withdrawn")
				}
				v := Challan{VoidOf: c.ID, Month: c.Month, Nature: c.Nature, Note: in.Note}
				v.ID, v.Seq = b.next("D")
				v.Recorded = stamp(now)
				b.Challans = append(b.Challans, v)
				return v, nil
			}
		}
		return Challan{}, fmt.Errorf("no deposit %s in force to withdraw", in.VoidOf)
	}
	if in.Month == "" {
		return Challan{}, fmt.Errorf("choose the month of the deductions this deposit pays")
	}
	if _, ok := ParseNature(string(in.Nature)); !ok {
		return Challan{}, fmt.Errorf("choose the nature of payment the deposit was made under")
	}
	if in.Date == "" {
		return Challan{}, fmt.Errorf("a deposit needs the date it was paid")
	}
	if in.Date.Before(in.Month.First()) {
		return Challan{}, fmt.Errorf("the deposit date %s is before the month it pays for", in.Date)
	}
	if in.Amount <= 0 {
		return Challan{}, fmt.Errorf("a deposit needs an amount above zero")
	}
	in.BSR = strings.TrimSpace(in.BSR)
	in.Serial = strings.TrimSpace(in.Serial)
	if in.BSR == "" || in.Serial == "" {
		return Challan{}, fmt.Errorf("a deposit needs the BSR code and challan serial number from the counterfoil: the faculty's certificate quotes them")
	}
	in.ID, in.Seq = b.next("D")
	in.Recorded = stamp(now)
	b.Challans = append(b.Challans, in)
	return in, nil
}

func (b *Book) challanVoided(id string) bool {
	for _, c := range b.Challans {
		if c.VoidOf == id {
			return true
		}
	}
	return false
}

// ActiveChallans are the deposits in force.
func (b *Book) ActiveChallans() []Challan {
	var out []Challan
	for _, c := range b.Challans {
		if c.VoidOf == "" && !b.challanVoided(c.ID) {
			out = append(out, c)
		}
	}
	return out
}
