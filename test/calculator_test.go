package test

import (
	"log"
	"strings"
	"testing"
	"time"

	"github.com/sporadisk/clocker/calculator"
	"github.com/sporadisk/clocker/client/logfile"
	"github.com/sporadisk/clocker/client/terminal"
	"github.com/sporadisk/clocker/event"
	"github.com/sporadisk/clocker/format"
	"github.com/sporadisk/clocker/summary"
)

func TestWeekDividers(t *testing.T) {
	// Monday of week 47 has no header. Its only witness is the hour
	// worked after midnight on a shift that started on Sunday.
	var parser logfile.LogParser
	if err := parser.Init(); err != nil {
		t.Fatal(err)
	}
	logbook := calculator.LogSummary{Entries: parser.Parse(`
		-- Monday 09.11.2026
		Flex: 1h
		-- Sunday 15.11.2026
		23:00 - Start
		01:00 - Stop
		-- Friday 01.01.2027
		Flex: 1h
		-- Monday 04.01.2027
		Flex: 1h
	`)}
	var client terminal.Client
	want := []string{"---- Week 46, 2026 ----", "", "---- Week 47, 2026 ----", "---- Week 53, 2026 ----", "---- Week 1, 2027 ----"}
	days := logbook.SumByDate()
	if len(days) != len(want) {
		t.Fatalf("got %d summaries, want %d", len(days), len(want))
	}
	for i, day := range days {
		output, err := client.Summary(day.Summary)
		if err != nil {
			t.Fatal(err)
		}
		header, _, found := strings.Cut(output, "- Summary /")
		if !found || strings.TrimSpace(header) != want[i] {
			t.Errorf("day %d: want divider %q, got %q", i, want[i], output)
		}
	}
}

func TestOvernightAndDaytimeWork(t *testing.T) {
	var parser logfile.LogParser
	if err := parser.Init(); err != nil {
		t.Fatal(err)
	}
	logbook := calculator.LogSummary{Entries: parser.Parse(`
		-- Monday 14.12.2026
		22:00 - Crushing it
		-- Tuesday 15.12.2026
		02:30 - Stop
		09:00 - Start
		10:00 - Stop
	`)}
	days := logbook.SumByDate()
	if len(days) != 2 {
		t.Fatalf("got %d daily summaries, want 2", len(days))
	}
	for i, want := range []struct {
		date   string
		worked time.Duration
		events int
	}{
		{"2026-12-14", 2 * time.Hour, 1},
		{"2026-12-15", 3*time.Hour + 30*time.Minute, 2},
	} {
		s := days[i].Summary
		if !s.Valid || s.Date == nil || s.Date.String() != want.date || s.TimeWorked != want.worked {
			t.Fatalf("want %s with %s worked, got %+v", want.date, want.worked, s)
		}
		if got := len(days[i].Events); got != want.events {
			t.Fatalf("%s has %d events, want %d", want.date, got, want.events)
		}
	}
	midnight := time.Date(2026, time.December, 15, 0, 0, 0, 0, time.Local)
	before, after := days[0].Events[0], days[1].Events[0]
	if !before.End.Equal(midnight) || !after.Start.Equal(midnight) {
		t.Errorf("expected split at %v, got end %v and start %v", midnight, before.End, after.Start)
	}
}

