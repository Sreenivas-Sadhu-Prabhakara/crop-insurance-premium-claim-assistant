package crop

import (
	"fmt"
	"math/big"
	"strings"
)

// Sanity ceilings on what one policy can be, so a pasted phone number cannot
// overflow the int64 minor units and print a negative area or premium.
const (
	maxArea  = 100000   // hectares or acres on one policy
	maxPerHa = 10000000 // rupees or pesos insured per hectare
)

func perHa(field, raw string) (*big.Rat, error) {
	r, err := ParseDecimal(field, raw, 2)
	if err != nil {
		return nil, err
	}
	if r.Sign() == 0 {
		return nil, fmt.Errorf("%s is zero", strings.ToLower(field))
	}
	if r.Cmp(big.NewRat(maxPerHa, 1)) > 0 {
		return nil, fmt.Errorf("%s %s per hectare is more than %d: check what you typed", strings.ToLower(field), strings.TrimSpace(raw), maxPerHa)
	}
	return r, nil
}

// acreInHa is the exact international acre in hectares.
var acreInHa = big.NewRat(40468564224, 100000000000)

// PremiumInput is what the premium form sends. Every figure is the text the
// user typed, so it is parsed exactly here and nowhere else.
type PremiumInput struct {
	Country  Country `json:"country"`
	Area     string  `json:"area"`
	AreaUnit string  `json:"areaUnit"` // "ha" or "acre"

	// India
	Season          string `json:"season"`          // "kharif" or "rabi"
	Class           string `json:"class"`           // "food-oilseed" or "commercial-horticultural"
	ScaleOfFinance  string `json:"scaleOfFinance"`  // rupees per hectare, as notified for the district and crop
	NotifiedRatePct string `json:"notifiedRatePct"` // the actuarial / bid premium rate for the district and crop; may be blank

	// Philippines
	Crop       string `json:"crop"`       // "rice" or "corn"
	RSBSA      string `json:"rsbsa"`      // "yes", "no" or "unknown"
	CoverPerHa string `json:"coverPerHa"` // blank = the published cover
}

// PremiumResult is the answer, with every step that produced it.
type PremiumResult struct {
	Country Country `json:"country"`
	// Computed is false when this tool has no rule for the case; then there is
	// no premium figure at all, only Reason.
	Computed        bool      `json:"computed"`
	Reason          string    `json:"reason,omitempty"`
	Stamp           string    `json:"stamp"` // "ESTIMATE", "UPPER BOUND" or "NOT COMPUTED"
	AreaHa          string    `json:"areaHa"`
	SumInsured      int64     `json:"sumInsuredMinor"`
	FarmerShare     int64     `json:"farmerShareMinor"`
	FarmerShareText string    `json:"farmerShareText"`
	SumInsuredText  string    `json:"sumInsuredText"`
	RateUsedPct     string    `json:"rateUsedPct,omitempty"`
	RateBasis       string    `json:"rateBasis,omitempty"`
	Steps           []string  `json:"steps"`
	Warnings        []string  `json:"warnings"`
	Rules           []RuleRef `json:"rules"`
}

func areaInHa(raw, unit string) (*big.Rat, error) {
	a, err := ParseDecimal("Area", raw, 4)
	if err != nil {
		return nil, err
	}
	if a.Sign() == 0 {
		return nil, fmt.Errorf("area is zero")
	}
	if a.Cmp(big.NewRat(maxArea, 1)) > 0 {
		return nil, fmt.Errorf("area %s is more than %d: check what you typed", strings.TrimSpace(raw), maxArea)
	}
	switch unit {
	case "ha":
		return a, nil
	case "acre":
		return new(big.Rat).Mul(a, acreInHa), nil
	}
	return nil, fmt.Errorf("area unit %q is not \"ha\" or \"acre\"", unit)
}

// Premium works out the farmer's share for one crop on one piece of land.
func Premium(in PremiumInput, ps Params) (PremiumResult, error) {
	switch in.Country {
	case India:
		return premiumIndia(in, ps)
	case Philippines:
		return premiumPhilippines(in, ps)
	}
	return PremiumResult{}, fmt.Errorf("country %q is not IN or PH", in.Country)
}

