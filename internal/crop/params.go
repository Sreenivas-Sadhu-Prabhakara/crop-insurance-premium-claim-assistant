package crop

import (
	"fmt"
	"math/big"
	"sort"
)

// This file is the ONE place a statutory or published figure lives. Each one
// carries the source it came from and the date that source was checked. The
// owner may override any of them under Rules & settings (a new scheme version
// is awaiting approval in India as this is written); an overridden figure is
// shown as "your figure" everywhere it is used.

// Basis says how far a figure can be trusted.
type Basis string

const (
	// Official: an official government publication says so.
	Official Basis = "official"
	// Reported: a news report quoting an official; may differ by region.
	Reported Basis = "reported"
)

// Param is one overridable published figure.
type Param struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	Default   string `json:"default"`
	Value     string `json:"value"` // effective: Default, or the owner's override
	Overrides bool   `json:"overridden"`
	Basis     Basis  `json:"basis"`
	Source    string `json:"source"`
	Checked   string `json:"checked"`   // date the source was checked
	Effective string `json:"effective"` // from when the figure applies
	Places    int    `json:"-"`
	Max       string `json:"-"`
}

const checkedOn = "2026-12-22"

const (
	srcPIBPremium   = "https://static.pib.gov.in/WriteReadData/specificdocs/documents/2026/aug/doc_9735_20260829_18493301.pdf"
	srcPIBNewCovers = "https://pib.gov.in/PressReleasePage.aspx?PRID=2191224"
	srcLokSabha72h  = "https://eparlib.nic.in/bitstream/123456789/977813/1/AU3866.pdf"
	srcDACover      = "https://www.da.gov.ph/pcic-gets-bigger-budget-to-shield-filipino-farmers/"
	srcSunStar      = "https://www.sunstar.com.ph/davao/only-1-in-4-farmers-enrolled-in-crop-insurance-amid-el-ni%C3%B1o"
)

// Parameter keys.
const (
	KeyCapKharifFood = "in.cap.kharif.food"
	KeyCapRabiFood   = "in.cap.rabi.food"
	KeyCapCommercial = "in.cap.commercial"
	KeyINLossHours   = "in.loss.hours"
	KeyPHCoverPerHa  = "ph.cover.perha"
	KeyPHFreeMinHa   = "ph.free.min.ha"
	KeyPHFreeMaxHa   = "ph.free.max.ha"
	KeyPHPaidRate    = "ph.paid.rate"
)

func defaultParams() []Param {
	return []Param{
		{Key: KeyCapKharifFood, Name: "PMFBY farmer share cap, kharif food and oilseed crops", Unit: "% of sum insured", Default: "2", Basis: Official, Source: srcPIBPremium, Effective: "Kharif 2016", Places: 4, Max: "100"},
		{Key: KeyCapRabiFood, Name: "PMFBY farmer share cap, rabi food and oilseed crops", Unit: "% of sum insured", Default: "1.5", Basis: Official, Source: srcPIBPremium, Effective: "Kharif 2016", Places: 4, Max: "100"},
		{Key: KeyCapCommercial, Name: "PMFBY farmer share cap, commercial and horticultural crops", Unit: "% of sum insured", Default: "5", Basis: Official, Source: srcPIBPremium, Effective: "Kharif 2016", Places: 4, Max: "100"},
		{Key: KeyINLossHours, Name: "PMFBY time to report a localised or post-harvest loss", Unit: "hours from the loss", Default: "72", Basis: Official, Source: srcLokSabha72h + " ; " + srcPIBNewCovers, Effective: "2018 (was 48 hours)", Places: 0, Max: "720"},
		{Key: KeyPHCoverPerHa, Name: "PCIC rice and corn cover", Unit: "PHP per hectare", Default: "25000", Basis: Official, Source: srcDACover, Effective: "2026", Places: 2, Max: "10000000"},
		{Key: KeyPHFreeMinHa, Name: "PCIC free cover, smallest farm (RSBSA-listed)", Unit: "hectares", Default: "0.25", Basis: Reported, Source: srcSunStar, Effective: "2026", Places: 4, Max: "1000"},
		{Key: KeyPHFreeMaxHa, Name: "PCIC free cover, largest area covered free (RSBSA-listed)", Unit: "hectares", Default: "3", Basis: Reported, Source: srcSunStar, Effective: "2026", Places: 4, Max: "1000"},
		{Key: KeyPHPaidRate, Name: "PCIC premium on area above the free band", Unit: "% of the amount insured", Default: "10", Basis: Reported, Source: srcSunStar, Effective: "2026", Places: 4, Max: "100"},
	}
}

// Params is the resolved set of figures in force for this register.
type Params struct{ list []Param }

// ResolveParams applies the owner's overrides on top of the published
// defaults. An override that is not a valid figure is an error, never a
// silent fallback to the default.
func ResolveParams(overrides map[string]string) (Params, error) {
	list := defaultParams()
	known := map[string]bool{}
	for i := range list {
		p := &list[i]
		p.Checked = checkedOn
		p.Value = p.Default
		known[p.Key] = true
		raw, ok := overrides[p.Key]
		if !ok || raw == "" || raw == p.Default {
			continue
		}
		if err := checkParam(*p, raw); err != nil {
			return Params{}, err
		}
		p.Value, p.Overrides = raw, true
	}
	var unknown []string
	for k := range overrides {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return Params{}, fmt.Errorf("unknown setting %q", unknown[0])
	}
	return Params{list: list}, nil
}

func checkParam(p Param, raw string) error {
	v, err := ParseDecimal(p.Name, raw, p.Places)
	if err != nil {
		return err
	}
	max, _ := new(big.Rat).SetString(p.Max)
	if v.Cmp(max) > 0 {
		return fmt.Errorf("%s %s is above %s %s", p.Name, raw, p.Max, p.Unit)
	}
	if v.Sign() == 0 && p.Key == KeyINLossHours {
		return fmt.Errorf("%s cannot be zero", p.Name)
	}
	return nil
}

// List is every figure, in a fixed order, for display.
func (ps Params) List() []Param { return append([]Param(nil), ps.list...) }

// Get returns the figure for key; it panics on a key not in defaultParams,
// which is a programming error caught by the tests.
func (ps Params) Get(key string) Param {
	for _, p := range ps.list {
		if p.Key == key {
			return p
		}
	}
	panic("crop: unknown parameter " + key)
}

// Rat is the effective value of key as an exact rational.
func (ps Params) Rat(key string) *big.Rat {
	r, ok := new(big.Rat).SetString(ps.Get(key).Value)
	if !ok {
		panic("crop: parameter " + key + " is not a number")
	}
	return r
}

// RuleRef is the rule a computed figure came from, printed beside it.
type RuleRef struct {
	Rule       string `json:"rule"`
	Value      string `json:"value"`
	Basis      Basis  `json:"basis"`
	Overridden bool   `json:"overridden"`
	Source     string `json:"source"`
}

// Ref is the citation for key, as it is in force.
func (ps Params) Ref(key string) RuleRef {
	p := ps.Get(key)
	return RuleRef{Rule: p.Name, Value: p.Value + " " + p.Unit, Basis: p.Basis, Overridden: p.Overrides, Source: p.Source}
}
