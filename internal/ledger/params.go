package ledger

// This file is the only place a statutory figure lives. Every rate, limit,
// section number, form number and date rule the tool prints comes from here,
// each with the source it was checked against. The numeric figures can be
// overridden by the operator in Rules & settings; until the operator confirms
// the figures for an Act, statements are stamped DRAFT and nothing can be
// posted under that Act.

// Act names the income-tax law a payout falls under.
type Act string

const (
	Act1961 Act = "1961"
	Act2025 Act = "2025"
)

// Nature is the kind of fee a rate card pays, which decides the TDS rate and
// which yearly limit it counts against.
type Nature string

const (
	Professional Nature = "professional"
	Technical    Nature = "technical"
	// Custom is a classification the operator defines themselves, for a centre
	// whose adviser treats visiting faculty as something other than
	// professional or technical fees. No source settles this (see README).
	Custom Nature = "custom"
)

// ParseNature refuses anything that is not one of the three natures. There is
// deliberately no default: the classification is the centre's call.
func ParseNature(raw string) (Nature, bool) {
	switch Nature(raw) {
	case Professional, Technical, Custom:
		return Nature(raw), true
	}
	return "", false
}

// SwitchDate is the first day the Income-tax Act 2025 applies, judged on the
// earlier of the credit date and the payment date.
const SwitchDate Date = "2026-04-01"

// EarliestDate is the first day this tool holds figures for. FY 2024-25 and
// earlier had a Rs 30,000 limit for these fees; the tool refuses those dates
// rather than apply the wrong limit.
const EarliestDate Date = "2025-04-01"

// Source is one figure and where it was checked.
type Source struct {
	Figure  string `json:"figure"`
	URL     string `json:"url"`
	Checked string `json:"checked"`
}

// Figures are the numbers the operator can override and must confirm.
type Figures struct {
	ProfessionalBP BP    `json:"professionalBP"`
	TechnicalBP    BP    `json:"technicalBP"`
	Threshold      Paise `json:"threshold"`
	NoPANBP        BP    `json:"noPanBP"`
	// The custom nature: the operator's own classification.
	CustomLabel     string `json:"customLabel"`
	CustomBP        BP     `json:"customBP"`
	CustomThreshold Paise  `json:"customThreshold"`
}

// ActRules is everything printed for payouts under one Act.
type ActRules struct {
	Act               Act               `json:"act"`
	Name              string            `json:"name"`
	Section           map[Nature]string `json:"section"`
	Code              map[Nature]string `json:"code"`
	NoPANSection      string            `json:"noPanSection"`
	ReturnForm        string            `json:"returnForm"`
	CertificateForm   string            `json:"certificateForm"`
	DepositRule       string            `json:"depositRule"`
	InterestSection   string            `json:"interestSection"`
	LateFeeSection    string            `json:"lateFeeSection"`
	DisallowSection   string            `json:"disallowSection"`
	InterestShortBP   BP                `json:"interestShortBP"`    // a month, tax not deducted
	InterestLateBP    BP                `json:"interestLateBP"`     // a month, deducted but not deposited
	DisallowBP        BP                `json:"disallowBP"`         // share of the fee disallowed
	TurnoverBusiness  Paise             `json:"turnoverBusiness"`   // individual/HUF payer test
	TurnoverProfessio Paise             `json:"turnoverProfession"` // individual/HUF payer test
	Defaults          Figures           `json:"defaults"`
	Sources           []Source          `json:"sources"`
}

const (
	srcTDSCompliance = "https://www.incometax.gov.in/iec/foportal/help/all-topics/e-filing-services/tds-compliance"
	src393           = "https://www.aubsp.com/income-tax-act-2025-section-393"
	srcTally         = "https://help.tallysolutions.com/tds-nature-of-payment-income-tax-act/"
	src397           = "https://blog.tdsman.com/2026/12/higher-rate-of-tds-for-non-furnishing-of-pan-section-3972-206aa-206cc/"
	srcForms         = "https://www.taxmann.com/post/blog/section-393-income-tax-act-2025-tds"
	srcBCAS          = "https://bcasonline.org/wp-content/uploads/2026/04/Convergence-Divergence-Provisions-Procedures-of-TDS-and-TCS-Changes-in-Income-Tax-Act-2025-vs-Income-Tax-Act-1961.pdf"
	srcDeposit       = "https://taxguru.in/income-tax/7-october-2026-tds-tcs-deposit-deadline-income-tax-act-2025-compliance-guide.html"
	src398           = "https://www.aubsp.com/income-tax-act-2025-section-398"
	src427           = "https://www.aubsp.com/income-tax-act-2025-section-427"
	src194J2025      = "https://cleartax.in/s/tds-and-tcs-changes-from-april-2025"
	checkedLaw       = "law_check 22 Dec 2026, confirmed by a second agent"
)

