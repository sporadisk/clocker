package calculator

import (
	"testing"
	"time"

	"github.com/sporadisk/clocker/client/logfile"
	"github.com/sporadisk/clocker/summary"
)

type dailyOutput []summary.Summary

func (out *dailyOutput) OutputSummary(s summary.Summary) error {
	*out = append(*out, s)
	return nil
}

func TestProcessByDate(t *testing.T) {
	var parser logfile.LogParser
	if err := parser.Init(); err != nil {
		t.Fatal(err)
	}
	var out dailyOutput
	c := Calculator{DefaultFullDay: 8 * time.Hour, SummaryOutput: &out}
	err := c.Process(parser.Parse(`
 -- Monday 01.01.2024
 Target: 3h
 09:00 - Start
 10:00 - Stop
 -- Tuesday 02.01.2024
 Flex: 30m
 08:00 - Start
 12:00 - Stop
 -- Monday 01.01.2024
 11:00 - Start
 13:00 - Stop`))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || !out[0].Valid || !out[1].Valid ||
		out[0].Date.String() != "2024-01-01" || out[0].TimeWorked != 3*time.Hour || out[0].TimeLeft != nil ||
		out[1].Date.String() != "2024-01-02" || out[1].TimeWorked != 270*time.Minute || *out[1].TimeLeft != 210*time.Minute {
		t.Fatalf("unexpected summaries: %+v", out)
	}
}

func TestOvernight(t *testing.T) {
	var parser logfile.LogParser
	if err := parser.Init(); err != nil {
		t.Fatal(err)
	}
	for _, header := range []string{"", "-- Wednesday 01.01.2025\n"} {
		for _, stop := range []string{"00:00", "01:15"} {
			t.Run(header+stop, func(t *testing.T) {
				log := LogSummary{Entries: parser.Parse("-- Tuesday 31.12.2024\n23:30 - Ops: Deploy\n" + header + stop + " - Review\n02:00 - Stop")}
				days := log.SumByDate()
				if len(days) != 2 || !days[0].Summary.Valid || !days[1].Summary.Valid {
					t.Fatalf("%+v", days)
				}
				first, second := days[0], days[1]
				if first.Summary.TimeWorked != 30*time.Minute || second.Summary.TimeWorked != 2*time.Hour ||
					first.Summary.Date.String() != "2024-12-31" || second.Summary.Date.String() != "2025-01-01" {
					t.Fatalf("%+v", days)
				}
				boundary := time.Date(2025, 1, 1, 0, 0, 0, 0, time.Local)
				if len(first.Events) != 1 || !first.Events[0].End.Equal(boundary) || first.Events[0].Minutes != 30 ||
					len(second.Events) == 0 || !second.Events[0].Start.Equal(boundary) || second.Events[0].Date.Year != 2025 {
					t.Fatalf("incorrect event boundaries: %+v", days)
				}
				if stop == "00:00" {
					if len(second.Events) != 1 || second.Events[0].Category != "review" {
						t.Fatal("unexpected midnight event")
					}
				} else if len(second.Events) != 2 || second.Events[0].Task != "deploy" || second.Events[0].Category != "ops" || second.Events[0].Minutes != 15 || second.Events[0].Hours != 1 {
					t.Fatal("overnight task was not carried forward")
				}
			})
		}
	}
}

func TestOvernightStop(t *testing.T) {
	var parser logfile.LogParser
	if err := parser.Init(); err != nil {
		t.Fatal(err)
	}
	for _, stop := range []string{"00:00", "01:15"} {
		log := LogSummary{Entries: parser.Parse("-- Monday 01.01.2024\n23:00 - Start\n-- Tuesday 02.01.2024\n" + stop + " - Stop")}
		days := log.SumByDate()
		want := 75 * time.Minute
		if stop == "00:00" {
			want = 0
		}
		if len(days) != 2 || !days[0].Summary.Valid || !days[1].Summary.Valid || days[0].Summary.TimeWorked != time.Hour || days[1].Summary.TimeWorked != want || (want == 0 && len(days[1].Events) != 0) {
			t.Fatalf("stop %s: %+v", stop, days)
		}
	}
}
