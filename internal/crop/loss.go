package crop

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// A loss record is append-only. A saved loss is never edited or deleted; a
// mistake is put right by a new loss that names the one it supersedes, and
// both stay visible. "Reported" is never inferred: this tool sends nothing, so
// a loss counts as reported only when the owner records that they reported it,
// with the time they say they did and the time they recorded it kept apart.

var (
	ist = time.FixedZone("IST", 5*3600+1800)
	pht = time.FixedZone("PHT", 8*3600)
)

// Zone is the clock a country's losses and deadlines are read on.
func Zone(c Country) *time.Location {
	if c == Philippines {
		return pht
	}
	return ist
}

// DayIn is the calendar date at now in country c, as midnight UTC so dates
// subtract to whole days.
func DayIn(c Country, now time.Time) time.Time {
	y, m, d := now.In(Zone(c)).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

const localLayout = "2006-01-02T15:04"

// ParseLocal reads the value of an <input type=datetime-local> on country c's clock.
func ParseLocal(c Country, field, raw string) (time.Time, error) {
	t, err := time.ParseInLocation(localLayout, strings.TrimSpace(raw), Zone(c))
	if err != nil {
		return time.Time{}, fmt.Errorf("%s %q is not a date and time (YYYY-MM-DDTHH:MM)", field, raw)
	}
	return t, nil
}

// FormatLocal prints t on country c's clock with the zone named.
func FormatLocal(c Country, t time.Time) string {
	return t.In(Zone(c)).Format("Mon 2 Jan 2006, 15:04 MST")
}

// Cause is a kind of loss and the reporting rule that goes with it.
type Cause struct {
	Key     string  `json:"key"`
	Country Country `json:"country"`
	Label   string  `json:"label"`
	// Timed: the country's loss-report window (in.loss.hours) applies.
	Timed bool `json:"timed"`
	// NeedsNotified: a cover that applies only where the State has notified it.
	NeedsNotified bool `json:"needsNotified"`
	// App: report on the Crop Insurance App with geotagged photographs.
	App  bool   `json:"app"`
	Note string `json:"note"`
}

// Causes is every loss cause the form offers.
func Causes() []Cause {
	return []Cause{
		{Key: "in-hailstorm", Country: India, Label: "Hailstorm", Timed: true},
		{Key: "in-landslide", Country: India, Label: "Landslide", Timed: true},
		{Key: "in-inundation", Country: India, Label: "Inundation or flooding (crop other than paddy)", Timed: true},
		{Key: "in-inundation-paddy", Country: India, Label: "Inundation or flooding of paddy", Timed: true, NeedsNotified: true, App: true,
			Note: "Restored as a localised-calamity cover from Kharif 2026, only where your State has notified it (PIB, PRID 2191224)."},
		{Key: "in-cloudburst", Country: India, Label: "Cloudburst", Timed: true},
		{Key: "in-fire", Country: India, Label: "Natural fire (for example from lightning)", Timed: true},
		{Key: "in-post-harvest", Country: India, Label: "Post-harvest: cyclone or unseasonal rain while the cut crop dries in the field", Timed: true,
			Note: "Covered only for a short time after harvest while the crop lies cut and spread in the field. Insurers' material says 14 days: check current rules."},
		{Key: "in-wild-animal", Country: India, Label: "Wild animal attack (add-on cover)", Timed: true, NeedsNotified: true, App: true,
			Note: "An add-on cover from Kharif 2026, only where your State has notified it. Report on the Crop Insurance App with geotagged photographs (PIB, PRID 2191224)."},
		{Key: "in-other", Country: India, Label: "Something else", Timed: false,
			Note: "This tool has no reporting rule for this cause. Do not wait: ask your insurer or bank today what to do and by when."},
		{Key: "ph-typhoon", Country: Philippines, Label: "Typhoon or strong wind"},
		{Key: "ph-flood", Country: Philippines, Label: "Flood"},
		{Key: "ph-drought", Country: Philippines, Label: "Drought"},
		{Key: "ph-pest", Country: Philippines, Label: "Pest or disease"},
		{Key: "ph-other", Country: Philippines, Label: "Something else"},
	}
}

// CauseByKey finds a cause, or nil.
func CauseByKey(key string) *Cause {
	for _, c := range Causes() {
		if c.Key == key {
			return &c
		}
	}
	return nil
}

// LossInput is what the loss form sends.
type LossInput struct {
	Country       Country `json:"country"`
	Farmer        string  `json:"farmer"`
	PolicyRef     string  `json:"policyRef"`
	Insurer       string  `json:"insurer"` // the insurer, bank or office being told
	Crop          string  `json:"crop"`
	Season        string  `json:"season"`
	Region        string  `json:"region"`
	PlotRef       string  `json:"plotRef"` // survey / khasra / lot number
	AreaAffected  string  `json:"areaAffected"`
	Cause         string  `json:"cause"`
	StateNotified bool    `json:"stateNotified"`
	OccurredAt    string  `json:"occurredAt"` // datetime-local on the country's clock
	Description   string  `json:"description"`
	// GivenDeadline is a reporting deadline the insurer or PCIC told the owner,
	// datetime-local. It is the only deadline this tool prints for the
	// Philippines or for a cause it has no rule for.
	GivenDeadline string `json:"givenDeadline"`
	GivenBy       string `json:"givenBy"`
	Supersedes    string `json:"supersedes"`
}

// Loss is a saved, unchangeable loss record.
type Loss struct {
	LossInput
	ID         string    `json:"id"`
	RecordedAt time.Time `json:"recordedAt"`
	// The reporting window in force when the loss was first recorded. A
	// correction inherits it, so changing the setting later cannot make a past
	// late report read as on time.
	WindowHours int    `json:"windowHours"`
	WindowBasis string `json:"windowBasis"`
}

// Event is something the owner says happened to a loss. Only "reported"
// exists: the owner told the insurer, bank, office or app.
type Event struct {
	ID         string    `json:"id"`
	LossID     string    `json:"lossId"`
	Kind       string    `json:"kind"`
	At         string    `json:"at"` // datetime-local, as the owner asserts
	Channel    string    `json:"channel"`
	Reference  string    `json:"reference"` // docket / complaint number
	Note       string    `json:"note"`
	Supersedes string    `json:"supersedes"`
	RecordedAt time.Time `json:"recordedAt"`
}

// Channels a report can go through.
var Channels = []string{"Crop Insurance App", "Insurer helpline or office", "Bank branch", "Agriculture office", "PCIC office", "Other"}

func clean(s *string) { *s = strings.TrimSpace(*s) }

// NewLoss validates in and makes the loss record, at the moment now. existing
// is every loss already saved.
func NewLoss(in LossInput, ps Params, now time.Time, existing []Loss, id string) (Loss, error) {
	for _, p := range []*string{&in.Farmer, &in.PolicyRef, &in.Insurer, &in.Crop, &in.Season, &in.Region, &in.PlotRef, &in.AreaAffected, &in.Cause, &in.OccurredAt, &in.Description, &in.GivenDeadline, &in.GivenBy, &in.Supersedes} {
		clean(p)
	}
	if !in.Country.Valid() {
		return Loss{}, fmt.Errorf("country %q is not IN or PH", in.Country)
	}
	cause := CauseByKey(in.Cause)
	if cause == nil || cause.Country != in.Country {
		return Loss{}, fmt.Errorf("cause %q is not one of this country's causes", in.Cause)
	}
	if in.Farmer == "" || in.Crop == "" {
		return Loss{}, fmt.Errorf("farmer and crop are needed")
	}
	if in.AreaAffected != "" {
		if _, err := ParseDecimal("Area affected", in.AreaAffected, 4); err != nil {
			return Loss{}, err
		}
	}
	occurred, err := ParseLocal(in.Country, "When the loss happened", in.OccurredAt)
	if err != nil {
		return Loss{}, err
	}
	if occurred.After(now.Add(5 * time.Minute)) {
		return Loss{}, fmt.Errorf("the loss time %s is in the future", FormatLocal(in.Country, occurred))
	}
	if in.GivenDeadline != "" {
		given, err := ParseLocal(in.Country, "Deadline you were given", in.GivenDeadline)
		if err != nil {
			return Loss{}, err
		}
		if !given.After(occurred) {
			return Loss{}, fmt.Errorf("the deadline you were given is not after the loss")
		}
		if in.GivenBy == "" {
			return Loss{}, fmt.Errorf("say who gave you the deadline")
		}
	}
	loss := Loss{LossInput: in, ID: id, RecordedAt: now.UTC()}
	if cause.Timed {
		p := ps.Get(KeyINLossHours)
		fmt.Sscan(p.Value, &loss.WindowHours)
		loss.WindowBasis = p.Name + " (" + p.Value + " " + p.Unit + ")"
		if p.Overrides {
			loss.WindowBasis += ", your figure"
		}
	}
	if in.Supersedes != "" {
		var old *Loss
		for i := range existing {
			if existing[i].ID == in.Supersedes {
				old = &existing[i]
			}
			if existing[i].Supersedes == in.Supersedes && in.Supersedes != "" {
				return Loss{}, fmt.Errorf("that loss has already been corrected by %s: correct the latest one", existing[i].ID)
			}
		}
		if old == nil {
			return Loss{}, fmt.Errorf("there is no loss %q to correct", in.Supersedes)
		}
		if old.Country != in.Country {
			return Loss{}, fmt.Errorf("a correction cannot change the country")
		}
		root := Root(existing, old.ID)
		loss.WindowHours, loss.WindowBasis = root.WindowHours, root.WindowBasis
		if !cause.Timed {
			loss.WindowHours, loss.WindowBasis = 0, ""
		} else if loss.WindowHours == 0 {
			// the original cause had no window; take today's figure
			p := ps.Get(KeyINLossHours)
			fmt.Sscan(p.Value, &loss.WindowHours)
			loss.WindowBasis = p.Name + " (" + p.Value + " " + p.Unit + ")"
		}
	}
	return loss, nil
}

// Root follows Supersedes back to the first record of a loss.
func Root(losses []Loss, id string) Loss {
	byID := map[string]Loss{}
	for _, l := range losses {
		byID[l.ID] = l
	}
	cur := byID[id]
	for seen := 0; cur.Supersedes != "" && seen < len(losses); seen++ {
		prev, ok := byID[cur.Supersedes]
		if !ok {
			break
		}
		cur = prev
	}
	return cur
}

// Chain is every record of the same loss, root first.
func Chain(losses []Loss, id string) []Loss {
	root := Root(losses, id)
	out := []Loss{root}
	for {
		next := false
		for _, l := range losses {
			if l.Supersedes == out[len(out)-1].ID {
				out = append(out, l)
				next = true
				break
			}
		}
		if !next || len(out) > len(losses) {
			return out
		}
	}
}

// SupersededBy returns the id that corrects loss id, or "".
func SupersededBy(losses []Loss, id string) string {
	for _, l := range losses {
		if l.Supersedes == id {
			return l.ID
		}
	}
	return ""
}

// NewEvent validates a "reported" entry against the loss's whole chain.
func NewEvent(ev Event, losses []Loss, events []Event, now time.Time, id string) (Event, error) {
	for _, p := range []*string{&ev.LossID, &ev.At, &ev.Channel, &ev.Reference, &ev.Note, &ev.Supersedes} {
		clean(p)
	}
	ev.Kind = "reported"
	var loss *Loss
	for i := range losses {
		if losses[i].ID == ev.LossID {
			loss = &losses[i]
		}
	}
	if loss == nil {
		return Event{}, fmt.Errorf("there is no loss %q", ev.LossID)
	}
	known := false
	for _, c := range Channels {
		known = known || c == ev.Channel
	}
	if ev.Channel == "" {
		return Event{}, fmt.Errorf("choose how you reported it")
	}
	if !known {
		return Event{}, fmt.Errorf("channel %q is not one of the listed channels", ev.Channel)
	}
	chain := Chain(losses, loss.ID)
	current := chain[len(chain)-1]
	at, err := ParseLocal(loss.Country, "When you reported it", ev.At)
	if err != nil {
		return Event{}, err
	}
	occurred, _ := ParseLocal(current.Country, "", current.OccurredAt)
	if at.Before(occurred) {
		return Event{}, fmt.Errorf("the report time is before the loss happened (%s)", FormatLocal(loss.Country, occurred))
	}
	if at.After(now.Add(5 * time.Minute)) {
		return Event{}, fmt.Errorf("the report time %s is in the future", FormatLocal(loss.Country, at))
	}
	if ev.Supersedes != "" {
		inChain := map[string]bool{}
		for _, l := range chain {
			inChain[l.ID] = true
		}
		found := false
		for _, e := range events {
			if e.ID == ev.Supersedes && inChain[e.LossID] {
				found = true
			}
			if e.Supersedes == ev.Supersedes {
				return Event{}, fmt.Errorf("that report entry has already been corrected")
			}
		}
		if !found {
			return Event{}, fmt.Errorf("there is no report entry %q on this loss to correct", ev.Supersedes)
		}
	}
	ev.ID, ev.RecordedAt = id, now.UTC()
	return ev, nil
}

// Status of a loss's reporting window.
const (
	WOpen       = "open"        // window running, not reported yet
	WPassed     = "passed"      // window over, not reported
	WOnTime     = "on-time"     // reported inside the window
	WLate       = "late"        // reported after the window
	WNoDeadline = "no-deadline" // this tool has no deadline for it
	WReported   = "reported"    // reported; no deadline to judge it against
)

// LossView is a loss with everything worked out for display.
type LossView struct {
	Loss
	CauseLabel   string   `json:"causeLabel"`
	Superseded   string   `json:"supersededBy"`
	Window       string   `json:"window"`
	Deadline     string   `json:"deadline"` // formatted, "" when none
	DeadlineFrom string   `json:"deadlineFrom"`
	Message      string   `json:"message"`
	MinutesLeft  *int64   `json:"minutesLeft"`
	Reports      []Event  `json:"reports"` // effective reports across the chain, earliest first
	Corrected    []Event  `json:"corrected"`
	Warnings     []string `json:"warnings"`
	OccurredText string   `json:"occurredText"`
	RecordedText string   `json:"recordedText"`
}

// View works out a loss's state at now. Reports are taken from the whole
// chain and judged by the time the owner says they reported, so a report
// recorded late, or a correction entered out of order, gives the same answer.
func View(l Loss, losses []Loss, events []Event, now time.Time) LossView {
	v := LossView{Loss: l, Superseded: SupersededBy(losses, l.ID), Reports: []Event{}, Corrected: []Event{}, Warnings: []string{}}
	if c := CauseByKey(l.Cause); c != nil {
		v.CauseLabel = c.Label
		if c.NeedsNotified && !l.StateNotified {
			v.Warnings = append(v.Warnings, "This cover applies only where your State has notified it, and you have not confirmed that it has. Check before you count on a claim.")
		}
		if c.App {
			v.Warnings = append(v.Warnings, "Report this on the Crop Insurance App with geotagged photographs.")
		}
		if c.Note != "" {
			v.Warnings = append(v.Warnings, c.Note)
		}
	}
	occurred, _ := ParseLocal(l.Country, "", l.OccurredAt)
	v.OccurredText = FormatLocal(l.Country, occurred)
	v.RecordedText = FormatLocal(l.Country, l.RecordedAt)

	inChain := map[string]bool{}
	for _, c := range Chain(losses, l.ID) {
		inChain[c.ID] = true
	}
	corrected := map[string]bool{}
	for _, e := range events {
		if inChain[e.LossID] && e.Supersedes != "" {
			corrected[e.Supersedes] = true
		}
	}
	for _, e := range events {
		if !inChain[e.LossID] {
			continue
		}
		if corrected[e.ID] {
			v.Corrected = append(v.Corrected, e)
		} else {
			v.Reports = append(v.Reports, e)
		}
	}
	at := func(e Event) time.Time { t, _ := ParseLocal(l.Country, "", e.At); return t }
	sort.SliceStable(v.Reports, func(i, j int) bool { return at(v.Reports[i]).Before(at(v.Reports[j])) })

	// When there is both a rule and a deadline someone gave, the earlier one
	// counts: a date typed in can tighten the window, never relax it.
	var deadline time.Time
	if l.WindowHours > 0 {
		deadline = occurred.Add(time.Duration(l.WindowHours) * time.Hour)
		v.DeadlineFrom = fmt.Sprintf("%d hours from the loss: %s", l.WindowHours, l.WindowBasis)
	}
	if l.GivenDeadline != "" {
		given, _ := ParseLocal(l.Country, "", l.GivenDeadline)
		if deadline.IsZero() || given.Before(deadline) {
			deadline = given
			v.DeadlineFrom = "the deadline " + l.GivenBy + " gave you (your figure)"
		} else {
			v.Warnings = append(v.Warnings, "The deadline "+l.GivenBy+" gave you is later than the rule's; this tool counts the earlier one.")
		}
	}
	if !deadline.IsZero() {
		v.Deadline = FormatLocal(l.Country, deadline)
		if l.RecordedAt.After(deadline) {
			v.Warnings = append(v.Warnings, "This loss was recorded in the tool after its reporting deadline had already passed.")
		}
	}

	switch {
	case deadline.IsZero() && len(v.Reports) == 0:
		v.Window = WNoDeadline
		if l.Country == Philippines {
			v.Message = "This tool prints no reporting deadline for PCIC: none has been confirmed. Report to your PCIC office now and ask them for the deadline, then record it in a correction."
		} else {
			v.Message = "This tool has no reporting deadline for this cause. Report it now and ask your insurer for the deadline."
		}
	case deadline.IsZero():
		v.Window = WReported
		v.Message = "Reported " + FormatLocal(l.Country, at(v.Reports[0])) + ". There is no deadline on file to judge it against."
	case len(v.Reports) > 0:
		first := at(v.Reports[0])
		if first.After(deadline) {
			v.Window = WLate
			v.Message = fmt.Sprintf("Reported %s, %s after the deadline of %s.", FormatLocal(l.Country, first), span(first.Sub(deadline)), v.Deadline)
		} else {
			v.Window = WOnTime
			v.Message = fmt.Sprintf("Reported %s, inside the deadline of %s.", FormatLocal(l.Country, first), v.Deadline)
		}
	default:
		left := deadline.Sub(now)
		mins := int64(left / time.Minute)
		v.MinutesLeft = &mins
		if left < 0 {
			v.Window = WPassed
			v.Message = fmt.Sprintf("The deadline of %s passed %s ago and you have not recorded a report. Report it anyway and keep the reference number.", v.Deadline, span(-left))
		} else {
			v.Window = WOpen
			v.Message = fmt.Sprintf("%s left to report, until %s. Nothing has been sent: report it yourself, then record it here.", span(left), v.Deadline)
		}
	}
	return v
}

// span prints a duration in days, hours and minutes, rounded down.
func span(d time.Duration) string {
	m := int64(d / time.Minute)
	days, hours, mins := m/(24*60), (m/60)%24, m%60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}