// capKey picks the PMFBY cap. Commercial and horticultural crops carry one cap
// in either season; food and oilseed crops depend on the season.
func capKey(season, class string) (string, error) {
	switch class {
	case "commercial-horticultural":
		if season != "kharif" && season != "rabi" {
			return "", fmt.Errorf("season %q is not kharif or rabi", season)
		}
		return KeyCapCommercial, nil
	case "food-oilseed":
		switch season {
		case "kharif":
			return KeyCapKharifFood, nil
		case "rabi":
			return KeyCapRabiFood, nil
		}
		return "", fmt.Errorf("season %q is not kharif or rabi", season)
	}
	return "", fmt.Errorf("crop class %q is not food-oilseed or commercial-horticultural", class)
}

func premiumIndia(in PremiumInput, ps Params) (PremiumResult, error) {
	out := PremiumResult{Country: India, Steps: []string{}, Warnings: []string{}}
	key, err := capKey(in.Season, in.Class)
	if err != nil {
		return out, err
	}
	area, err := areaInHa(in.Area, in.AreaUnit)
	if err != nil {
		return out, err
	}
	sof, err := perHa("Scale of finance", in.ScaleOfFinance)
	if err != nil {
		return out, err
	}
	capPct := ps.Rat(key)
	out.Rules = []RuleRef{ps.Ref(key)}
	out.AreaHa = areaText(area)
	if in.AreaUnit == "acre" {
		out.Steps = append(out.Steps, fmt.Sprintf("Area: %s acre x 0.40468564224 = %s ha (shown to 8 places; worked exactly)", strings.TrimSpace(in.Area), out.AreaHa))
	}
	out.SumInsured = ToMinor(new(big.Rat).Mul(sof, area))
	out.SumInsuredText = FormatMinor(India, out.SumInsured)
	out.Steps = append(out.Steps, fmt.Sprintf("Sum insured: %s per ha x %s ha = %s (rounded to the paisa)", FormatMinor(India, ToMinor(sof)), out.AreaHa, out.SumInsuredText))

	rate := capPct
	if strings.TrimSpace(in.NotifiedRatePct) == "" {
		out.Stamp = "UPPER BOUND"
		out.RateBasis = "cap only: no notified premium rate entered, so this is the most you can be charged, not your premium"
		out.Warnings = append(out.Warnings, "Enter the premium rate notified for your district and crop to see your actual share. If that rate is below the cap you pay the lower rate.")
	} else {
		notified, err := ParseDecimal("Notified premium rate", in.NotifiedRatePct, 4)
		if err != nil {
			return out, err
		}
		if notified.Cmp(big.NewRat(100, 1)) > 0 {
			return out, fmt.Errorf("notified premium rate %s%% is above 100%%", in.NotifiedRatePct)
		}
		out.Stamp = "ESTIMATE"
		if notified.Cmp(capPct) < 0 {
			rate = notified
			out.RateBasis = "your notified rate, because it is below the cap"
		} else if notified.Cmp(capPct) == 0 {
			out.RateBasis = "the cap, which is also your notified rate; the government pays nothing on top"
		} else {
			out.RateBasis = "the cap; the notified rate is higher and the rest is the government's share"
			gov := RoundHalfUp(new(big.Rat).Mul(new(big.Rat).SetInt64(out.SumInsured), pct(new(big.Rat).Sub(notified, capPct))))
			out.Steps = append(out.Steps, fmt.Sprintf("Government share (Centre and State together): (%s%% - %s%%) x sum insured = %s", trimZeros(RatString(notified, 4)), trimZeros(RatString(capPct, 4)), FormatMinor(India, gov)))
		}
	}
	out.RateUsedPct = trimZeros(RatString(rate, 4))
	// premium in paise = sum insured in paise x rate / 100
	out.FarmerShare = RoundHalfUp(new(big.Rat).Mul(new(big.Rat).SetInt64(out.SumInsured), pct(rate)))
	out.FarmerShareText = FormatMinor(India, out.FarmerShare)
	out.Steps = append(out.Steps, fmt.Sprintf("Farmer share: %s x %s%% = %s (rounded half up to the paisa)", out.SumInsuredText, out.RateUsedPct, out.FarmerShareText))
	if out.FarmerShare == 0 {
		out.Warnings = append(out.Warnings, "The share rounds to nothing at this size: check the area and the scale of finance you typed.")
	}
	out.Warnings = append(out.Warnings, "Some States pay part or all of the farmer share themselves, and a bank may round to the rupee. Check the receipt.")
	out.Computed = true
	return out, nil
}

