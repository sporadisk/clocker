package summary

import (
	"fmt"
	"strings"
	"time"
)

const (
	Uncategorized = "uncategorized"
)

type Summary struct {
	Valid         bool
	ValidationMsg string
	TimeWorked    time.Duration
	TimeLeft      *time.Duration
	Surplus       *time.Duration
	FullDayAt     *time.Time
	Categories    []ResultCategory
	Date          *Date
	StartsWeek    bool
	Warnings      []string
}

type Date struct {
	DayName string
	Day     int
	Month   int
	Year    int
}

// ISOWeek returns the week-year and week number as a pair. A week belongs
// to the year containing its Thursday, so Friday 1 January 2027 still
// belongs to week 53 of 2026. January has to wait its turn.
func (sd Date) ISOWeek() (year, week int) {
	return time.Date(sd.Year, time.Month(sd.Month), sd.Day, 0, 0, 0, 0, time.UTC).ISOWeek()
}

func (sd *Date) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", sd.Year, sd.Month, sd.Day)
}

type ResultCategory struct {
	Name       string
	TimeWorked time.Duration
}

func (cr *Summary) AddCategory(name string, dur time.Duration) {
	for i, c := range cr.Categories {
		if c.MatchName(name) {
			cr.Categories[i].TimeWorked += dur
			return
		}
	}

	cr.Categories = append(cr.Categories, ResultCategory{
		Name:       name,
		TimeWorked: dur,
	})
}

func (rc *ResultCategory) MatchName(name string) bool {
	return strings.EqualFold(name, rc.Name)
}

type Output interface {
	OutputSummary(summary Summary) error
}
