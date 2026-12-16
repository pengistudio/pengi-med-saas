// Package money is the one place amounts are rounded. Amounts are integer
// cents; quantities and unit prices are integer micros (6 decimals, the most
// the SRI XSD admits for cantidad and precioUnitario). Every rounding is
// half-up (half away from zero) on integers, so a sum of rounded parts never
// drifts from the rounded total the SRI recomputes (error 52, "diferencias").
package money

import (
	"fmt"
	"math"
	"math/big"
	"strings"
)

const (
	microsPerUnit = 1_000_000
	microsPerCent = 10_000
	// basisPointsPerUnit: a rate in basis points (1500 = 15%).
	basisPointsPerUnit = 10_000
)

// Micros converts a float amount to integer micros (6 decimals, half-up).
// Float inputs (catalog prices, quantities) are read at 6 decimals first, so
// 1.005 becomes 1_005_000 and then rounds to 1.01, not to 1.00.
func Micros(v float64) int64 {
	return int64(math.Round(v * microsPerUnit))
}

// Cents converts a float amount to integer cents, half-up.
func Cents(v float64) int64 {
	return MicrosToCents(Micros(v))
}

// MicrosToCents rounds micros to cents, half away from zero.
func MicrosToCents(m int64) int64 {
	return divRound(m, microsPerCent)
}

// Float is cents as a float, for the float64 columns that store amounts.
func Float(cents int64) float64 {
	return float64(cents) / 100
}

// LineTotal is round(quantity × unitPrice − discount) in cents, from quantity
// and unit price in micros and the discount in cents. The product is exact
// (big integers), so large quantities or prices never overflow.
func LineTotal(quantityMicros, unitPriceMicros, discountCents int64) int64 {
	// quantity × price is at scale 1e12; cents are scale 1e2.
	product := new(big.Int).Mul(big.NewInt(quantityMicros), big.NewInt(unitPriceMicros))
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(10), nil)
	product.Sub(product, new(big.Int).Mul(big.NewInt(discountCents), scale))
	return bigDivRound(product, scale)
}

// GrossCents is round(quantity × unitPrice) in cents.
func GrossCents(quantityMicros, unitPriceMicros int64) int64 {
	return LineTotal(quantityMicros, unitPriceMicros, 0)
}

// RateBasisPoints converts a fractional rate (0.15) to basis points (1500).
func RateBasisPoints(rate float64) int64 {
	return int64(math.Round(rate * basisPointsPerUnit))
}

// ApplyRate is round(base × rate) in cents, with rate in basis points.
func ApplyRate(baseCents, rateBasisPoints int64) int64 {
	product := new(big.Int).Mul(big.NewInt(baseCents), big.NewInt(rateBasisPoints))
	return bigDivRound(product, big.NewInt(basisPointsPerUnit))
}

// Format renders cents with exactly 2 decimals: 1234 → "12.34", -5 → "-0.05".
func Format(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// FormatMicros renders micros with at least 2 and at most 6 decimals, without
// trailing zeros past the second: 100_000_000 → "100.00", 33_333_000 → "33.333".
func FormatMicros(m int64) string {
	sign := ""
	if m < 0 {
		sign = "-"
		m = -m
	}
	frac := strings.TrimRight(fmt.Sprintf("%06d", m%microsPerUnit), "0")
	for len(frac) < 2 {
		frac += "0"
	}
	return fmt.Sprintf("%s%d.%s", sign, m/microsPerUnit, frac)
}

// FormatRate renders a rate in basis points as a percentage with 2 decimals:
// 1500 → "15.00" (the XSD tarifa).
func FormatRate(rateBasisPoints int64) string {
	return Format(rateBasisPoints)
}

// divRound is n/d rounded half away from zero (d > 0).
func divRound(n, d int64) int64 {
	if n >= 0 {
		return (n + d/2) / d
	}
	return -((-n + d/2) / d)
}

func bigDivRound(n, d *big.Int) int64 {
	half := new(big.Int).Quo(d, big.NewInt(2))
	abs := new(big.Int).Abs(n)
	abs.Add(abs, half)
	abs.Quo(abs, d)
	if n.Sign() < 0 {
		abs.Neg(abs)
	}
	return abs.Int64()
}