func premiumPhilippines(in PremiumInput, ps Params) (PremiumResult, error) {
	out := PremiumResult{Country: Philippines, Stamp: "ESTIMATE", Steps: []string{}, Warnings: []string{}}
	if in.Crop != "rice" && in.Crop != "corn" {
		return out, fmt.Errorf("crop %q: this tool has figures for rice and corn only", in.Crop)
	}
	switch in.RSBSA {
	case "yes", "no", "unknown":
	default:
		return out, fmt.Errorf("RSBSA listing %q is not yes, no or unknown", in.RSBSA)
	}
	area, err := areaInHa(in.Area, in.AreaUnit)
	if err != nil {
		return out, err
	}
	out.AreaHa = areaText(area)
	cover := ps.Rat(KeyPHCoverPerHa)
	coverRef := ps.Ref(KeyPHCoverPerHa)
	if strings.TrimSpace(in.CoverPerHa) != "" {
		if cover, err = perHa("Cover", in.CoverPerHa); err != nil {
			return out, err
		}
		coverRef.Value, coverRef.Overridden = trimZeros(RatString(cover, 2))+" PHP per hectare (typed for this case)", true
	}
	min, max, rate := ps.Rat(KeyPHFreeMinHa), ps.Rat(KeyPHFreeMaxHa), ps.Rat(KeyPHPaidRate)
	out.Rules = []RuleRef{coverRef, ps.Ref(KeyPHFreeMinHa), ps.Ref(KeyPHFreeMaxHa), ps.Ref(KeyPHPaidRate)}
	out.SumInsured = ToMinor(new(big.Rat).Mul(cover, area))
	out.SumInsuredText = FormatMinor(Philippines, out.SumInsured)
	out.Steps = append(out.Steps, fmt.Sprintf("Amount insured: %s per ha x %s ha = %s", FormatMinor(Philippines, ToMinor(cover)), out.AreaHa, out.SumInsuredText))
	out.Warnings = append(out.Warnings, "Estimate only: the free band and the 10% rate come from a news report quoting a PCIC officer and may differ by region. Confirm with your PCIC office.")

	if in.RSBSA != "yes" {
		out.Computed, out.Stamp = false, "NOT COMPUTED"
		out.Reason = "The free cover in this tool's data is for farmers listed in the RSBSA registry. This tool has no premium figure for a farmer who is not listed, or whose listing is not confirmed: ask PCIC, and check the listing first."
		return out, nil
	}
	if area.Cmp(min) < 0 {
		out.Computed, out.Stamp = false, "NOT COMPUTED"
		out.Reason = fmt.Sprintf("%s ha is below the %s ha smallest farm in this tool's data for free cover. This tool has no premium figure for it: ask PCIC.", out.AreaHa, trimZeros(RatString(min, 4)))
		return out, nil
	}
	paidArea := new(big.Rat)
	if area.Cmp(max) > 0 {
		paidArea.Sub(area, max)
	}
	freeArea := new(big.Rat).Sub(area, paidArea)
	out.Steps = append(out.Steps, fmt.Sprintf("Free cover (RSBSA-listed): %s ha of the %s ha, up to %s ha", areaText(freeArea), out.AreaHa, trimZeros(RatString(max, 4))))
	out.FarmerShare = ToMinor(new(big.Rat).Mul(new(big.Rat).Mul(paidArea, cover), pct(rate)))
	out.RateUsedPct = trimZeros(RatString(rate, 4))
	out.RateBasis = "on the area above the free band only"
	out.FarmerShareText = FormatMinor(Philippines, out.FarmerShare)
	if paidArea.Sign() == 0 {
		out.Steps = append(out.Steps, "Farmer pays: nothing, the whole area is inside the free band")
	} else {
		out.Steps = append(out.Steps, fmt.Sprintf("Farmer pays: %s ha x %s per ha x %s%% = %s (rounded half up to the centavo)", areaText(paidArea), FormatMinor(Philippines, ToMinor(cover)), out.RateUsedPct, out.FarmerShareText))
	}
	out.Computed = true
	return out, nil
}

// areaText prints hectares to at most 8 places, trailing zeros dropped.
func areaText(r *big.Rat) string { return trimZeros(RatString(r, 8)) }

// pct turns a percentage into a fraction: 2 -> 2/100.
func pct(r *big.Rat) *big.Rat { return new(big.Rat).Quo(r, big.NewRat(100, 1)) }

// trimZeros drops trailing decimal zeros: "1.5000" -> "1.5", "2.0000" -> "2".
func trimZeros(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}
