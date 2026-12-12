package tasks

import "testing"

func mkEvent(id string, day string, startMin, endMin *int, rec string, endDay, until *string) Event {
	return Event{ID: id, Day: day, StartMin: startMin, EndMin: endMin, Recurrence: rec, EndDay: endDay, Until: until, Title: "x"}
}

func pint(v int) *int       { return &v }
func pstr(v string) *string { return &v }

func TestEventsInRangeOneOff(t *testing.T) {
	evs := []Event{mkEvent("1", "2026-01-15", pint(840), pint(900), "", nil, nil)}
	occs := EventsInRange(evs, "2026-01-01", "2026-01-31")
	if len(occs) != 1 || occs[0].Day != "2026-01-15" {
		t.Fatalf("one-off: %+v", occs)
	}
}

func TestEventsInRangeDaily(t *testing.T) {
	evs := []Event{mkEvent("1", "2026-01-10", pint(570), pint(600), "daily", nil, nil)}
	occs := EventsInRange(evs, "2026-01-10", "2026-01-14")
	if len(occs) != 5 {
		t.Fatalf("daily count = %d, want 5", len(occs))
	}
	// before start day: nothing
	if n := len(EventsInRange(evs, "2026-01-01", "2026-01-09")); n != 0 {
		t.Fatalf("before start = %d, want 0", n)
	}
}

func TestEventsInRangeWeekdays(t *testing.T) {
	// 2026-01-12 is a Monday. The week 12–18 has 5 weekdays.
	evs := []Event{mkEvent("1", "2026-01-12", pint(570), pint(600), "weekdays", nil, nil)}
	occs := EventsInRange(evs, "2026-01-12", "2026-01-18")
	if len(occs) != 5 {
		t.Fatalf("weekdays count = %d, want 5: %+v", len(occs), occs)
	}
	for _, o := range occs {
		if o.Day == "2026-01-17" || o.Day == "2026-01-18" {
			t.Fatalf("weekend occurrence: %s", o.Day)
		}
	}
}

func TestEventsInRangeWeekly(t *testing.T) {
	evs := []Event{mkEvent("1", "2026-01-13", nil, nil, "weekly", nil, nil)} // Tuesdays
	occs := EventsInRange(evs, "2026-01-01", "2026-02-03")
	want := []string{"2026-01-13", "2026-01-20", "2026-01-27", "2026-02-03"}
	if len(occs) != len(want) {
		t.Fatalf("weekly count = %d, want %d: %+v", len(occs), len(want), occs)
	}
	for i, w := range want {
		if occs[i].Day != w {
			t.Fatalf("weekly[%d] = %s, want %s", i, occs[i].Day, w)
		}
	}
}

func TestEventsInRangeUntil(t *testing.T) {
	evs := []Event{mkEvent("1", "2026-01-10", nil, nil, "daily", nil, pstr("2026-01-12"))}
	occs := EventsInRange(evs, "2026-01-01", "2026-01-31")
	if len(occs) != 3 {
		t.Fatalf("until count = %d, want 3", len(occs))
	}
}

func TestEventsInRangeMultiDay(t *testing.T) {
	evs := []Event{mkEvent("1", "2026-01-05", nil, nil, "", pstr("2026-01-08"), nil)}
	// inside window: occurrence per day of the span
	occs := EventsInRange(evs, "2026-01-01", "2026-01-31")
	if len(occs) != 4 {
		t.Fatalf("multiday count = %d, want 4: %+v", len(occs), occs)
	}
	// span overlapping the window start: occurrences on in-window span days
	occs = EventsInRange(evs, "2026-01-07", "2026-01-20")
	if len(occs) != 2 {
		t.Fatalf("overlap count = %d, want 2: %+v", len(occs), occs)
	}
}

func TestBusyMinutes(t *testing.T) {
	occs := []EventOccurrence{
		{Event: mkEvent("1", "2026-01-15", pint(840), pint(900), "", nil, nil), Day: "2026-01-15", EndDay: "2026-01-15"},
		{Event: mkEvent("2", "2026-01-15", pint(1080), pint(1110), "", nil, nil), Day: "2026-01-15", EndDay: "2026-01-15"},
		{Event: mkEvent("3", "2026-01-15", nil, nil, "", nil, nil), Day: "2026-01-15", EndDay: "2026-01-15"},
	}
	if got := BusyMinutes(occs, "2026-01-15"); got != 60+30+480 {
		t.Fatalf("busy = %d, want %d", got, 570)
	}
	if got := BusyMinutes(occs, "2026-01-16"); got != 0 {
		t.Fatalf("other day busy = %d, want 0", got)
	}
}

func TestEventValidation(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	day := "2026-01-15"
	// end before start
	if _, err := svc.CreateEvent("x", day, nil, pint(900), pint(840), "", nil, ""); err == nil {
		t.Fatal("inverted time accepted")
	}
	// endDay before day
	if _, err := svc.CreateEvent("x", day, pstr("2026-01-10"), nil, nil, "", nil, ""); err == nil {
		t.Fatal("inverted span accepted")
	}
	// until before day
	if _, err := svc.CreateEvent("x", day, nil, nil, nil, "daily", pstr("2026-01-10"), ""); err == nil {
		t.Fatal("inverted until accepted")
	}
	// valid event passes
	if _, err := svc.CreateEvent("x", day, nil, pint(840), pint(900), "", nil, ""); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}
}
