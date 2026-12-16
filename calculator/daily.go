package calculator

import (
	"fmt"
	"time"

	"github.com/sporadisk/clocker/event"
	"github.com/sporadisk/clocker/logentry"
	"github.com/sporadisk/clocker/summary"
)

// DailyResult keeps a day's totals with the events available for export.
// Flex time counts towards the total without producing a clock event.
type DailyResult struct {
	Summary summary.Summary
	Events  []*event.Event
}

// SumByDate groups sections in first-seen order. An open interval continues
// across a date header or a backwards task/stop time in a dated section.
func (ls *LogSummary) SumByDate() []DailyResult {
	// The map lets Monday turn up twice and still get just one account.
	// The slice keeps the accounts in the order the reader met them.
	var days []*LogSummary
	byDate := make(map[time.Time]*LogSummary)
	var date time.Time
	var active *logentry.Entry

	// Remember where we inserted a provisional clock-in at midnight.
	// A date header may follow it, so it needn't be the last entry.
	carryIndex := -1
	var day *LogSummary
	selectDay := func(d time.Time, header logentry.Entry) {
		date = d
		day = byDate[d]
		if day == nil {
			day = &LogSummary{FullDay: ls.FullDay, CatParseMode: ls.CatParseMode}
			byDate[d] = day
			days = append(days, day)
		}
		if header.Action == logentry.ActionSetDay {
			day.Entries = append(day.Entries, header)
		}
	}

	// The parser puts every bare clock time on January 1, year zero.
	midnight := time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)
	end := midnight.AddDate(0, 0, 1)
	for _, e := range ls.Entries {
		header := e.Action == logentry.ActionSetDay
		closes := e.Action == logentry.ActionClockOut || e.Action == logentry.ActionStartTask
		next := date
		if header {
			next = time.Date(e.Year, time.Month(e.Month), e.Day, 0, 0, 0, 0, time.UTC)
		} else if active != nil && !date.IsZero() && closes && e.Timestamp.Before(*active.Timestamp) {
			// A task change also ends the previous task. Thus 23:00 Deploy
			// followed by 01:00 Review takes us into tomorrow. Undated logs
			// keep the original ordering checks in Sum.
			next = date.AddDate(0, 0, 1)
		}

		if active != nil && !date.IsZero() && next != date {
			if next.Before(date) {
				return []DailyResult{{Summary: summary.Summary{ValidationMsg: fmt.Sprintf("Date on line %d precedes the open clock-in", e.LineNumber)}}}
			}
			// The calendar has finished work for the day. The user
			// hasn't. Close and reopen the same task at each midnight so
			// even a day with no lines of its own gets its share.
			for date.Before(next) {
				day.Entries = append(day.Entries, logentry.Entry{Action: logentry.ActionClockOut, Timestamp: &end, LineNumber: e.LineNumber})
				d := date.AddDate(0, 0, 1)
				selectDay(d, logentry.Entry{Action: logentry.ActionSetDay, DayName: d.Weekday().String(), Year: d.Year(), Month: int(d.Month()), Day: d.Day()})
				carry := *active
				carry.Timestamp = &midnight
				carryIndex = len(day.Entries)
				day.Entries = append(day.Entries, carry)
				active = &carry
			}
		}
		if header {
			selectDay(next, e)
			continue
		}
		if day == nil {
			selectDay(date, logentry.Entry{})
		}

		// A stop at 00:00 has already been accounted for on yesterday's
		// sheet. Remove the provisional start to avoid a zero-length shift.
		// A task change at 00:00 still has its second job to do: start a task.
		if carryIndex >= 0 && closes && e.Timestamp.Equal(midnight) {
			day.Entries = append(day.Entries[:carryIndex], day.Entries[carryIndex+1:]...)
			carryIndex = -1
			active = nil
			if e.Action == logentry.ActionClockOut {
				continue
			}
		}
		day.Entries = append(day.Entries, e)
		switch e.Action {
		case logentry.ActionClockIn, logentry.ActionStartTask:
			carryIndex = -1
			active = &e
		case logentry.ActionClockOut:
			carryIndex = -1
			active = nil
		}
	}
	if len(days) == 0 {
		// Let Sum produce its usual validation message for an empty log.
		selectDay(date, logentry.Entry{})
	}
	results := make([]DailyResult, 0, len(days))
	// Compare consecutive summaries because Monday may be a day off.
	// Week zero doesn't exist, so the first dated summary gets a heading too.
	var previousYear, previousWeek int
	for _, day := range days {
		s, events := day.Sum()
		if s.Date != nil {
			year, week := s.Date.ISOWeek()
			s.StartsWeek = year != previousYear || week != previousWeek
			previousYear, previousWeek = year, week
		}
		results = append(results, DailyResult{s, events})
	}
	return results
}
