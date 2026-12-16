package money

import "testing"

func TestCents_HalfUpWithoutFloatDrift(t *testing.T) {
	cases := map[float64]int64{
		1.005:   101, // float64(1.005) is 1.00499…; read at 6 decimals it is 1.005
		2.675:   268,
		0.125:   13,
		0.124:   12,
		99.999:  10000,
		-1.005:  -101,
		0:       0,
		1234.56: 123456,
	}
	for in, want := range cases {
		if got := Cents(in); got != want {
			t.Errorf("Cents(%v) = %d, want %d", in, got, want)
		}
	}
}

func TestLineTotal(t *testing.T) {
	cases := []struct {
		qty, price float64
		discount   int64
		want       int64
	}{
		{3, 33.333, 0, 10000},                          // 99.999 → 100.00
		{3, 33.33, 0, 9999},                            // 99.99
		{2, 50, 1000, 9000},                            // 100 − 10
		{1, 0.005, 0, 1},                               // half-up
		{7, 1.4285714, 0, 1000},                        // price read at 6 decimals: 1.428571 × 7 = 9.999997
		{1_000_000, 999_999.99, 0, 99_999_999_000_000}, // no overflow
	}
	for _, tc := range cases {
		if got := LineTotal(Micros(tc.qty), Micros(tc.price), tc.discount); got != tc.want {
			t.Errorf("LineTotal(%v × %v − %d) = %d, want %d", tc.qty, tc.price, tc.discount, got, tc.want)
		}
	}
}

func TestApplyRate(t *testing.T) {
	cases := []struct{ base, bp, want int64 }{
		{10000, 1500, 1500},
		{3333, 1500, 500},   // 4.9995 → 5.00
		{3330, 1500, 500},   // 4.995 → 5.00
		{3329, 1500, 499},   // 4.9935
		{12345, 1200, 1481}, // 14.814
		{12345, 0, 0},
		{-3330, 1500, -500},
	}
	for _, tc := range cases {
		if got := ApplyRate(tc.base, tc.bp); got != tc.want {
			t.Errorf("ApplyRate(%d, %d) = %d, want %d", tc.base, tc.bp, got, tc.want)
		}
	}
	if got := RateBasisPoints(0.15); got != 1500 {
		t.Errorf("RateBasisPoints(0.15) = %d", got)
	}
	if got := RateBasisPoints(1.5); got != 15000 {
		t.Errorf("RateBasisPoints(1.5) = %d", got)
	}
}

func TestFormat(t *testing.T) {
	cases := map[int64]string{0: "0.00", 5: "0.05", -5: "-0.05", 1234: "12.34", 100000: "1000.00"}
	for in, want := range cases {
		if got := Format(in); got != want {
			t.Errorf("Format(%d) = %q, want %q", in, got, want)
		}
	}
	micros := map[int64]string{
		100_000_000: "100.00",
		33_333_000:  "33.333",
		1_428_571:   "1.428571",
		500_000:     "0.50",
		1_000_000:   "1.00",
		0:           "0.00",
	}
	for in, want := range micros {
		if got := FormatMicros(in); got != want {
			t.Errorf("FormatMicros(%d) = %q, want %q", in, got, want)
		}
	}
	if got := FormatRate(1500); got != "15.00" {
		t.Errorf("FormatRate(1500) = %q", got)
	}
}
