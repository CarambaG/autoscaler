package seasonality

import (
	"time"
)

type Config struct {
	Timezone          *time.Location
	SeasonalityWeight float64
	Factors           [7][24]float64
	HolidayFactor     float64
	PreHolidayFactor  float64
}

type Calendar interface {
	IsHoliday(time.Time) bool
	IsPreHoliday(time.Time) bool
}

func FactorAt(cfg Config, cal Calendar, t time.Time) float64 {
	localTime := t.In(cfg.Timezone)

	weekday := int(localTime.Weekday())
	hour := localTime.Hour()

	factor := cfg.Factors[weekday][hour]

	if factor <= 0 {
		factor = 1.0
	}

	if cal != nil {
		switch {
		case cal.IsHoliday(localTime):
			factor *= cfg.HolidayFactor
		case cal.IsPreHoliday(localTime):
			factor *= cfg.PreHolidayFactor
		}
	}

	return factor
}

func BlendPrediction(trendPrediction float64, factor float64, weight float64) float64 {
	if factor <= 0 {
		factor = 1.0
	}
	if weight < 0 {
		weight = 0
	}
	if weight > 1 {
		weight = 1
	}

	return trendPrediction * (1 + weight*(factor-1))
}
