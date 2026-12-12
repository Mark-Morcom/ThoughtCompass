package tasks

import (
	"thoughtcompass/internal/db"
	"errors"
	"strings"
	"time"
)

// Event is a time-bound commitment in an environment — the counterpart to
// tasks. Timed events carry start/end minutes within their day; day-level
// events (startMin NULL) may span multiple days via end_day. Recurrence is
// stored on the event and expanded read-only per query — occurrences are
// never materialised.
type Event struct {
	ID            string  `json:"id"`
	EnvironmentID string  `json:"environmentId"`
	Title         string  `json:"title"`
	Notes         string  `json:"notes"`
	Day           string  `json:"day"`
	EndDay        *string `json:"endDay"`
	StartMin      *int    `json:"startMin"`
	EndMin        *int    `json:"endMin"`
	Recurrence    string  `json:"recurrence"`
	Until         *string `json:"until"`
	CreatedAt     int64   `json:"createdAt"`
	UpdatedAt     int64   `json:"updatedAt"`
}

// EventOccurrence is one expanded instance of an event within a range.
// Day is the occurrence's own day; the source event carries the timing.
type EventOccurrence struct {
	Event  Event  `json:"event"`
	Day    string `json:"day"`
	EndDay string `json:"endDay"` // occurrence-level end (clamped for spans)
}

var recurrences = map[string]bool{"": true, "daily": true, "weekdays": true, "weekly": true}

func scanEvent(row interface{ Scan(...any) error }) (Event, error) {
	var e Event
	err := row.Scan(&e.ID, &e.EnvironmentID, &e.Title, &e.Notes, &e.Day, &e.EndDay, &e.StartMin, &e.EndMin, &e.Recurrence, &e.Until, &e.CreatedAt, &e.UpdatedAt)
	return e, err
}

const eventCols = `SELECT id,environment_id,title,notes,day,end_day,start_min,end_min,recurrence,until,created_at,updated_at FROM events`

func validateEvent(day string, endDay *string, startMin, endMin *int, until *string) error {
	if strings.TrimSpace(day) == "" {
		return errors.New("event day is required")
	}
	if startMin != nil && endMin != nil && *endMin <= *startMin {
		return errors.New("event end time must be after its start time")
	}
	if endDay != nil && *endDay != "" && *endDay < day {
		return errors.New("event end date must not be before its start date")
	}
	if until != nil && *until != "" && *until < day {
		return errors.New("recurrence end must not be before the event starts")
	}
	return nil
}

func (s *Service) CreateEvent(title, day string, endDay *string, startMin, endMin *int, recurrence string, until *string, notes string) (Event, error) {
	if err := validateEvent(day, endDay, startMin, endMin, until); err != nil {
		return Event{}, err
	}
	if !recurrences[recurrence] {
		recurrence = ""
	}
	now := time.Now().Unix()
	id := db.NewUUID()
	if _, err := s.db.DB().ExecContext(s.ctx(),
		`INSERT INTO events(id,environment_id,title,notes,day,end_day,start_min,end_min,recurrence,until,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, s.environmentID, title, notes, day, endDay, startMin, endMin, recurrence, until, now, now); err != nil {
		return Event{}, err
	}
	return Event{ID: id, EnvironmentID: s.environmentID, Title: title, Notes: notes, Day: day, EndDay: endDay, StartMin: startMin, EndMin: endMin, Recurrence: recurrence, Until: until, CreatedAt: now, UpdatedAt: now}, nil
}

func (s *Service) UpdateEvent(e Event) error {
	if err := validateEvent(e.Day, e.EndDay, e.StartMin, e.EndMin, e.Until); err != nil {
		return err
	}
	if !recurrences[e.Recurrence] {
		e.Recurrence = ""
	}
	_, err := s.db.DB().ExecContext(s.ctx(),
		`UPDATE events SET title=?,notes=?,day=?,end_day=?,start_min=?,end_min=?,recurrence=?,until=?,updated_at=? WHERE id=? AND environment_id=? AND deleted_at IS NULL`,
		e.Title, e.Notes, e.Day, e.EndDay, e.StartMin, e.EndMin, e.Recurrence, e.Until, time.Now().Unix(), e.ID, s.environmentID)
	return err
}

func (s *Service) DeleteEvent(id string) error {
	_, err := s.db.DB().ExecContext(s.ctx(), `UPDATE events SET deleted_at=? WHERE id=? AND environment_id=?`, time.Now().Unix(), id, s.environmentID)
	return err
}

func (s *Service) Events() ([]Event, error) {
	rows, err := s.db.DB().QueryContext(s.ctx(), eventCols+` WHERE environment_id=? AND deleted_at IS NULL ORDER BY day,COALESCE(start_min,-1)`, s.environmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// EventsIn expands events into occurrences intersecting [from,to] inclusive.
// Non-recurring events appear when their day (or span) intersects; recurring
// events expand per matching day. EndDay on occurrences reflects the span end
// for multi-day events.
func EventsInRange(events []Event, from, to string) []EventOccurrence {
	fromT := parseDay(from)
	toT := parseDay(to)
	if fromT.IsZero() || toT.IsZero() || toT.Before(fromT) {
		return nil
	}
	out := []EventOccurrence{}
	for d := fromT; !d.After(toT); d = d.AddDate(0, 0, 1) {
		iso := d.Format("2006-01-02")
		for _, e := range events {
			if !occursOn(e, iso) {
				continue
			}
			end := iso
			if e.EndDay != nil && *e.EndDay > iso && e.StartMin == nil {
				end = *e.EndDay
				if e.Recurrence != "" {
					end = iso // recurrence ignores multi-day spans per occurrence
				}
			}
			out = append(out, EventOccurrence{Event: e, Day: iso, EndDay: end})
		}
	}
	return out
}

func (s *Service) EventsIn(from, to string) ([]EventOccurrence, error) {
	events, err := s.Events()
	if err != nil {
		return nil, err
	}
	return EventsInRange(events, from, to), nil
}

func parseDay(iso string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", iso, time.Local)
	if err != nil {
		return time.Time{}
	}
	return t
}

// occursOn reports whether the event has an occurrence on the given day.
func occursOn(e Event, iso string) bool {
	if iso < e.Day {
		return false
	}
	if e.Until != nil && iso > *e.Until {
		return false
	}
	switch e.Recurrence {
	case "":
		if e.StartMin == nil && e.EndDay != nil && *e.EndDay > e.Day {
			return iso >= e.Day && iso <= *e.EndDay
		}
		return iso == e.Day
	case "daily":
		return true
	case "weekdays":
		wd := parseDay(iso).Weekday()
		return wd != time.Saturday && wd != time.Sunday
	case "weekly":
		return parseDay(iso).Weekday() == parseDay(e.Day).Weekday()
	}
	return false
}

// BusyMinutes returns minutes committed by timed events on a day, plus 480
// for any all-day event (a full day is treated as fully busy). Used by the
// assistant's capacity reasoning so planning accounts for real commitments.
func BusyMinutes(occs []EventOccurrence, iso string) int {
	mins := 0
	for _, o := range occs {
		if o.Day > iso || o.EndDay < iso {
			continue
		}
		if o.Event.StartMin == nil {
			mins += 480
			continue
		}
		if o.Event.EndMin != nil && *o.Event.EndMin > *o.Event.StartMin {
			mins += *o.Event.EndMin - *o.Event.StartMin
		}
	}
	return mins
}
