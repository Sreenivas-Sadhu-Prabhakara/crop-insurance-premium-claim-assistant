// Package crop holds every rule the crop-insurance assistant applies: the
// farmer-share premium, the enrolment deadline board, the loss record and the
// documentation pack. It has no I/O, so all of it is tested on plain values.
//
// Money is held in integer minor units (paise, centavos). Every figure the
// user types is parsed as an exact decimal (math/big.Rat), worked exactly, and
// rounded once, half away from zero, to the minor unit. No binary float ever
// touches an amount.
package crop

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// Country is the market a figure belongs to. It decides the currency, the
// premium rule and the clock a loss is timed on.
type Country string

const (
	India       Country = "IN"
	Philippines Country = "PH"
)

// Valid reports whether c is one of the two markets this tool knows.
func (c Country) Valid() bool { return c == India || c == Philippines }

// Currency is the symbol printed beside an amount for the country.
func (c Country) Currency() string {
	if c == Philippines {
		return "PHP"
	}
	return "INR"
}

var decimalRe = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// ParseDecimal reads a non-negative decimal the way a farmer or helper types
// it ("25000", "1.5", "0.4047"). Commas, signs, exponents and fractions are
// refused rather than guessed at: "1,5" could be one and a half or fifteen.
func ParseDecimal(field, raw string, maxPlaces int) (*big.Rat, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, fmt.Errorf("%s is empty", field)
	}
	if strings.Contains(s, ",") {
		return nil, fmt.Errorf("%s %q: type digits without commas, with a dot for decimals", field, raw)
	}
	if !decimalRe.MatchString(s) {
		return nil, fmt.Errorf("%s %q is not a plain number", field, raw)
	}
	if i := strings.IndexByte(s, '.'); i >= 0 && len(s)-i-1 > maxPlaces {
		return nil, fmt.Errorf("%s %q has more than %d decimal places", field, raw, maxPlaces)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("%s %q is not a number", field, raw)
	}
	return r, nil
}

// RoundHalfUp rounds a non-negative rational to the nearest integer, a half
// going up. It is the one rounding step every amount goes through.
func RoundHalfUp(r *big.Rat) int64 {
	num := new(big.Int).Set(r.Num())
	den := r.Denom()
	// floor((2*num + den) / (2*den))
	num.Mul(num, big.NewInt(2)).Add(num, den)
	q := new(big.Int).Quo(num, new(big.Int).Mul(den, big.NewInt(2)))
	return q.Int64()
}

// ToMinor turns a whole-currency rational (rupees, pesos) into minor units.
func ToMinor(r *big.Rat) int64 {
	return RoundHalfUp(new(big.Rat).Mul(r, big.NewRat(100, 1)))
}

// RatString prints a rational with exactly places decimals, rounded half up.
func RatString(r *big.Rat, places int) string {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	n := RoundHalfUp(new(big.Rat).Mul(r, new(big.Rat).SetInt(scale)))
	if places == 0 {
		return fmt.Sprint(n)
	}
	s := fmt.Sprintf("%0*d", places+1, n)
	return s[:len(s)-places] + "." + s[len(s)-places:]
}

// FormatMinor prints minor units with the country's digit grouping: Indian
// lakh/crore grouping (12,34,567.89) for India, thousands for the Philippines.
func FormatMinor(c Country, minor int64) string {
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	whole, frac := minor/100, minor%100
	digits := fmt.Sprint(whole)
	var grouped string
	if c == India && len(digits) > 3 {
		head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		parts = append([]string{head}, parts...)
		grouped = strings.Join(parts, ",") + "," + tail
	} else {
		for len(digits) > 3 {
			grouped = "," + digits[len(digits)-3:] + grouped
			digits = digits[:len(digits)-3]
		}
		grouped = digits + grouped
	}
	return fmt.Sprintf("%s%s %s.%02d", sign, c.Currency(), grouped, frac)
}
