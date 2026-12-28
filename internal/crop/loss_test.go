package crop

import (
	"strings"
	"testing"
	"time"
)

// at is an instant given on India's clock.
func at(t *testing.T, c Country, s string) time.Time {
	t.Helper()
	v, err := ParseLocal(c, "t", s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestDeadlineBoardNeverReadsMissingDateAsClear(t *testing.T) {
	now := at(t, India, "2027-06-01T10:00")
	rows := Board([]Deadline{
		{ID: "a", Country: India, Region: "Raichur, Karnataka", Season: "Kharif 2027", Crop: "Paddy", Cutoff: "2027-07-31", Source: "bank notice"},
		{ID: "b", Country: India, Region: "Raichur, Karnataka", Season: "Kharif 2027", Crop: "Tur"},
		{ID: "c", Country: India, Region: "Raichur, Karnataka", Season: "Rabi 2026-27", Crop: "Gram", Cutoff: "2026-12-31", Source: "CSC"},
		{ID: "d", Country: India, Region: "X", Season: "Kharif 2027", Crop: "Jowar", Cutoff: "2027-06-05"},
		{ID: "e", Country: India, Region: "X", Season: "Kharif 2027", Crop: "Maize", Cutoff: "2026-01-01", Enrolled: true},
	}, now)
	order := []string{}
	for _, r := range rows {
		order = append(order, r.ID+":"+r.Status)
	}
	want := "c:missed b:no-date d:urgent a:open e:enrolled"
	if strings.Join(order, " ") != want {
		t.Fatalf("board = %v, want %s", order, want)
	}
	if !rows[2].Unsourced || !strings.Contains(rows[2].Message, "not recorded") {
		t.Errorf("an unsourced date was not flagged: %+v", rows[2])
	}
	if !strings.Contains(rows[4].Message, "no application") {
		t.Errorf("enrolled without a reference was not noted: %q", rows[4].Message)
	}
}

func TestCutoffDayIsStillOpenAndUsesEachCountrysCalendar(t *testing.T) {
	// 17:00 UTC on 31 Dec: 22:30 on 31 Dec in India, 01:00 on 1 Jan in Manila.
	now := time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC)
	in := Row(Deadline{Country: India, Cutoff: "2026-12-31"}, now)
	ph := Row(Deadline{Country: Philippines, Cutoff: "2026-12-31"}, now)
	if in.Status != StUrgent || *in.DaysLeft != 0 {
		t.Errorf("India on the cut-off day: %s %d", in.Status, *in.DaysLeft)
	}
	if ph.Status != StMissed || *ph.DaysLeft != -1 {
		t.Errorf("Manila the day after: %s %d", ph.Status, *ph.DaysLeft)
	}
}

func TestLookAlikeDeadlinesAreRefused(t *testing.T) {
	r := New()
	if _, err := r.PutDeadline(Deadline{Country: India, Region: "Raichur, Karnataka", Season: "Kharif 2027", Crop: "Paddy"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutDeadline(Deadline{Country: India, Region: "raichur karnataka", Season: "kharif-2027", Crop: " PADDY "}); err == nil || !strings.Contains(err.Error(), "looks like") {
		t.Fatalf("a look-alike was accepted: %v", err)
	}
	if _, err := r.PutDeadline(Deadline{Country: India, Region: "Raichur, Karnataka", Season: "Kharif 2027", Crop: "Paddy", ForWhom: "Group B"}); err != nil {
		t.Fatalf("the same crop for another farmer was refused: %v", err)
	}
	if _, err := r.PutDeadline(Deadline{Country: India, Region: "R", Season: "S", Crop: "C", Cutoff: "31/07/2027"}); err == nil {
		t.Fatal("a date in the wrong shape was accepted")
	}
}

func lossIn(c Country, cause, occurred string) LossInput {
	return LossInput{Country: c, Farmer: "Farmer A", Crop: "Paddy", Season: "Kharif 2027", Region: "Village", Cause: cause, OccurredAt: occurred}
}

func TestSeventyTwoHourWindow(t *testing.T) {
	r := New()
	rec := at(t, India, "2027-08-10T18:00")
	l, err := r.AddLoss(lossIn(India, "in-hailstorm", "2027-08-10T16:30"), rec)
	if err != nil {
		t.Fatal(err)
	}
	v := View(l, r.Losses, r.Events, at(t, India, "2027-08-12T16:30"))
	if v.Window != WOpen || *v.MinutesLeft != 24*60 || !strings.Contains(v.Deadline, "Fri 13 Aug 2027, 16:30 IST") {
		t.Fatalf("open: %s %v %q", v.Window, *v.MinutesLeft, v.Deadline)
	}
	if !strings.Contains(v.Message, "Nothing has been sent") {
		t.Errorf("the open message does not say nothing was sent: %q", v.Message)
	}
	v = View(l, r.Losses, r.Events, at(t, India, "2027-08-13T16:31"))
	if v.Window != WPassed {
		t.Fatalf("one minute past: %s", v.Window)
	}
}

func TestReportJudgedByWhenItHappenedNotWhenRecorded(t *testing.T) {
	r := New()
	l, _ := r.AddLoss(lossIn(India, "in-hailstorm", "2027-08-10T16:30"), at(t, India, "2027-08-10T17:00"))
	late := at(t, India, "2027-08-20T09:00")
	// recorded on the 20th, but the farmer reported on the 11th: on time.
	if _, err := r.AddEvent(Event{LossID: l.ID, At: "2027-08-11T10:00", Channel: "Crop Insurance App", Reference: "D1"}, late); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddEvent(Event{LossID: l.ID, At: "2027-08-15T10:00", Channel: "Bank branch"}, late); err != nil {
		t.Fatal(err)
	}
	a := View(l, r.Losses, r.Events, late)
	// the same two entries recorded the other way round
	r2 := New()
	r2.Losses = r.Losses
	r2.Events = []Event{r.Events[1], r.Events[0]}
	b := View(l, r2.Losses, r2.Events, late)
	if a.Window != WOnTime || b.Window != WOnTime || a.Message != b.Message {
		t.Fatalf("order changed the answer: %s %q / %s %q", a.Window, a.Message, b.Window, b.Message)
	}
}

func TestLateReportAndReportCorrection(t *testing.T) {
	r := New()
	l, _ := r.AddLoss(lossIn(India, "in-hailstorm", "2027-08-10T16:30"), at(t, India, "2027-08-10T17:00"))
	now := at(t, India, "2027-08-20T09:00")
	wrong, err := r.AddEvent(Event{LossID: l.ID, At: "2027-08-11T10:00", Channel: "Bank branch"}, now)
	if err != nil {
		t.Fatal(err)
	}
	// it was really the 14th: correct it with a new entry
	if _, err := r.AddEvent(Event{LossID: l.ID, At: "2027-08-14T10:00", Channel: "Bank branch", Supersedes: wrong.ID}, now); err != nil {
		t.Fatal(err)
	}
	v := View(l, r.Losses, r.Events, now)
	if v.Window != WLate || len(v.Corrected) != 1 || len(v.Reports) != 1 {
		t.Fatalf("after correction: %s, %d corrected, %d reports", v.Window, len(v.Corrected), len(v.Reports))
	}
	if _, err := r.AddEvent(Event{LossID: l.ID, At: "2027-08-12T10:00", Channel: "Bank branch", Supersedes: wrong.ID}, now); err == nil {
		t.Fatal("an entry was corrected twice")
	}
	if len(r.Events) != 2 {
		t.Fatalf("events = %d", len(r.Events))
	}
}

func TestBadTimesAreRefused(t *testing.T) {
	r := New()
	now := at(t, India, "2027-08-10T12:00")
	if _, err := r.AddLoss(lossIn(India, "in-hailstorm", "2027-08-11T12:00"), now); err == nil {
		t.Error("a loss in the future was accepted")
	}
	if _, err := r.AddLoss(lossIn(India, "ph-flood", "2027-08-10T11:00"), now); err == nil {
		t.Error("a Philippine cause on an Indian loss was accepted")
	}
	l, _ := r.AddLoss(lossIn(India, "in-hailstorm", "2027-08-10T11:00"), now)
	if _, err := r.AddEvent(Event{LossID: l.ID, At: "2027-08-10T10:00", Channel: "Bank branch"}, now); err == nil {
		t.Error("a report before the loss was accepted")
	}
	if _, err := r.AddEvent(Event{LossID: l.ID, At: "2027-08-10T13:00", Channel: "Bank branch"}, now); err == nil {
		t.Error("a report in the future was accepted")
	}
	if _, err := r.AddEvent(Event{LossID: l.ID, At: "2027-08-10T11:30", Channel: "Telepathy"}, now); err == nil {
		t.Error("an unknown channel was accepted")
	}
}

func TestWindowIsFrozenIntoTheLossAndItsCorrections(t *testing.T) {
	r := New()
	l, _ := r.AddLoss(lossIn(India, "in-hailstorm", "2027-08-10T16:30"), at(t, India, "2027-08-10T17:00"))
	r.Settings[KeyINLossHours] = "240" // relaxed afterwards
	fix := lossIn(India, "in-hailstorm", "2027-08-10T15:30")
	fix.Supersedes = l.ID
	c, err := r.AddLoss(fix, at(t, India, "2027-08-11T09:00"))
	if err != nil {
		t.Fatal(err)
	}
	if l.WindowHours != 72 || c.WindowHours != 72 {
		t.Fatalf("windows %d / %d, want 72 both", l.WindowHours, c.WindowHours)
	}
	if v := View(c, r.Losses, r.Events, at(t, India, "2027-08-13T15:31")); v.Window != WPassed {
		t.Fatalf("the correction's window moved: %s", v.Window)
	}
	if SupersededBy(r.Losses, l.ID) != c.ID {
		t.Fatal("the original is not marked superseded")
	}
	again := fix
	if _, err := r.AddLoss(again, at(t, India, "2027-08-11T10:00")); err == nil {
		t.Fatal("a superseded loss was corrected a second time")
	}
	// a fresh loss takes the new figure
	n, _ := r.AddLoss(lossIn(India, "in-landslide", "2027-08-11T08:00"), at(t, India, "2027-08-11T10:00"))
	if n.WindowHours != 240 || !strings.Contains(n.WindowBasis, "your figure") {
		t.Fatalf("new loss window %d %q", n.WindowHours, n.WindowBasis)
	}
}

func TestReportsCarryAcrossACorrectedLoss(t *testing.T) {
	r := New()
	l, _ := r.AddLoss(lossIn(India, "in-hailstorm", "2027-08-10T16:30"), at(t, India, "2027-08-10T17:00"))
	now := at(t, India, "2027-08-11T10:00")
	r.AddEvent(Event{LossID: l.ID, At: "2027-08-10T18:00", Channel: "Bank branch"}, now)
	fix := lossIn(India, "in-hailstorm", "2027-08-10T16:00")
	fix.Supersedes = l.ID
	c, _ := r.AddLoss(fix, now)
	if v := View(c, r.Losses, r.Events, now); v.Window != WOnTime || len(v.Reports) != 1 {
		t.Fatalf("correction lost the report: %s %d", v.Window, len(v.Reports))
	}
}

func TestPhilippinesPrintsNoDeadlineUnlessGiven(t *testing.T) {
	r := New()
	now := at(t, Philippines, "2027-09-02T08:00")
	l, err := r.AddLoss(lossIn(Philippines, "ph-typhoon", "2027-09-01T20:00"), now)
	if err != nil {
		t.Fatal(err)
	}
	v := View(l, r.Losses, r.Events, now)
	if v.Window != WNoDeadline || v.Deadline != "" || !strings.Contains(v.Message, "no reporting deadline") {
		t.Fatalf("PH without a deadline: %s %q %q", v.Window, v.Deadline, v.Message)
	}
	in := lossIn(Philippines, "ph-typhoon", "2027-09-01T20:00")
	in.GivenDeadline, in.GivenBy, in.Supersedes = "2027-09-11T17:00", "PCIC Region XI office", l.ID
	c, err := r.AddLoss(in, now)
	if err != nil {
		t.Fatal(err)
	}
	v = View(c, r.Losses, r.Events, now)
	if v.Window != WOpen || !strings.Contains(v.DeadlineFrom, "PCIC Region XI office") || !strings.Contains(v.Deadline, "PHT") {
		t.Fatalf("PH with a given deadline: %s %q %q", v.Window, v.DeadlineFrom, v.Deadline)
	}
	bad := lossIn(Philippines, "ph-flood", "2027-09-01T20:00")
	bad.GivenDeadline = "2027-09-11T17:00"
	if _, err := r.AddLoss(bad, now); err == nil {
		t.Error("a deadline with no one named as giving it was accepted")
	}
}

func TestAGivenDeadlineCannotRelaxTheRule(t *testing.T) {
	r := New()
	in := lossIn(India, "in-hailstorm", "2027-08-10T16:30")
	in.GivenDeadline, in.GivenBy = "2027-08-25T16:30", "a friend"
	l, _ := r.AddLoss(in, at(t, India, "2027-08-10T17:00"))
	v := View(l, r.Losses, r.Events, at(t, India, "2027-08-14T10:00"))
	if v.Window != WPassed || !strings.Contains(strings.Join(v.Warnings, " "), "earlier one") {
		t.Fatalf("a later given deadline relaxed the window: %s %v", v.Window, v.Warnings)
	}
}

func TestNotifiedOnlyCoversWarnAndUseTheApp(t *testing.T) {
	r := New()
	l, _ := r.AddLoss(lossIn(India, "in-wild-animal", "2027-08-10T06:00"), at(t, India, "2027-08-10T07:00"))
	v := View(l, r.Losses, r.Events, at(t, India, "2027-08-10T07:00"))
	w := strings.Join(v.Warnings, " ")
	if !strings.Contains(w, "not confirmed") || !strings.Contains(w, "Crop Insurance App") {
		t.Fatalf("warnings %q", w)
	}
	o, _ := r.AddLoss(lossIn(India, "in-other", "2027-08-10T06:00"), at(t, India, "2027-08-10T07:00"))
	if v := View(o, r.Losses, r.Events, at(t, India, "2027-08-10T07:00")); v.Window != WNoDeadline || !strings.Contains(v.Message, "Report it now") {
		t.Fatalf("other cause: %s %q", v.Window, v.Message)
	}
}

func TestPackSaysItIsAWorkingLayoutAndNotSent(t *testing.T) {
	r := New()
	l, _ := r.AddLoss(lossIn(India, "in-inundation-paddy", "2027-08-10T06:00"), at(t, India, "2027-08-10T07:00"))
	v := View(l, r.Losses, r.Events, at(t, India, "2027-08-10T07:00"))
	text := PackText(v)
	for _, want := range []string{PackNotice, "NOT YET RECORDED", "prepared, not sent", "Geotagged", "Report by:"} {
		if !strings.Contains(text, want) {
			t.Errorf("pack has no %q:\n%s", want, text)
		}
	}
	if err := r.SetTicks(l.ID, []string{"photos", "bank"}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetTicks(l.ID, []string{"rsbsa"}); err == nil {
		t.Error("a paper from the other country's list was accepted")
	}
}

// Review: the report form used to default to "Crop Insurance App", so a
// report made at a bank was recorded as made on the app. The form now sends
// "" until a channel is picked, and that must be refused.
func TestAReportNeedsAChannelPicked(t *testing.T) {
	r := New()
	now := at(t, India, "2027-08-10T12:00")
	l, _ := r.AddLoss(lossIn(India, "in-hailstorm", "2027-08-10T11:00"), now)
	if _, err := r.AddEvent(Event{LossID: l.ID, At: "2027-08-10T11:30", Channel: " "}, now); err == nil || !strings.Contains(err.Error(), "choose how") {
		t.Fatalf("a report with no channel picked: %v", err)
	}
}
