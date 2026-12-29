package ledger

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// LayoutNote heads every exported certificate file. The columns below are
// THIS TOOL'S OWN working layout, kept in this one file. They are not the
// prescribed layout of Form 16A, Form 131, Form 26Q or Form 140, which are
// prepared through the department's own utilities and TRACES.
const LayoutNote = "Working layout of this tool only - not the prescribed form. Check every figure against the certificate downloaded from TRACES before giving it to anyone."

var certHeader = []string{"faculty", "pan", "pan_status", "nature", "section", "payment_code", "period_paid_for",
	"date_of_payment_or_credit", "amount_paid_or_credited_rs", "rate_percent", "tds_deducted_rs", "tds_deposited_rs",
	"challan_bsr_code", "challan_date", "challan_serial", "payout_entry"}

// WriteCertificatesCSV writes a quarter's certificate inputs, one row per
// deduction and challan.
func WriteCertificatesCSV(w io.Writer, q Quarter) error {
	cw := csv.NewWriter(w)
	head := [][]string{
		{LayoutNote},
		{"centre", q.Centre, "tan", q.TAN},
		{"financial_year", q.FY, "quarter", "Q" + strconv.Itoa(q.Q), "act", q.ActName},
		{"statement_form", q.ReturnForm, "statement_due", string(q.ReturnDue), "certificate_form", q.CertForm, "certificate_due", string(q.CertDue)},
		{},
		certHeader,
	}
	if err := cw.WriteAll(head); err != nil {
		return err
	}
	for _, c := range q.Certificates {
		for _, r := range c.Rows {
			base := []string{c.FacultyName, c.PAN, c.PANStatus, c.Label, c.Section, c.Code, string(r.Period),
				string(r.Date), r.Gross.Plain(), r.RateBP.Plain(), r.TDS.Plain()}
			if len(r.Challans) == 0 {
				if err := cw.Write(append(base, "0.00", "NOT DEPOSITED", "", "", r.PayoutID)); err != nil {
					return err
				}
				continue
			}
			for _, s := range r.Challans {
				var bsr, serial string
				for _, ch := range c.ChallanList {
					if ch.ID == s.ChallanID {
						bsr, serial = ch.BSR, ch.Serial
					}
				}
				if err := cw.Write(append(base, s.Amount.Plain(), bsr, string(s.Date), serial, r.PayoutID)); err != nil {
					return err
				}
			}
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteCostsCSV writes the year's cost ledger by faculty and by batch.
func WriteCostsCSV(w io.Writer, c Costs) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"cost ledger", c.FY})
	_ = cw.Write([]string{"view", "name", "sessions", "minutes", "gross_rs", "tds_rs", "net_rs", "payouts"})
	for _, r := range c.ByFaculty {
		_ = cw.Write([]string{"faculty", r.Name, strconv.Itoa(r.Sessions), strconv.Itoa(r.Minutes), r.Gross.Plain(), r.TDS.Plain(), r.Net.Plain(), strconv.Itoa(r.Payouts)})
	}
	for _, r := range c.ByBatch {
		_ = cw.Write([]string{"batch", r.Name, strconv.Itoa(r.Sessions), strconv.Itoa(r.Minutes), r.Gross.Plain(), "", "", ""})
	}
	for _, r := range c.ByMonth {
		_ = cw.Write([]string{"month", r.Name, strconv.Itoa(r.Sessions), strconv.Itoa(r.Minutes), r.Gross.Plain(), r.TDS.Plain(), r.Net.Plain(), strconv.Itoa(r.Payouts)})
	}
	t := c.Total
	_ = cw.Write([]string{"total", "", strconv.Itoa(t.Sessions), strconv.Itoa(t.Minutes), t.Gross.Plain(), t.TDS.Plain(), t.Net.Plain(), strconv.Itoa(t.Payouts)})
	cw.Flush()
	return cw.Error()
}

// ImportSessions reads a timetable CSV with the columns date, batch, faculty,
// minutes and optionally topic and status (scheduled or delivered). Batch and
// faculty are matched by name with case, spaces and punctuation ignored.
// Nothing is added unless every row is good: a timetable half-imported would
// pay half a month.
func (b *Book) ImportSessions(r io.Reader, now time.Time) (int, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return 0, fmt.Errorf("the file is not readable CSV: %w", err)
	}
	if len(rows) < 2 {
		return 0, fmt.Errorf("the file has no rows under its header")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))] = i
	}
	for _, need := range []string{"date", "batch", "faculty", "minutes"} {
		if _, ok := col[need]; !ok {
			return 0, fmt.Errorf("the header has no %q column: it needs date, batch, faculty, minutes (and may have topic, status)", need)
		}
	}
	cell := func(row []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	facByKey, batByKey := map[string]string{}, map[string]string{}
	for _, f := range b.Faculty {
		facByKey[NameKey(f.Name)] = f.ID
	}
	for _, x := range b.Batches {
		batByKey[NameKey(x.Name)] = x.ID
	}
	var todo []Session
	var bad []string
	for i, row := range rows[1:] {
		line := i + 2
		if strings.Join(row, "") == "" {
			continue
		}
		d, err := ParseDate(cell(row, "date"))
		if err != nil || d == "" {
			bad = append(bad, fmt.Sprintf("line %d: date %q is not YYYY-MM-DD", line, cell(row, "date")))
			continue
		}
		bid, ok := batByKey[NameKey(cell(row, "batch"))]
		if !ok {
			bad = append(bad, fmt.Sprintf("line %d: no batch called %q", line, cell(row, "batch")))
			continue
		}
		fid, ok := facByKey[NameKey(cell(row, "faculty"))]
		if !ok {
			bad = append(bad, fmt.Sprintf("line %d: no faculty member called %q", line, cell(row, "faculty")))
			continue
		}
		mins, err := strconv.Atoi(cell(row, "minutes"))
		if err != nil {
			bad = append(bad, fmt.Sprintf("line %d: minutes %q is not a whole number", line, cell(row, "minutes")))
			continue
		}
		status := strings.ToLower(cell(row, "status"))
		todo = append(todo, Session{Date: d, BatchID: bid, FacultyID: fid, Minutes: mins, Topic: cell(row, "topic"), Status: status})
	}
	if len(bad) > 0 {
		return 0, fmt.Errorf("nothing imported, %d row(s) need fixing: %s", len(bad), strings.Join(bad, "; "))
	}
	// Check every row before adding any.
	trial := *b
	trial.Sessions = append([]Session(nil), b.Sessions...)
	for i, s := range todo {
		if _, err := trial.AddSession(s, now); err != nil {
			return 0, fmt.Errorf("nothing imported, row %d: %w", i+1, err)
		}
	}
	b.Seq, b.Sessions = trial.Seq, trial.Sessions
	return len(todo), nil
}
