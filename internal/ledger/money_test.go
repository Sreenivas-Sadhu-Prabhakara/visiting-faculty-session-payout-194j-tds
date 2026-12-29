package ledger

import "testing"

func TestParseMoneyCommas(t *testing.T) {
	good := map[string]Paise{
		"1,00,000":    1_00_000_00,
		"100,000":     1_00_000_00,
		"₹ 2,500.50":  2_500_50,
		"Rs 450":      450_00,
		"0.5":         50,
		"12,34,567.8": 12_34_567_80,
	}
	for in, want := range good {
		got, err := ParseMoney(in, "fee")
		if err != nil || got != want {
			t.Errorf("ParseMoney(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"1,5", "1,00,00", "80,50", "1.234", "-5", "", "12a", "1,0000"} {
		if _, err := ParseMoney(in, "fee"); err == nil {
			t.Errorf("ParseMoney(%q) accepted a malformed amount", in)
		}
	}
}

func TestPlainRoundTrips(t *testing.T) {
	for _, p := range []Paise{0, 1, 99, 50_000_00, 12_34_567_89} {
		back, err := ParseMoney(p.Plain(), "x")
		if err != nil || back != p {
			t.Errorf("%d -> %q -> %d, %v", p, p.Plain(), back, err)
		}
		back2, err := ParseMoney(p.String(), "x")
		if err != nil || back2 != p {
			t.Errorf("%d -> %q (display) -> %d, %v", p, p.String(), back2, err)
		}
	}
	for _, b := range []BP{1000, 200, 2000, 1250, 5} {
		back, err := ParsePercent(b.Plain(), "x")
		if err != nil || back != b {
			t.Errorf("%d bp -> %q -> %d, %v", b, b.Plain(), back, err)
		}
	}
}

func TestRoundingHalfUp(t *testing.T) {
	if got := ApplyBP(5, 1000); got != 1 { // 0.5 paisa rounds up
		t.Errorf("ApplyBP(5, 10%%) = %d, want 1", got)
	}
	if got := ApplyBP(4, 1000); got != 0 {
		t.Errorf("ApplyBP(4, 10%%) = %d, want 0", got)
	}
	if got := PerMinutes(999_00, 50); got != 832_50 {
		t.Errorf("50 min at Rs 999/h = %d, want 83250", got)
	}
	if got := PerMinutes(1, 30); got != 1 { // half a paisa up
		t.Errorf("PerMinutes(1, 30) = %d", got)
	}
}

func TestPercentRefusesOver100(t *testing.T) {
	if _, err := ParsePercent("120", "share"); err == nil {
		t.Error("120% accepted")
	}
}