var rules = map[Act]ActRules{
	Act1961: {
		Act:               Act1961,
		Name:              "Income-tax Act, 1961",
		Section:           map[Nature]string{Professional: "Section 194J", Technical: "Section 194J", Custom: ""},
		Code:              map[Nature]string{},
		NoPANSection:      "Section 206AA",
		ReturnForm:        "Form 26Q",
		CertificateForm:   "Form 16A",
		DepositRule:       "Rule 30, Income-tax Rules 1962",
		InterestSection:   "Section 201(1A)",
		LateFeeSection:    "Section 234E",
		DisallowSection:   "Section 40(a)(ia)",
		InterestShortBP:   100,
		InterestLateBP:    150,
		DisallowBP:        3000,
		TurnoverBusiness:  100_00_000_00,
		TurnoverProfessio: 50_00_000_00,
		Defaults: Figures{ProfessionalBP: 1000, TechnicalBP: 200, Threshold: 50_000_00, NoPANBP: 2000,
			CustomLabel: "", CustomBP: 0, CustomThreshold: 0},
		Sources: []Source{
			{"Rs 50,000 limit for professional and technical fees from 1 April 2025 (was Rs 30,000)", src194J2025, "web search 29 Dec 2026"},
			{"1961 Act and its forms apply where the earlier of credit or payment is on or before 31 March 2026", srcTDSCompliance, checkedLaw},
			{"Rates 10% / 2%, interest 1% and 1.5% a month or part, 30% disallowance: carried over unchanged into the 2025 Act", srcTDSCompliance, checkedLaw},
		},
	},
	Act2025: {
		Act:  Act2025,
		Name: "Income-tax Act, 2025",
		Section: map[Nature]string{
			Professional: "Section 393(1), Table Sl. No. 6(iii)",
			Technical:    "Section 393(1), Table Sl. No. 6(iii)",
			Custom:       "",
		},
		Code:              map[Nature]string{Professional: "1027", Technical: "1026"},
		NoPANSection:      "Section 397(2)",
		ReturnForm:        "Form 140",
		CertificateForm:   "Form 131",
		DepositRule:       "Rule 218, Income-tax Rules 2026",
		InterestSection:   "Section 398",
		LateFeeSection:    "Section 427",
		DisallowSection:   "Section 35(b)",
		InterestShortBP:   100,
		InterestLateBP:    150,
		DisallowBP:        3000,
		TurnoverBusiness:  100_00_000_00,
		TurnoverProfessio: 50_00_000_00,
		Defaults: Figures{ProfessionalBP: 1000, TechnicalBP: 200, Threshold: 50_000_00, NoPANBP: 2000,
			CustomLabel: "", CustomBP: 0, CustomThreshold: 0},
		Sources: []Source{
			{"Professional fees 10% (code 1027), technical fees 2% (code 1026), Rs 50,000 a year, section 393(1) Table Sl. No. 6(iii)", src393, checkedLaw},
			{"Payment codes 1026 and 1027", srcTally, checkedLaw},
			{"Individual/HUF payer deducts only if last year's turnover was above Rs 1 crore (business) or Rs 50 lakh (profession)", src393, "law_check 22 Dec 2026, corrected by a second agent"},
			{"No valid PAN: 20% under section 397(2)", src397, checkedLaw},
			{"Form 140 (was 26Q), Form 131 (was 16A); certificate dates 15 Aug, 15 Nov, 15 Feb, 15 Jun", srcForms, checkedLaw},
			{"Quarterly statements 31 Jul, 31 Oct, 31 Jan, 31 May", srcBCAS, checkedLaw},
			{"Deposit by the 7th of the next month, 30 April for March (Rule 218)", srcDeposit, checkedLaw},
			{"Interest 1% a month or part (not deducted), 1.5% a month or part from deduction (not deposited)", src398, checkedLaw},
			{"Late statement fee Rs 200 a day, capped at the tax", src427, checkedLaw},
			{"30% of the sum disallowed if TDS not deducted or not deposited (section 35(b))", srcTDSCompliance, checkedLaw},
		},
	},
}

// RulesFor returns the fixed rules for an Act.
func RulesFor(a Act) ActRules { return rules[a] }

// ActFor picks the Act from the earlier of the credit and payment dates.
func ActFor(deduction Date) Act {
	if deduction.Before(SwitchDate) {
		return Act1961
	}
	return Act2025
}

// RateFor is the normal rate for a nature under the figures.
func (f Figures) RateFor(n Nature) BP {
	switch n {
	case Professional:
		return f.ProfessionalBP
	case Technical:
		return f.TechnicalBP
	case Custom:
		return f.CustomBP
	}
	return 0
}

// ThresholdFor is the yearly limit for a nature. Professional and technical
// fees each have their own Rs 50,000; they are not added together.
func (f Figures) ThresholdFor(n Nature) Paise {
	if n == Custom {
		return f.CustomThreshold
	}
	return f.Threshold
}

// Validate refuses figures that cannot be right as typed.
func (f Figures) Validate() []string {
	var out []string
	if f.ProfessionalBP <= 0 || f.TechnicalBP <= 0 || f.NoPANBP <= 0 {
		out = append(out, "a rate is zero: every rate must be above 0%")
	}
	if f.Threshold <= 0 {
		out = append(out, "the yearly limit is zero")
	}
	if f.CustomLabel != "" && f.CustomBP <= 0 {
		out = append(out, "the custom classification has no rate")
	}
	return out
}
