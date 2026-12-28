package crop

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Enrolment cut-off dates are set by State (India) or by PCIC office and crop
// (Philippines), and they move from year to year. None is built in: the owner
// types each one from the notice it came from. A crop the owner means to
// insure but has no date for yet is entered with the date blank, and the board
// shows that as a problem, never as "nothing due".

// Deadline is one crop, season and place the owner means to enrol.
type Deadline struct {
	ID       string  `json:"id"`
	Country  Country `json:"country"`
	Region   string  `json:"region"`  // State and district, or province and municipality
	Season   string  `json:"season"`  // e.g. "Kharif 2027", "Wet season 2027"
	Crop     string  `json:"crop"`    // e.g. "Paddy"
	ForWhom  string  `json:"forWhom"` // farmer or group, for an enrolment helper; may be blank
	Cutoff   string  `json:"cutoff"`  // YYYY-MM-DD, last day to enrol; blank = not known yet
	Source   string  `json:"source"`  // where the date came from (notice, bank, CSC, PCIC office)
	Enrolled bool    `json:"enrolled"`
	// EnrolledRef is the application or receipt number once enrolled.
	EnrolledRef string `json:"enrolledRef"`
	Notes       string `json:"notes"`
}

// Status of a deadline on a given day, worst first.
const (
	StMissed   = "missed"   // cut-off passed, not marked enrolled
	StNoDate   = "no-date"  // no cut-off on file
	StUrgent   = "urgent"   // 0..UrgentDays days left
	StSoon     = "soon"     // up to SoonDays left
	StOpen     = "open"     // more time than that
	StEnrolled = "enrolled" // marked enrolled by the owner
)

// UrgentDays and SoonDays are the reminder bands, in days before the cut-off.
const (
	UrgentDays = 7
	SoonDays   = 21
)

var statusRank = map[string]int{StMissed: 0, StNoDate: 1, StUrgent: 2, StSoon: 3, StOpen: 4, StEnrolled: 5}

// BoardRow is a deadline with its status worked out for a day.
type BoardRow struct {
	Deadline
	Status    string `json:"status"`
	DaysLeft  *int   `json:"daysLeft"` // nil when there is no date
	Message   string `json:"message"`
	Unsourced bool   `json:"unsourced"`
}

// ParseDate reads YYYY-MM-DD.
func ParseDate(field, raw string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, fmt.Errorf("%s %q is not a date (YYYY-MM-DD)", field, raw)
	}
	return t, nil
}

// Validate checks a deadline before it is saved.
func (d *Deadline) Validate() error {
	d.Region, d.Season, d.Crop = strings.TrimSpace(d.Region), strings.TrimSpace(d.Season), strings.TrimSpace(d.Crop)
	d.ForWhom, d.Source, d.Cutoff = strings.TrimSpace(d.ForWhom), strings.TrimSpace(d.Source), strings.TrimSpace(d.Cutoff)
	d.EnrolledRef, d.Notes = strings.TrimSpace(d.EnrolledRef), strings.TrimSpace(d.Notes)
	if !d.Country.Valid() {
		return fmt.Errorf("country %q is not IN or PH", d.Country)
	}
	if d.Region == "" || d.Season == "" || d.Crop == "" {
		return fmt.Errorf("region, season and crop are all needed")
	}
	if d.Cutoff != "" {
		if _, err := ParseDate("Cut-off", d.Cutoff); err != nil {
			return err
		}
	}
	return nil
}

// Normalise is how two names are compared: case, spaces and punctuation
// removed, so "Kharif 2027" and "kharif-2027" are one season.
func Normalise(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (d Deadline) key() string {
	return strings.Join([]string{string(d.Country), Normalise(d.Region), Normalise(d.Season), Normalise(d.Crop), Normalise(d.ForWhom)}, "|")
}

// Label names a deadline in messages.
func (d Deadline) Label() string {
	s := fmt.Sprintf("%s, %s, %s", d.Crop, d.Season, d.Region)
	if d.ForWhom != "" {
		s += " (" + d.ForWhom + ")"
	}
	return s
}

// LookAlike returns the existing deadline that d would duplicate once case,
// spaces and punctuation are ignored, or nil.
func LookAlike(existing []Deadline, d Deadline) *Deadline {
	k := d.key()
	for i := range existing {
		if existing[i].ID != d.ID && existing[i].key() == k {
			return &existing[i]
		}
	}
	return nil
}

// Row works out the status of d at the moment now, on the calendar of d's
// own country: a cut-off in Manila ends on Manila's midnight.
func Row(d Deadline, now time.Time) BoardRow {
	today := DayIn(d.Country, now)
	row := BoardRow{Deadline: d, Unsourced: d.Cutoff != "" && d.Source == ""}
	if d.Enrolled {
		row.Status = StEnrolled
		row.Message = "Marked enrolled by you"
		if d.EnrolledRef != "" {
			row.Message += ", reference " + d.EnrolledRef
		} else {
			row.Message += " (no application or receipt number recorded)"
		}
		return row
	}
	if d.Cutoff == "" {
		row.Status = StNoDate
		row.Message = "No cut-off date on file. You do not yet know your deadline: ask your bank, CSC, agriculture office or PCIC office."
		return row
	}
	cut, _ := ParseDate("Cut-off", d.Cutoff)
	days := int(cut.Sub(today).Hours() / 24)
	row.DaysLeft = &days
	switch {
	case days < 0:
		row.Status = StMissed
		row.Message = fmt.Sprintf("Cut-off passed %d day(s) ago and this is not marked enrolled.", -days)
	case days == 0:
		row.Status = StUrgent
		row.Message = "Today is the last day to enrol."
	case days <= UrgentDays:
		row.Status = StUrgent
		row.Message = fmt.Sprintf("%d day(s) left to enrol.", days)
	case days <= SoonDays:
		row.Status = StSoon
		row.Message = fmt.Sprintf("%d days left to enrol.", days)
	default:
		row.Status = StOpen
		row.Message = fmt.Sprintf("%d days left to enrol.", days)
	}
	if row.Unsourced {
		row.Message += " Where this date came from is not recorded."
	}
	return row
}

// Board returns every deadline's row at now, worst first, then by date.
func Board(ds []Deadline, now time.Time) []BoardRow {
	rows := make([]BoardRow, 0, len(ds))
	for _, d := range ds {
		rows = append(rows, Row(d, now))
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if statusRank[a.Status] != statusRank[b.Status] {
			return statusRank[a.Status] < statusRank[b.Status]
		}
		if a.Cutoff != b.Cutoff {
			return a.Cutoff < b.Cutoff
		}
		return a.Label() < b.Label()
	})
	return rows
}

// Counts is how many rows sit in each status.
func Counts(rows []BoardRow) map[string]int {
	out := map[string]int{StMissed: 0, StNoDate: 0, StUrgent: 0, StSoon: 0, StOpen: 0, StEnrolled: 0}
	for _, r := range rows {
		out[r.Status]++
	}
	return out
}
