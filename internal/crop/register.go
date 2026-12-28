package crop

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// Register is everything the tool keeps, saved as one JSON file.
type Register struct {
	Version   int               `json:"version"`
	Settings  map[string]string `json:"settings"` // parameter overrides
	Deadlines []Deadline        `json:"deadlines"`
	Losses    []Loss            `json:"losses"` // append-only
	Events    []Event           `json:"events"` // append-only
	// Ticks are the papers gathered per loss chain root. A working checklist,
	// not evidence, so it can be changed.
	Ticks map[string][]string `json:"ticks"`
}

// New is an empty register.
func New() *Register { r := &Register{}; r.Normalise(); return r }

// Normalise fills nil maps and slices after loading.
func (r *Register) Normalise() {
	if r.Version == 0 {
		r.Version = 1
	}
	if r.Settings == nil {
		r.Settings = map[string]string{}
	}
	if r.Deadlines == nil {
		r.Deadlines = []Deadline{}
	}
	if r.Losses == nil {
		r.Losses = []Loss{}
	}
	if r.Events == nil {
		r.Events = []Event{}
	}
	if r.Ticks == nil {
		r.Ticks = map[string][]string{}
	}
}

// NewID is a random id. It carries nothing about the farmer, so it is safe in
// a file name.
func NewID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// Params is the register's figures in force.
func (r *Register) Params() (Params, error) { return ResolveParams(r.Settings) }

// PutDeadline adds d, or replaces the deadline with the same id.
func (r *Register) PutDeadline(d Deadline) (Deadline, error) {
	if err := d.Validate(); err != nil {
		return d, err
	}
	if twin := LookAlike(r.Deadlines, d); twin != nil {
		return d, fmt.Errorf("this looks like %q, already on the board (names are compared without case, spaces or punctuation): edit that one instead", twin.Label())
	}
	if d.ID == "" {
		d.ID = NewID()
		r.Deadlines = append(r.Deadlines, d)
		return d, nil
	}
	for i := range r.Deadlines {
		if r.Deadlines[i].ID == d.ID {
			r.Deadlines[i] = d
			return d, nil
		}
	}
	return d, fmt.Errorf("there is no deadline %q", d.ID)
}

// DeleteDeadline removes a deadline. A deadline is a plan, not a record.
func (r *Register) DeleteDeadline(id string) error {
	for i := range r.Deadlines {
		if r.Deadlines[i].ID == id {
			r.Deadlines = append(r.Deadlines[:i], r.Deadlines[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("there is no deadline %q", id)
}

// AddLoss appends a loss record.
func (r *Register) AddLoss(in LossInput, now time.Time) (Loss, error) {
	ps, err := r.Params()
	if err != nil {
		return Loss{}, err
	}
	l, err := NewLoss(in, ps, now, r.Losses, NewID())
	if err != nil {
		return l, err
	}
	r.Losses = append(r.Losses, l)
	return l, nil
}

// AddEvent appends a "reported" entry.
func (r *Register) AddEvent(ev Event, now time.Time) (Event, error) {
	e, err := NewEvent(ev, r.Losses, r.Events, now, NewID())
	if err != nil {
		return e, err
	}
	r.Events = append(r.Events, e)
	return e, nil
}

// SetTicks records which papers are gathered for a loss.
func (r *Register) SetTicks(lossID string, keys []string) error {
	var loss *Loss
	for i := range r.Losses {
		if r.Losses[i].ID == lossID {
			loss = &r.Losses[i]
		}
	}
	if loss == nil {
		return fmt.Errorf("there is no loss %q", lossID)
	}
	valid := map[string]bool{}
	for _, d := range Documents(*loss) {
		valid[d.Key] = true
	}
	for _, k := range keys {
		if !valid[k] {
			return fmt.Errorf("%q is not on this loss's list of papers", k)
		}
	}
	r.Ticks[Root(r.Losses, lossID).ID] = append([]string{}, keys...)
	return nil
}

// Views is every loss, newest first, worked out at now.
func (r *Register) Views(now time.Time) []LossView {
	out := make([]LossView, 0, len(r.Losses))
	for i := len(r.Losses) - 1; i >= 0; i-- {
		out = append(out, View(r.Losses[i], r.Losses, r.Events, now))
	}
	return out
}