func TestCalculate(t *testing.T) {
	tests := []*calcTest{
		newCalcTest("5 minute surplus", true, `
			--- begin ---
			Flex: 89m
		
			08:15 - Start
			11:35 - Break
		
			11:45 - Back
			14:35 - Break
		`).expectSurplus("9m").expectEventCount(2),
		newCalcTest("50 minutes remaining", true, `
			08:00 - Start
			14:40 - Stop
		`).expectTimeLeft("50m").expectEventCount(1),
		newCalcTest("full day at 16:10", true, `
			08:15 - Start
			11:35 - Pause
		
			11:45 - Resume
			14:35 - Pause

			14:50 - Resume
		`).expectTimeLeft("80m").expectEventCount(2).
			expectFullDay("16:10"),
		newCalcTest("altered target", true, `
			Target: 4h (semi-holiday)

			06:22 - Start
		`).expectTimeLeft("4h").
			expectFullDay("10:22"),
		newCalcTest("end before start", false, `
			07:06 - On
			06:50 - Off
		`),
		newCalcTest("double start", false, `
			04:30 - On
			06:30 - On
		`),
		newCalcTest("start with end", false, `19:06 - end`),
		newCalcTest("no valid entries", false, "\n\n\n\t ---"),
		newCalcTest("tasks with categories", true, `
			-- sunday 25.05.1975
			08:02 - Debate: Can swallows carry coconuts?
			08:12 - Fetch: Excalibur
			12:00 - Pause

			12:15 - Combat: The Black Knight
			12:30 - Meeting: Witch Trial
			12:36 - Travel: Camelot
			13:37 - Travel: Occupied Castle
			14:24 - Debate: The French Taunter
			14:44 - Travel: Separate ways
			15:10 - Business: The Knights who until recently said Ni
			15:30 - Travel: Sacred Cave
			15:55 - Combat: The Rabbit of Caerbannog
			16:00 - Travel: Bridge of Death
			16:45 - Meeting: Bridgekeeper
			16:50 - Travel: Castle Aarrgh
			17:30 - Done
		`).
			expectCategory("travel", "4h 4m").
			expectCategory("combat", "20m").
			expectCategory("debate", "30m").
			expectDate(25, 05, 1975).
			expectEventCount(14).
			expectEvent("Fetch", "Excalibur", 3, 48).
			expectEvent("Combat", "The Black Knight", 0, 15).
			expectEvent("Debate", "The French Taunter", 0, 20).
			expectEvent("Travel", "Castle Aarrgh", 0, 40),
	}

	lp := logfile.LogParser{}
	err := lp.Init()
	if err != nil {
		t.Errorf("lp.Init: %s", err.Error())
		return
	}

	defaultFullDay, err := format.ParseDuration("450m")
	if err != nil {
		t.Errorf("failed to parse default full day duration: %s", err.Error())
		return
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			entries := lp.Parse(test.input)
			summary := &calculator.LogSummary{
				Entries: entries,
				FullDay: defaultFullDay,
			}
			calcResult, eventResult := summary.Sum()
			if calcResult.Valid != test.expectSum.Valid {
				t.Errorf("validation mismatch: expected %t, got %t", test.expectSum.Valid, calcResult.Valid)
				if !calcResult.Valid {
					t.Errorf("validation error: %s", calcResult.ValidationMsg)
				}
				return
			}

			if test.expectSum.Surplus != nil {
				if calcResult.Surplus == nil {
					t.Errorf("expected a surplus, but did not get one")
					return
				}
				if *test.expectSum.Surplus != *calcResult.Surplus {
					t.Errorf("surplus mismatch: expected %s, got %s", test.expectSum.Surplus.String(), calcResult.Surplus.String())
					return
				}
			}

			if test.expectSum.TimeLeft != nil {
				if calcResult.TimeLeft == nil {
					t.Errorf("expected timeLeft, but got nil")
					return
				}

				if *test.expectSum.TimeLeft != *calcResult.TimeLeft {
					t.Errorf("timeLeft mismatch: expected %s, got %s", test.expectSum.TimeLeft.String(), calcResult.TimeLeft.String())
					return
				}
			}

			if test.expectSum.FullDayAt != nil {
				if calcResult.FullDayAt == nil {
					t.Errorf("expected fullDay, but got nil")
					return
				}

				if !test.expectSum.FullDayAt.Equal(*calcResult.FullDayAt) {
					t.Errorf("fullDay mismatch - expected %s, got %s", format.Timestamp(*test.expectSum.FullDayAt), format.Timestamp(*calcResult.FullDayAt))
				}
			}

			for _, ec := range test.expectSum.Categories {
				found := false
				for _, ac := range calcResult.Categories {
					if ec.MatchName(ac.Name) {
						found = true
						if ec.TimeWorked != ac.TimeWorked {
							t.Errorf("category %q duration mismatch: expected %s, got %s", ec.Name, ec.TimeWorked.String(), ac.TimeWorked.String())
						}
						break
					}
				}
				if !found {
					t.Errorf("expected category %q not found in results", ec.Name)
				}
			}

			if test.expectSum.Date != nil {
				if calcResult.Date == nil {
					t.Errorf("expected date, but got nil")
					return
				}

				dayMatch := test.expectSum.Date.Day == calcResult.Date.Day
				monthMatch := test.expectSum.Date.Month == calcResult.Date.Month
				yearMatch := test.expectSum.Date.Year == calcResult.Date.Year

				if !dayMatch || !monthMatch || !yearMatch {
					t.Errorf("date mismatch: expected %02d.%02d.%04d, got %02d.%02d.%04d",
						test.expectSum.Date.Day, test.expectSum.Date.Month, test.expectSum.Date.Year,
						calcResult.Date.Day, calcResult.Date.Month, calcResult.Date.Year)
				}
			}

			//t.Logf("eventResult: %d elements", len(eventResult))
			//for _, er := range eventResult {
			//	t.Logf(" - %q/%q", er.Category, er.Task)
			//}

			if test.eventCount != len(eventResult) {
				t.Errorf("event count mismatch: expected %d, got %d", test.eventCount, len(eventResult))
			}

			for _, ee := range test.expectEvents {
				expectedCat := strings.ToLower(ee.Category)
				expectedTask := strings.ToLower(ee.Task)
				found := false
				for _, ae := range eventResult {
					if expectedCat == ae.Category &&
						expectedTask == ae.Task {
						if ee.Hours != ae.Hours || ee.Minutes != ae.Minutes {
							t.Errorf("event %q/%q duration mismatch: expected %dh %dm, got %dh %dm",
								ee.Category, ee.Task,
								ee.Hours, ee.Minutes,
								ae.Hours, ae.Minutes)
							break
						}
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected event %q/%q not found in results", ee.Category, ee.Task)
				}
			}
		})
	}
}

