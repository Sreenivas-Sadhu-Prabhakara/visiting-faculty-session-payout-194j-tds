package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/visiting-faculty-session-payout-194j-tds/internal/ledger"
)

const maxBodyBytes = 4 << 20

// Server wires the local interface and the JSON API over one Store. Every
// figure is parsed here, by the one parser in the ledger package, and every
// rule is applied there; the browser only draws the answers.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/deposits", s.handleDeposits)
	s.mux.HandleFunc("GET /api/quarter", s.handleQuarter)
	s.mux.HandleFunc("GET /api/quarter.csv", s.handleQuarterCSV)
	s.mux.HandleFunc("GET /api/costs", s.handleCosts)
	s.mux.HandleFunc("GET /api/costs.csv", s.handleCostsCSV)

	s.mux.HandleFunc("PUT /api/faculty", s.handleFaculty)
	s.mux.HandleFunc("PUT /api/batch", s.handleBatch)
	s.mux.HandleFunc("POST /api/rate", s.handleRate)
	s.mux.HandleFunc("POST /api/session", s.handleSession)
	s.mux.HandleFunc("POST /api/session/status", s.handleSessionStatus)
	s.mux.HandleFunc("POST /api/sessions.csv", s.handleImportSessions)
	s.mux.HandleFunc("POST /api/collection", s.handleCollection)
	s.mux.HandleFunc("POST /api/opening", s.handleOpening)
	s.mux.HandleFunc("POST /api/preview", s.handlePreview)
	s.mux.HandleFunc("POST /api/payout", s.handlePayout)
	s.mux.HandleFunc("POST /api/void", s.handleVoid)
	s.mux.HandleFunc("POST /api/challan", s.handleChallan)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	s.mux.HandleFunc("PUT /api/figures", s.handleFigures)
	s.mux.HandleFunc("POST /api/confirm", s.handleConfirm)
}

// today is taken at the moment of each request, never cached: a page left
// open overnight still gets the right day.
func (s *Server) today() ledger.Date { return ledger.Date(s.now().Format("2006-01-02")) }

// ---------- reads ----------

type actInfo struct {
	Rules        ledger.ActRules      `json:"rules"`
	Figures      ledger.Figures       `json:"figures"`
	Overridden   bool                 `json:"overridden"`
	Confirmed    bool                 `json:"confirmed"`
	Confirmation *ledger.Confirmation `json:"confirmation"`
}

type facultyInfo struct {
	ledger.Faculty
	PANStatus  string   `json:"panStatus"`
	LookAlikes []string `json:"lookAlikes"`
}

type rateInfo struct {
	ledger.Rate
	Superseded bool `json:"superseded"`
}

type collectionInfo struct {
	ledger.Collection
	Current bool `json:"current"`
}

type payoutInfo struct {
	ledger.Payout
	Active     bool   `json:"active"`
	ReplacedBy string `json:"replacedBy"`
	Stale      string `json:"stale"`
}

