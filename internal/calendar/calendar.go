package calendar

import "time"

type StaticCalendar struct {
	holidays map[string]struct{}
}

func NewStaticCalendar(days []string) *StaticCalendar {
	m := make(map[string]struct{}, len(days))
	for _, d := range days {
		m[d] = struct{}{}
	}
	return &StaticCalendar{holidays: m}
}

func (c *StaticCalendar) IsHoliday(t time.Time) bool {
	_, ok := c.holidays[t.Format("2006-01-02")]
	return ok
}

func (c *StaticCalendar) IsPreHoliday(t time.Time) bool {
	next := t.Add(24 * time.Hour)
	return c.IsHoliday(next)
}
