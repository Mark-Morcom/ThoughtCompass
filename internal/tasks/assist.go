package tasks

import "time"

// Assistant is the deterministic stage-1 assistant: a read-only consumer of
// Home() data that returns structured guidance the shells localise and render.
// The {greeting, items} contract is the future AI seam — stage 2 can swap the
// implementation without touching shells or the task engine.
type AssistantItem struct {
	Kind    string `json:"kind"`  // today | continue | wip | overdue | upcoming | events | calm
	Count   int    `json:"count"` // number of tasks/events the item refers to
	Minutes int    `json:"minutes,omitempty"` // committed minutes, events kind only
	TaskID  string `json:"taskId,omitempty"`
}

type AssistantData struct {
	Greeting string          `json:"greeting"` // morning | afternoon | evening
	Items    []AssistantItem `json:"items"`
}

// Assistant returns deterministic, scope-aware guidance for the active
// environment. It never writes and never blocks on failure — the caller
// degrades to an empty card.
func (s *Service) Assistant() (AssistantData, error) {
	h, err := s.Home()
	if err != nil {
		return AssistantData{}, err
	}
	hour := time.Now().Hour()
	greeting := "morning"
	if hour >= 12 && hour < 18 {
		greeting = "afternoon"
	} else if hour >= 18 || hour < 5 {
		greeting = "evening"
	}
	items := []AssistantItem{}
	if n := len(h.DueToday); n > 0 {
		items = append(items, AssistantItem{Kind: "today", Count: n, TaskID: h.DueToday[0].ID})
	}
	if h.LastOpened != nil {
		items = append(items, AssistantItem{Kind: "continue", Count: 1, TaskID: h.LastOpened.ID})
	}
	if n := len(h.InProgress); n > 0 {
		items = append(items, AssistantItem{Kind: "wip", Count: n, TaskID: h.InProgress[0].ID})
	}
	if n := len(h.Overdue); n > 0 {
		items = append(items, AssistantItem{Kind: "overdue", Count: n, TaskID: h.Overdue[0].ID})
	}
	if n := len(h.Upcoming); n > 0 {
		items = append(items, AssistantItem{Kind: "upcoming", Count: n, TaskID: h.Upcoming[0].ID})
	}
	// Events commit real time today — the assistant treats them as busy
	// time so planning never pretends the day is empty.
	todayISO := time.Now().Format("2006-01-02")
	if events, err := s.Events(); err == nil {
		occs := EventsInRange(events, todayISO, todayISO)
		if len(occs) > 0 {
			items = append(items, AssistantItem{Kind: "events", Count: len(occs), Minutes: BusyMinutes(occs, todayISO)})
		}
	}
	if len(items) == 0 {
		items = append(items, AssistantItem{Kind: "calm"})
	}
	return AssistantData{Greeting: greeting, Items: items}, nil
}
