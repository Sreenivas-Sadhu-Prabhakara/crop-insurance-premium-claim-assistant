package crop

import (
	"strings"
	"testing"
)

func params(t *testing.T, over map[string]string) Params {
	t.Helper()
	ps, err := ResolveParams(over)
	if err != nil {
		t.Fatal(err)
	}
	return ps
}

func TestFormatMinorGroupsByCountry(t *testing.T) {
	cases := []struct {
		c    Country
		m    int64
		want string
	}{
		{India, 12345678, "INR 1,23,456.78"},
		{India, 99999, "INR 999.99"},
		{India, 100000, "INR 1,000.00"},
		{India, 1000000000, "INR 1,00,00,000.00"},
		{Philippines, 1234567890, "PHP 12,345,678.90"},
		{Philippines, 5, "PHP 0.05"},
	}
	for _, c := range cases {
		if got := FormatMinor(c.c, c.m); got != c.want {
			t.Errorf("FormatMinor(%s, %d) = %q, want %q", c.c, c.m, got, c.want)
		}
	}
}

func TestParseDecimalRefusesWhatItWouldHaveToGuess(t *testing.T) {
	for _, bad := range []string{"", "1,5", "25,000", "-3", "1e3", "1/2", "abc", "1.23456"} {
		if _, err := ParseDecimal("x", bad, 4); err == nil {
			t.Errorf("ParseDecimal(%q) accepted it", bad)
		}
	}
	if r, err := ParseDecimal("x", " 0.4047 ", 4); err != nil || RatString(r, 4) != "0.4047" {
		t.Errorf("ParseDecimal(0.4047) = %v, %v", r, err)
	}
}