type calcTest struct {
	name         string
	input        string
	expectSum    summary.Summary
	expectEvents []event.Event
	eventCount   int
}

func newCalcTest(name string, valid bool, input string) *calcTest {
	return &calcTest{
		name:  name,
		input: input,
		expectSum: summary.Summary{
			Valid: valid,
		},
	}
}

func (ct *calcTest) expectTimeWorked(tw string) *calcTest {
	twd, err := format.ParseDuration(tw)
	if err != nil {
		log.Panicf(`failed to parse duration string "%s": %s`, tw, err.Error())
	}
	ct.expectSum.TimeWorked = twd
	return ct
}

func (ct *calcTest) expectTimeLeft(tl string) *calcTest {
	tld, err := format.ParseDuration(tl)
	if err != nil {
		log.Panicf(`failed to parse duration string "%s": %s`, tl, err.Error())
	}
	ct.expectSum.TimeLeft = &tld
	return ct
}

func (ct *calcTest) expectFullDay(ts string) *calcTest {
	fd, err := format.ParseTimestamp(ts)
	if err != nil {
		log.Panicf(`failed to parse time string "%s": %s`, ts, err.Error())
	}
	ct.expectSum.FullDayAt = &fd
	return ct
}

func (ct *calcTest) expectSurplus(sus string) *calcTest {
	sur, err := format.ParseDuration(sus)
	if err != nil {
		log.Panicf(`failed to parse duration string "%s": %s`, sus, err.Error())
	}
	ct.expectSum.Surplus = &sur
	return ct
}

func (ct *calcTest) expectCategory(name string, dur string) *calcTest {
	d, err := format.ParseDuration(dur)
	if err != nil {
		log.Panicf(`failed to parse duration string "%s": %s`, dur, err.Error())
	}
	ct.expectSum.Categories = append(ct.expectSum.Categories, summary.ResultCategory{
		Name:       name,
		TimeWorked: d,
	})
	return ct
}

func (ct *calcTest) expectDate(day, month, year int) *calcTest {
	ct.expectSum.Date = &summary.Date{
		Day:   day,
		Month: month,
		Year:  year,
	}
	return ct
}

func (ct *calcTest) expectEvent(category, task string, hours, minutes int) *calcTest {
	event := event.Event{
		Category: category,
		Task:     task,
		Hours:    hours,
		Minutes:  minutes,
	}
	ct.expectEvents = append(ct.expectEvents, event)
	return ct
}

func (ct *calcTest) expectEventCount(count int) *calcTest {
	ct.eventCount = count
	return ct
}
