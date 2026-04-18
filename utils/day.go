package utils

import (
	"time"

	"github.com/rickar/cal/v2"
	"github.com/rickar/cal/v2/no"
)

type BudgetPeriod struct {
	Start time.Time
	End   time.Time
}

func FindPreviousBudgetPeriods(periodStart time.Time, count int) []BudgetPeriod {
	periods := make([]BudgetPeriod, 0, count)

	currentEnd := FindClosestBusinessDay(periodStart)

	for i := 0; i < count; i++ {
		// Go back exactly one calendar month
		rawStart := currentEnd.AddDate(0, -1, 0)
		start := time.Date(rawStart.Year(), rawStart.Month(), periodStart.Day(), rawStart.Hour(), rawStart.Minute(), rawStart.Second(), rawStart.Nanosecond(), rawStart.Location())

		// Snap to business day
		currentStart := FindClosestBusinessDay(start)

		periods = append(periods, BudgetPeriod{
			Start: currentStart,
			End:   currentEnd,
		})

		currentEnd = currentStart
	}

	return periods
}

func FindClosestBusinessDay(t time.Time) time.Time {
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return FindClosestBusinessDay(t.Add(-24 * time.Hour))
	}

	c := cal.NewBusinessCalendar()
	c.AddHoliday(no.Holidays...)

	c.IsHoliday(t)
	actualHoliday, _, _ := c.IsHoliday(t)

	if actualHoliday {
		return FindClosestBusinessDay(t.Add(-24 * time.Hour))
	}

	return t
}