type stateResponse struct {
	Today       ledger.Date            `json:"today"`
	FY          string                 `json:"fy"`
	DataFile    string                 `json:"dataFile"`
	Settings    ledger.Settings        `json:"settings"`
	Acts        map[ledger.Act]actInfo `json:"acts"`
	Faculty     []facultyInfo          `json:"faculty"`
	Batches     []ledger.Batch         `json:"batches"`
	Rates       []rateInfo             `json:"rates"`
	Sessions    []ledger.Session       `json:"sessions"`
	Collections []collectionInfo       `json:"collections"`
	Openings    []ledger.Opening       `json:"openings"`
	ActiveOpen  []string               `json:"activeOpenings"`
	Payouts     []payoutInfo           `json:"payouts"`
	Challans    []ledger.Challan       `json:"challans"`
	ActiveCh    []string               `json:"activeChallans"`
	Shortfalls  []ledger.Shortfall     `json:"shortfalls"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := s.today()
	out := stateResponse{Today: today, FY: today.FY(), DataFile: s.store.Path(), Acts: map[ledger.Act]actInfo{},
		Faculty: []facultyInfo{}, Rates: []rateInfo{}, Collections: []collectionInfo{}, Payouts: []payoutInfo{},
		ActiveOpen: []string{}, ActiveCh: []string{}}
	s.store.Read(func(b *ledger.Book) {
		out.Settings = b.Settings
		for _, a := range []ledger.Act{ledger.Act1961, ledger.Act2025} {
			info := actInfo{Rules: ledger.RulesFor(a), Figures: b.FiguresFor(a), Confirmed: b.Confirmed(a)}
			_, info.Overridden = b.Settings.Overrides[a]
			if c, ok := b.Settings.Confirmed[a]; ok {
				info.Confirmation = &c
			}
			out.Acts[a] = info
		}
		for _, f := range b.Faculty {
			out.Faculty = append(out.Faculty, facultyInfo{Faculty: f, PANStatus: ledger.PANStatus(f.PAN, f.PANInoperative), LookAlikes: b.LookAlikes(f.ID, f.Name)})
		}
		out.Batches = b.Batches
		for _, x := range b.Rates {
			out.Rates = append(out.Rates, rateInfo{Rate: x, Superseded: b.Superseded(x)})
		}
		out.Sessions = b.Sessions
		for _, c := range b.Collections {
			cur, _ := b.CollectionFor(c.BatchID, c.Month)
			out.Collections = append(out.Collections, collectionInfo{Collection: c, Current: cur.ID == c.ID})
		}
		out.Openings = b.Openings
		for _, o := range b.ActiveOpenings() {
			out.ActiveOpen = append(out.ActiveOpen, o.ID)
		}
		for _, p := range b.Payouts {
			info := payoutInfo{Payout: p, Active: b.Active(p)}
			for _, q := range b.Payouts {
				if q.Supersedes == p.ID {
					info.ReplacedBy = q.ID
				}
			}
			_, info.Stale = b.Stale(p)
			out.Payouts = append(out.Payouts, info)
		}
		out.Challans = b.Challans
		for _, c := range b.ActiveChallans() {
			out.ActiveCh = append(out.ActiveCh, c.ID)
		}
		out.Shortfalls = b.Shortfalls()
	})
	if out.Shortfalls == nil {
		out.Shortfalls = []ledger.Shortfall{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) asOf(r *http.Request) (ledger.Date, error) {
	d, err := ledger.ParseDate(r.URL.Query().Get("asOf"))
	if err != nil {
		return "", err
	}
	if d == "" {
		d = s.today()
	}
	return d, nil
}

type depositsResponse struct {
	AsOf   ledger.Date          `json:"asOf"`
	Months []ledger.MonthStatus `json:"months"`
}

func (s *Server) handleDeposits(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := depositsResponse{AsOf: asOf}
	s.store.Read(func(b *ledger.Book) { out.Months = b.Deposits(asOf) })
	if out.Months == nil {
		out.Months = []ledger.MonthStatus{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) quarter(r *http.Request) (ledger.Quarter, error) {
	fy, err := ledger.ParseFY(r.URL.Query().Get("fy"))
	if err != nil {
		return ledger.Quarter{}, err
	}
	q, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil || q < 1 || q > 4 {
		return ledger.Quarter{}, fmt.Errorf("choose a quarter, 1 to 4")
	}
	asOf, err := s.asOf(r)
	if err != nil {
		return ledger.Quarter{}, err
	}
	var out ledger.Quarter
	s.store.Read(func(b *ledger.Book) { out, err = b.QuarterInputs(fy, q, asOf) })
	return out, err
}

func (s *Server) handleQuarter(w http.ResponseWriter, r *http.Request) {
	q, err := s.quarter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (s *Server) handleQuarterCSV(w http.ResponseWriter, r *http.Request) {
	q, err := s.quarter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	// No names or PANs in the file name.
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="certificate-inputs-%s-Q%d.csv"`, q.FY, q.Q))
	_ = ledger.WriteCertificatesCSV(w, q)
}

func (s *Server) costs(r *http.Request) (ledger.Costs, error) {
	raw := r.URL.Query().Get("fy")
	if strings.TrimSpace(raw) == "" {
		raw = s.today().FY()
	}
	fy, err := ledger.ParseFY(raw)
	if err != nil {
		return ledger.Costs{}, err
	}
	var out ledger.Costs
	s.store.Read(func(b *ledger.Book) { out = b.CostLedger(fy) })
	return out, nil
}