// Hand calculation, case A: 2.5 acre = 1.0117141056 ha; 60,000 x that =
// 60,702.846336 -> Rs 60,702.85; notified 12.5% is above the 2% kharif cap,
// so the farmer pays 2%: 6,070,285 paise x 0.02 = 121,405.7 -> Rs 1,214.06;
// government pays 10.5%: 637,379.925 -> Rs 6,373.80.
func TestIndiaKharifCapWhenNotifiedRateIsHigher(t *testing.T) {
	got, err := Premium(PremiumInput{Country: India, Season: "kharif", Class: "food-oilseed", ScaleOfFinance: "60000", Area: "2.5", AreaUnit: "acre", NotifiedRatePct: "12.5"}, params(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got.SumInsured != 6070285 || got.FarmerShare != 121406 || got.Stamp != "ESTIMATE" || got.RateUsedPct != "2" {
		t.Fatalf("got SI %d share %d stamp %s rate %s", got.SumInsured, got.FarmerShare, got.Stamp, got.RateUsedPct)
	}
	if got.AreaHa != "1.01171411" || !strings.Contains(strings.Join(got.Steps, "\n"), "INR 6,373.80") {
		t.Fatalf("area %s, steps %v", got.AreaHa, got.Steps)
	}
}

func TestIndiaLowerNotifiedRateIsCharged(t *testing.T) {
	got, err := Premium(PremiumInput{Country: India, Season: "rabi", Class: "food-oilseed", ScaleOfFinance: "45000", Area: "2", AreaUnit: "ha", NotifiedRatePct: "1.2"}, params(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got.FarmerShare != 108000 || got.RateUsedPct != "1.2" || !strings.Contains(got.RateBasis, "below the cap") {
		t.Fatalf("share %d rate %s basis %q", got.FarmerShare, got.RateUsedPct, got.RateBasis)
	}
}

func TestIndiaCapsBySeasonAndClass(t *testing.T) {
	cases := []struct{ season, class, wantRate string }{
		{"kharif", "food-oilseed", "2"},
		{"rabi", "food-oilseed", "1.5"},
		{"kharif", "commercial-horticultural", "5"},
		{"rabi", "commercial-horticultural", "5"},
	}
	for _, c := range cases {
		got, err := Premium(PremiumInput{Country: India, Season: c.season, Class: c.class, ScaleOfFinance: "100000", Area: "1", AreaUnit: "ha", NotifiedRatePct: "30"}, params(t, nil))
		if err != nil || got.RateUsedPct != c.wantRate {
			t.Errorf("%s/%s: rate %s err %v", c.season, c.class, got.RateUsedPct, err)
		}
	}
	if _, err := Premium(PremiumInput{Country: India, Season: "zaid", Class: "food-oilseed", ScaleOfFinance: "1", Area: "1", AreaUnit: "ha"}, params(t, nil)); err == nil {
		t.Error("a season the tool has no cap for was accepted")
	}
}

func TestIndiaWithoutNotifiedRateIsOnlyAnUpperBound(t *testing.T) {
	got, err := Premium(PremiumInput{Country: India, Season: "kharif", Class: "food-oilseed", ScaleOfFinance: "50000", Area: "1", AreaUnit: "ha"}, params(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got.Stamp != "UPPER BOUND" || !strings.Contains(got.RateBasis, "not your premium") || got.FarmerShare != 100000 {
		t.Fatalf("stamp %q basis %q share %d", got.Stamp, got.RateBasis, got.FarmerShare)
	}
}

func TestIndiaHalfPaisaRoundsUp(t *testing.T) {
	// 10,025 paise x 2% = 200.5 paise -> 201
	got, err := Premium(PremiumInput{Country: India, Season: "kharif", Class: "food-oilseed", ScaleOfFinance: "100.25", Area: "1", AreaUnit: "ha", NotifiedRatePct: "3"}, params(t, nil))
	if err != nil || got.FarmerShare != 201 {
		t.Fatalf("share %d err %v", got.FarmerShare, err)
	}
}

func TestIndiaTinyShareIsFlaggedNotPassedOffAsNone(t *testing.T) {
	got, err := Premium(PremiumInput{Country: India, Season: "rabi", Class: "food-oilseed", ScaleOfFinance: "0.1", Area: "0.0001", AreaUnit: "ha", NotifiedRatePct: "1"}, params(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got.FarmerShare != 0 || !strings.Contains(strings.Join(got.Warnings, " "), "rounds to nothing") {
		t.Fatalf("share %d warnings %v", got.FarmerShare, got.Warnings)
	}
}

func TestIndiaOverriddenCapIsUsedAndFlagged(t *testing.T) {
	got, err := Premium(PremiumInput{Country: India, Season: "kharif", Class: "food-oilseed", ScaleOfFinance: "10000", Area: "1", AreaUnit: "ha", NotifiedRatePct: "10"}, params(t, map[string]string{KeyCapKharifFood: "2.5"}))
	if err != nil {
		t.Fatal(err)
	}
	if got.FarmerShare != 25000 || !got.Rules[0].Overridden {
		t.Fatalf("share %d rules %+v", got.FarmerShare, got.Rules)
	}
}

// Hand calculation, case B: 4.5 ha rice, RSBSA-listed: 3 ha free, 1.5 ha paid
// at 10% of PHP 25,000 = PHP 3,750.00; insured 112,500.
func TestPhilippinesFreeBandAndPaidExcess(t *testing.T) {
	ps := params(t, nil)
	cases := []struct {
		area string
		want int64
	}{{"0.25", 0}, {"2", 0}, {"3", 0}, {"4.5", 375000}, {"3.0001", 25}}
	for _, c := range cases {
		got, err := Premium(PremiumInput{Country: Philippines, Crop: "rice", RSBSA: "yes", Area: c.area, AreaUnit: "ha"}, ps)
		if err != nil || !got.Computed || got.FarmerShare != c.want || got.Stamp != "ESTIMATE" {
			t.Errorf("%s ha: share %d computed %v stamp %s err %v", c.area, got.FarmerShare, got.Computed, got.Stamp, err)
		}
	}
	got, _ := Premium(PremiumInput{Country: Philippines, Crop: "corn", RSBSA: "yes", Area: "4.5", AreaUnit: "ha"}, ps)
	if got.SumInsured != 11250000 {
		t.Errorf("insured %d", got.SumInsured)
	}
}

func TestPhilippinesNoFigureOutsideTheData(t *testing.T) {
	ps := params(t, nil)
	for _, in := range []PremiumInput{
		{Country: Philippines, Crop: "rice", RSBSA: "no", Area: "1", AreaUnit: "ha"},
		{Country: Philippines, Crop: "rice", RSBSA: "unknown", Area: "1", AreaUnit: "ha"},
		{Country: Philippines, Crop: "rice", RSBSA: "yes", Area: "0.2", AreaUnit: "ha"},
	} {
		got, err := Premium(in, ps)
		if err != nil || got.Computed || got.FarmerShare != 0 || got.Stamp != "NOT COMPUTED" || got.Reason == "" {
			t.Errorf("%+v: computed %v stamp %s reason %q", in, got.Computed, got.Stamp, got.Reason)
		}
	}
	if _, err := Premium(PremiumInput{Country: Philippines, Crop: "banana", RSBSA: "yes", Area: "1", AreaUnit: "ha"}, ps); err == nil {
		t.Error("a crop with no figures was accepted")
	}
}

func TestParamsRefuseBadOverrides(t *testing.T) {
	for _, over := range []map[string]string{
		{KeyCapKharifFood: "abc"},
		{KeyCapKharifFood: "120"},
		{KeyINLossHours: "0"},
		{KeyINLossHours: "7.5"},
		{"no.such.key": "1"},
	} {
		if _, err := ResolveParams(over); err == nil {
			t.Errorf("ResolveParams(%v) accepted it", over)
		}
	}
	for _, p := range params(t, nil).List() {
		if p.Source == "" || p.Checked == "" || p.Basis == "" {
			t.Errorf("%s has no source, check date or basis", p.Key)
		}
	}
}

// Review: a pasted phone or ID number used to overflow the int64 paise and
// print a negative area with a made-up premium, and no error.
func TestAbsurdSizesAreRefusedNotWrappedAround(t *testing.T) {
	ps := params(t, nil)
	for name, in := range map[string]PremiumInput{
		"area":          {Country: India, Season: "rabi", Class: "food-oilseed", ScaleOfFinance: "48000", Area: "123456789012", AreaUnit: "ha"},
		"both huge":     {Country: India, Season: "rabi", Class: "food-oilseed", ScaleOfFinance: "99999999999999999", Area: "999999999999999999", AreaUnit: "ha"},
		"PH cover":      {Country: Philippines, Crop: "rice", RSBSA: "yes", Area: "4", AreaUnit: "ha", CoverPerHa: "99999999999999999999"},
		"PH cover zero": {Country: Philippines, Crop: "rice", RSBSA: "yes", Area: "4", AreaUnit: "ha", CoverPerHa: "0"},
	} {
		if got, err := Premium(in, ps); err == nil {
			t.Errorf("%s: accepted, area %s share %s", name, got.AreaHa, got.FarmerShareText)
		}
	}
	// the ceiling itself still works: 100,000 ha x 1 crore per ha, 1.5%
	got, err := Premium(PremiumInput{Country: India, Season: "rabi", Class: "food-oilseed", ScaleOfFinance: "10000000", Area: "100000", AreaUnit: "ha"}, ps)
	if err != nil || got.FarmerShareText != "INR 15,00,00,00,000.00" {
		t.Fatalf("at the ceiling: %v %s", err, got.FarmerShareText)
	}
}

// Review: a notified rate equal to the cap was described as "higher".
func TestNotifiedRateEqualToTheCapIsNotCalledHigher(t *testing.T) {
	got, err := Premium(PremiumInput{Country: India, Season: "rabi", Class: "food-oilseed", ScaleOfFinance: "48000", Area: "1", AreaUnit: "ha", NotifiedRatePct: "1.5"}, params(t, nil))
	if err != nil || got.FarmerShare != 72000 || strings.Contains(got.RateBasis, "higher") {
		t.Fatalf("%v share %d basis %q", err, got.FarmerShare, got.RateBasis)
	}
}
