package service

import (
	"fmt"
	"time"
)

func SchoolYearForTime(t time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	t = t.In(loc)
	year := t.Year()
	if t.Month() < time.June {
		year--
	}
	return fmt.Sprintf("%04d-%04d", year, year+1)
}
