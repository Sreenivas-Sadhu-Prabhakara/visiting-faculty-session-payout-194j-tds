// Package ledger works out what a coaching centre owes each visiting faculty
// member for a month, how much tax it must deduct from that under the
// professional-fees TDS rule, and whether what it deducted has been deposited
// on time. It keeps the payouts and deposits as an append-only ledger.
//
// Every function here is pure: nothing touches the network or the filesystem,
// and "today" is always passed in. Money is whole paise in an int64 and
// percentages are basis points, so no binary floating point enters a sum.
package ledger

import (
	"fmt"
	"regexp"
	"strings"
)

// Paise is an amount in rupees times 100. 100 = Rs 1.00.
type Paise int64

// BP is a percentage in basis points. 1000 = 10.00%.
type BP int64

// A comma is accepted only as a well-formed thousands separator, in Indian
// (1,00,000) or international (100,000) grouping. Anything else ("1,5",
// "1,00,00", "80,50") is refused rather than read as some other number.
var (
	indianGroups = regexp.MustCompile(`^[0-9]{1,2}(,[0-9]{2})*,[0-9]{3}$`)
	intlGroups   = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{3})+$`)
	plainDigits  = regexp.MustCompile(`^[0-9]+$`)
)

// parseFixed reads a non-negative decimal with at most places decimal places
// and returns it scaled by 10^places. what names the field in messages.
func parseFixed(raw, what string, places int) (int64, error) {
	t := strings.TrimSpace(raw)
	for _, sym := range []string{"₹", "Rs.", "Rs", "INR"} {
		if strings.HasPrefix(t, sym) {
			t = strings.TrimSpace(t[len(sym):])
			break
		}
	}
	t = strings.TrimSpace(strings.TrimSuffix(t, "%"))
	if t == "" {
		return 0, fmt.Errorf("%s is blank: type 0 if it is nothing", what)
	}
	if strings.HasPrefix(t, "-") {
		return 0, fmt.Errorf("%s %q is negative: this field takes zero or more", what, raw)
	}
	whole, frac := t, ""
	if i := strings.IndexByte(t, '.'); i >= 0 {
		whole, frac = t[:i], t[i+1:]
	}
	if whole == "" {
		whole = "0"
	}
	if strings.ContainsRune(whole, ',') {
		if !indianGroups.MatchString(whole) && !intlGroups.MatchString(whole) {
			return 0, fmt.Errorf("%s %q has a comma that is not a thousands separator: write 1,00,000 or 100,000, and use a full stop for decimals", what, raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if !plainDigits.MatchString(whole) || (frac != "" && !plainDigits.MatchString(frac)) {
		return 0, fmt.Errorf("%s %q is not a number", what, raw)
	}
	if len(frac) > places {
		return 0, fmt.Errorf("%s %q has more than %d decimal places", what, raw, places)
	}
	if len(whole) > 12 {
		return 0, fmt.Errorf("%s %q is too large", what, raw)
	}
	var n int64
	for _, c := range whole {
		n = n*10 + int64(c-'0')
	}
	for i := 0; i < places; i++ {
		n *= 10
		if i < len(frac) {
			n += int64(frac[i] - '0')
		}
	}
	return n, nil
}

// ParseMoney reads "1,250.50", "1,00,000" or "₹ 450" into paise.
func ParseMoney(raw, what string) (Paise, error) {
	n, err := parseFixed(raw, what, 2)
	return Paise(n), err
}

// ParsePercent reads "10" or "2.5%" into basis points, refusing more than 100%.
func ParsePercent(raw, what string) (BP, error) {
	n, err := parseFixed(raw, what, 2)
	if err != nil {
		return 0, err
	}
	if n > 10000 {
		return 0, fmt.Errorf("%s %q is more than 100%%", what, raw)
	}
	return BP(n), nil
}

// ApplyBP is rate applied to base, rounded half up to the paisa. It is the
// only place a percentage meets money.
func ApplyBP(base Paise, rate BP) Paise {
	return Paise((int64(base)*int64(rate) + 5000) / 10000)
}

// PerMinutes prices minutes of teaching at an hourly rate, half up to the paisa.
func PerMinutes(perHour Paise, minutes int) Paise {
	return Paise((int64(perHour)*int64(minutes) + 30) / 60)
}

// Plain renders paise the way the input fields read them back: "50000.00",
// no grouping. Anything the tool writes into a form goes through this.
func (p Paise) Plain() string {
	if p < 0 {
		return "-" + (-p).Plain()
	}
	return fmt.Sprintf("%d.%02d", int64(p)/100, int64(p)%100)
}

// String renders paise with Indian grouping, e.g. "1,23,456.78".
func (p Paise) String() string {
	if p < 0 {
		return "-" + (-p).String()
	}
	digits := fmt.Sprintf("%d", int64(p)/100)
	if len(digits) > 3 {
		head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		if head != "" {
			parts = append([]string{head}, parts...)
		}
		digits = strings.Join(parts, ",") + "," + tail
	}
	return fmt.Sprintf("%s.%02d", digits, int64(p)%100)
}

// Plain renders basis points as the percent the input reads back: "10", "2.5".
func (b BP) Plain() string {
	s := fmt.Sprintf("%d.%02d", int64(b)/100, int64(b)%100)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}
