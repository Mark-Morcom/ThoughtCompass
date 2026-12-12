// seeddemo builds a fictional demonstration database for store screenshots.
// Run: go run ./build/snap/seeddemo <target-dir>
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"thoughtcompass/internal/db"
	"thoughtcompass/internal/tasks"
)

func main() {
	dir := os.Args[1]
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	d, err := db.Open(filepath.Join(dir, "tasks.db"))
	if err != nil {
		panic(err)
	}
	defer d.Close()
	s := tasks.NewService(d)

	now := time.Now()
	iso := func(offset int) string { return now.AddDate(0, 0, offset).Format("2006-01-02") }
	pstr := func(v string) *string { return &v }

	personal, err := s.CreateList("Personal", "Everyday life, errands and looking after myself")
	must(err)
	house, err := s.CreateList("House move", "Everything for the March move")
	must(err)
	studio, err := s.CreateList("Thought Studio", "Building the app")
	must(err)

	type seed struct {
		list  tasks.List
		title string
		desc  string
		due   *string
		pri   tasks.Priority
		kids  []string
		done  bool
		col   string // optional milestone move: wip/done
	}
	inProgress := ""
	milestones, err := s.Milestones()
	must(err)
	for _, m := range milestones {
		fmt.Println("milestone:", m.Name)
	}
	seeds := []seed{
		{house, "Book the removal van", "Get three quotes. The one Sarah recommended was Baxter's — ask first.", pstr(iso(2)), tasks.PriorityHigh, []string{"Measure the sofa — will it fit the lift?", "Check parking permit for moving day"}, false, ""},
		{house, "Pack the kitchen", "Everything except daily essentials. Label boxes by room AND contents.", pstr(iso(6)), tasks.PriorityNormal, []string{"Buy more boxes", "Bubble wrap for glasses"}, false, ""},
		{house, "Redirect the post", "Royal Mail redirection — do it a week before.", pstr(iso(4)), tasks.PriorityNormal, nil, true, ""},
		{house, "Register with the new GP", "Need proof of address first — wait for the tenancy agreement.", pstr(iso(12)), tasks.PriorityLow, nil, false, ""},
		{personal, "Repeat prescription", "Dr Okafor's surgery — order online, collect after 2pm.", pstr(iso(0)), tasks.PriorityHigh, nil, false, ""},
		{personal, "Phone Mum", "It's been two weeks. Sunday afternoon.", pstr(iso(1)), tasks.PriorityNormal, nil, false, ""},
		{personal, "Car MOT", "Expires end of month. Kwik-fit on Bristol Rd was fine last year.", pstr(iso(9)), tasks.PriorityNormal, nil, false, ""},
		{studio, "Write release notes for 0.28", "Include the sync-foundations work and screenshots.", pstr(iso(3)), tasks.PriorityNormal, []string{"Draft announcement post"}, false, ""},
		{studio, "Weekly review", "Clear the inbox zero tasks, review milestones, plan next week.", pstr(iso(5)), tasks.PriorityNormal, nil, false, ""},
	}
	var inProgressTask tasks.Task
	for _, sd := range seeds {
		t, err := s.CreateTask(sd.list.ID, nil, sd.title)
		must(err)
		must(s.UpdateTask(t.ID, sd.title, sd.desc, sd.due, sd.pri))
		for _, kid := range sd.kids {
			k, err := s.CreateTask(sd.list.ID, &t.ID, kid)
			must(err)
			must(s.UpdateTask(k.ID, kid, "", nil, tasks.PriorityNormal))
		}
		if sd.done {
			must(s.CompleteTask(t.ID))
		}
		if sd.title == "Pack the kitchen" {
			inProgressTask = t
		}
	}

	// One task sitting in the middle column makes the board read as a real workflow.
	milestones, err = s.Milestones()
	must(err)
	for _, m := range milestones {
		if m.IsWip && inProgress == "" && inProgressTask.ID != "" {
			must(s.SetMilestone(inProgressTask.ID, m.ID))
		}
	}

	// Calendar texture: a few events, one recurring.
	must2 := func(err error) { must(err) }
	mins := func(h, m int) *int { v := h*60 + m; return &v }
	_, err = s.CreateEvent("Surgery appointment", iso(0), nil, mins(9, 30), mins(10, 0), "", nil, "Repeat prescription pickup")
	must2(err)
	_, err = s.CreateEvent("Removal van arrives", iso(8), nil, mins(8, 0), mins(12, 0), "", nil, "Baxter's — confirmed")
	must2(err)
	_, err = s.CreateEvent("Weekly planning", iso(5), nil, mins(16, 0), mins(16, 30), "weekly", nil, "")
	must2(err)
	_, err = s.CreateEvent("Tenancy starts", iso(7), nil, nil, nil, "", nil, "Keys from the agent after midday")
	must2(err)

	fmt.Println("seeded:", dir)
	fmt.Println("lists:", personal.ID, house.ID, studio.ID)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