func (s *Server) handleCosts(w http.ResponseWriter, r *http.Request) {
	c, err := s.costs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleCostsCSV(w http.ResponseWriter, r *http.Request) {
	c, err := s.costs(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="cost-ledger-%s.csv"`, c.FY))
	_ = ledger.WriteCostsCSV(w, c)
}

// ---------- writes ----------

// write decodes the body into in, runs fn under the store's write lock and
// answers with what fn returns.
func write[T any](s *Server, w http.ResponseWriter, r *http.Request, in *T, fn func(b *ledger.Book, now time.Time) (any, error)) {
	if err := decodeBody(r, in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out any
	now := s.now()
	if err := s.store.Write(func(b *ledger.Book) error {
		var err error
		out, err = fn(b, now)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleFaculty(w http.ResponseWriter, r *http.Request) {
	var in ledger.Faculty
	write(s, w, r, &in, func(b *ledger.Book, _ time.Time) (any, error) { return b.PutFaculty(in) })
}

func (s *Server) handleBatch(w http.ResponseWriter, r *http.Request) {
	var in ledger.Batch
	write(s, w, r, &in, func(b *ledger.Book, _ time.Time) (any, error) { return b.PutBatch(in) })
}

type rateRequest struct {
	FacultyID string `json:"facultyId"`
	BatchID   string `json:"batchId"`
	Basis     string `json:"basis"`
	Amount    string `json:"amount"`
	Share     string `json:"share"`
	Nature    string `json:"nature"`
	From      string `json:"from"`
	Note      string `json:"note"`
}

func (s *Server) handleRate(w http.ResponseWriter, r *http.Request) {
	var in rateRequest
	write(s, w, r, &in, func(b *ledger.Book, now time.Time) (any, error) {
		rate := ledger.Rate{FacultyID: in.FacultyID, BatchID: in.BatchID, Basis: ledger.Basis(in.Basis), Nature: ledger.Nature(in.Nature), Note: in.Note}
		var err error
		if rate.From, err = ledger.ParseDate(in.From); err != nil {
			return nil, err
		}
		switch rate.Basis {
		case ledger.PerSession, ledger.PerHour:
			if rate.Unit, err = ledger.ParseMoney(in.Amount, "the rate"); err != nil {
				return nil, err
			}
		case ledger.Share:
			if rate.ShareBP, err = ledger.ParsePercent(in.Share, "the share"); err != nil {
				return nil, err
			}
		}
		return b.AddRate(rate, now)
	})
}

type sessionRequest struct {
	Date      string `json:"date"`
	BatchID   string `json:"batchId"`
	FacultyID string `json:"facultyId"`
	Minutes   string `json:"minutes"`
	Topic     string `json:"topic"`
	Status    string `json:"status"`
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	var in sessionRequest
	write(s, w, r, &in, func(b *ledger.Book, now time.Time) (any, error) {
		d, err := ledger.ParseDate(in.Date)
		if err != nil {
			return nil, err
		}
		mins, err := strconv.Atoi(strings.TrimSpace(in.Minutes))
		if err != nil {
			return nil, fmt.Errorf("the length %q is not a whole number of minutes", in.Minutes)
		}
		return b.AddSession(ledger.Session{Date: d, BatchID: in.BatchID, FacultyID: in.FacultyID, Minutes: mins, Topic: in.Topic, Status: in.Status}, now)
	})
}

type statusRequest struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

func (s *Server) handleSessionStatus(w http.ResponseWriter, r *http.Request) {
	var in statusRequest
	write(s, w, r, &in, func(b *ledger.Book, now time.Time) (any, error) {
		return b.SetSessionStatus(in.ID, in.Status, in.Note, now)
	})
}

func (s *Server) handleImportSessions(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to import: %w", err))
		return
	}
	var n int
	if err := s.store.Write(func(b *ledger.Book) error {
		var err error
		n, err = b.ImportSessions(strings.NewReader(string(body)), s.now())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"imported": n})
}

type collectionRequest struct {
	BatchID string `json:"batchId"`
	Month   string `json:"month"`
	Amount  string `json:"amount"`
	Note    string `json:"note"`
}

func (s *Server) handleCollection(w http.ResponseWriter, r *http.Request) {
	var in collectionRequest
	write(s, w, r, &in, func(b *ledger.Book, now time.Time) (any, error) {
		m, err := ledger.ParseMonth(in.Month)
		if err != nil {
			return nil, err
		}
		amt, err := ledger.ParseMoney(in.Amount, "the collection")
		if err != nil {
			return nil, err
		}
		return b.AddCollection(ledger.Collection{BatchID: in.BatchID, Month: m, Amount: amt, Note: in.Note}, now)
	})
}

type openingRequest struct {
	FacultyID string `json:"facultyId"`
	FY        string `json:"fy"`
	Nature    string `json:"nature"`
	Gross     string `json:"gross"`
	TDS       string `json:"tds"`
	Note      string `json:"note"`
	VoidOf    string `json:"voidOf"`
}

func (s *Server) handleOpening(w http.ResponseWriter, r *http.Request) {
	var in openingRequest
	write(s, w, r, &in, func(b *ledger.Book, now time.Time) (any, error) {
		if in.VoidOf != "" {
			return b.AddOpening(ledger.Opening{VoidOf: in.VoidOf, Note: in.Note}, now)
		}
		gross, err := ledger.ParseMoney(in.Gross, "the fees paid")
		if err != nil {
			return nil, err
		}
		tds, err := ledger.ParseMoney(in.TDS, "the tax deducted")
		if err != nil {
			return nil, err
		}
		return b.AddOpening(ledger.Opening{FacultyID: in.FacultyID, FY: in.FY, Nature: ledger.Nature(in.Nature), Gross: gross, TDS: tds, Note: in.Note}, now)
	})
}

type payoutRequest struct {
	FacultyID  string `json:"facultyId"`
	Period     string `json:"period"`
	CreditDate string `json:"creditDate"`
	PaidDate   string `json:"paidDate"`
	Supersedes string `json:"supersedes"`
}

func (s *Server) request(in payoutRequest) (ledger.Request, error) {
	req := ledger.Request{FacultyID: in.FacultyID, Supersedes: in.Supersedes, Today: s.today()}
	var err error
	if strings.TrimSpace(in.Period) != "" {
		if req.Period, err = ledger.ParseMonth(in.Period); err != nil {
			return req, err
		}
	}
	if req.CreditDate, err = ledger.ParseDate(in.CreditDate); err != nil {
		return req, err
	}
	if req.PaidDate, err = ledger.ParseDate(in.PaidDate); err != nil {
		return req, err
	}
	return req, nil
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var in payoutRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req, err := s.request(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var st ledger.Statement
	s.store.Read(func(b *ledger.Book) { st = b.Preview(req) })
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handlePayout(w http.ResponseWriter, r *http.Request) {
	var in payoutRequest
	write(s, w, r, &in, func(b *ledger.Book, now time.Time) (any, error) {
		req, err := s.request(in)
		if err != nil {
			return nil, err
		}
		return b.Post(req, now)
	})
}

type voidRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

func (s *Server) handleVoid(w http.ResponseWriter, r *http.Request) {
	var in voidRequest
	write(s, w, r, &in, func(b *ledger.Book, now time.Time) (any, error) { return b.VoidPayout(in.ID, in.Reason, now) })
}

type challanRequest struct {
	Month  string `json:"month"`
	Nature string `json:"nature"`
	Date   string `json:"date"`
	Amount string `json:"amount"`
	BSR    string `json:"bsr"`
	Serial string `json:"serial"`
	Note   string `json:"note"`
	VoidOf string `json:"voidOf"`
}

func (s *Server) handleChallan(w http.ResponseWriter, r *http.Request) {
	var in challanRequest
	write(s, w, r, &in, func(b *ledger.Book, now time.Time) (any, error) {
		if in.VoidOf != "" {
			return b.AddChallan(ledger.Challan{VoidOf: in.VoidOf, Note: in.Note}, now)
		}
		c := ledger.Challan{Nature: ledger.Nature(in.Nature), BSR: in.BSR, Serial: in.Serial, Note: in.Note}
		var err error
		if c.Month, err = ledger.ParseMonth(in.Month); err != nil {
			return nil, err
		}
		if c.Date, err = ledger.ParseDate(in.Date); err != nil {
			return nil, err
		}
		if c.Date != "" && s.today().Before(c.Date) {
			return nil, fmt.Errorf("the deposit date %s is after today: record a deposit once it is made", c.Date)
		}
		if c.Amount, err = ledger.ParseMoney(in.Amount, "the amount deposited"); err != nil {
			return nil, err
		}
		return b.AddChallan(c, now)
	})
}

type settingsRequest struct {
	Centre        string            `json:"centre"`
	TAN           string            `json:"tan"`
	PayerType     string            `json:"payerType"`
	TurnoverAbove map[string]string `json:"turnoverAbove"`
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	write(s, w, r, &in, func(b *ledger.Book, _ time.Time) (any, error) {
		switch in.PayerType {
		case "", "entity", "individual":
		default:
			return nil, fmt.Errorf("%q is not a payer type", in.PayerType)
		}
		turnover := map[string]string{}
		for fy, v := range in.TurnoverAbove {
			if _, err := ledger.ParseFY(fy); err != nil {
				return nil, err
			}
			switch v {
			case "yes", "no":
				turnover[fy] = v
			case "":
			default:
				return nil, fmt.Errorf("the turnover answer for %s must be yes or no", fy)
			}
		}
		b.Settings.Centre = strings.TrimSpace(in.Centre)
		b.Settings.TAN = strings.ToUpper(strings.TrimSpace(in.TAN))
		b.Settings.PayerType = in.PayerType
		b.Settings.TurnoverAbove = turnover
		return b.Settings, nil
	})
}

type figuresRequest struct {
	Act             string `json:"act"`
	Professional    string `json:"professional"`
	Technical       string `json:"technical"`
	Threshold       string `json:"threshold"`
	NoPAN           string `json:"noPan"`
	CustomLabel     string `json:"customLabel"`
	CustomRate      string `json:"customRate"`
	CustomThreshold string `json:"customThreshold"`
}

func (s *Server) handleFigures(w http.ResponseWriter, r *http.Request) {
	var in figuresRequest
	write(s, w, r, &in, func(b *ledger.Book, _ time.Time) (any, error) {
		var f ledger.Figures
		var err error
		if f.ProfessionalBP, err = ledger.ParsePercent(in.Professional, "the professional fees rate"); err != nil {
			return nil, err
		}
		if f.TechnicalBP, err = ledger.ParsePercent(in.Technical, "the technical fees rate"); err != nil {
			return nil, err
		}
		if f.Threshold, err = ledger.ParseMoney(in.Threshold, "the yearly limit"); err != nil {
			return nil, err
		}
		if f.NoPANBP, err = ledger.ParsePercent(in.NoPAN, "the no-PAN rate"); err != nil {
			return nil, err
		}
		f.CustomLabel = strings.TrimSpace(in.CustomLabel)
		if f.CustomLabel != "" {
			if f.CustomBP, err = ledger.ParsePercent(in.CustomRate, "your classification's rate"); err != nil {
				return nil, err
			}
			if f.CustomThreshold, err = ledger.ParseMoney(in.CustomThreshold, "your classification's yearly limit"); err != nil {
				return nil, err
			}
		}
		act := ledger.Act(in.Act)
		if err := b.SetFigures(act, f); err != nil {
			return nil, err
		}
		return b.FiguresFor(act), nil
	})
}

type confirmRequest struct {
	Act string `json:"act"`
	By  string `json:"by"`
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var in confirmRequest
	write(s, w, r, &in, func(b *ledger.Book, now time.Time) (any, error) {
		if err := b.Confirm(ledger.Act(in.Act), in.By, now); err != nil {
			return nil, err
		}
		return b.Settings.Confirmed[ledger.Act(in.Act)], nil
	})
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("the request was empty")
		}
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
