package calculator

import (
	"fmt"
	"time"

	"github.com/sporadisk/clocker/logentry"
)

type inboxEvent struct {
	timestamp time.Time
	entries   []logentry.Entry
}

func (c *Calculator) Receive(entries []logentry.Entry) error {
	c.eventInbox <- inboxEvent{
		timestamp: time.Now(),
		entries:   entries,
	}

	return nil
}

func (c *Calculator) WaitForEntries() error {
	for {
		inboxItem := <-c.eventInbox
		err := c.Process(inboxItem.entries)
		if err != nil {
			return fmt.Errorf("c.Process: %w", err)
		}

		// Todo: Add graceful shutdown handling
	}
}

func (c *Calculator) Process(entries []logentry.Entry) error {
	summary := &LogSummary{
		Entries:      entries,
		FullDay:      c.DefaultFullDay,
		CatParseMode: c.CategoryParseMode,
	}

	today := time.Now().Format("2006-01-02")
	for _, result := range summary.SumByDate() {
		s := result.Summary
		if err := c.SummaryOutput.OutputSummary(s); err != nil {
			return fmt.Errorf("SummaryOutput.Output: %w", err)
		}
		// Timely checks for existing events using the first event's date.
		// Keep each export to one day, and leave today open for further work.
		if c.EventExporter != nil && s.Valid && s.Date != nil && s.Date.String() != today && len(result.Events) > 0 {
			if err := c.AskAndExport(result.Events); err != nil {
				return fmt.Errorf("AskAndExport: %w", err)
			}
		}
	}
	return nil
}
