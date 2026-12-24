package scheduler

import (
	"fmt"
	"time"
)

// Scheduler computes the next daily check time.
type Scheduler struct {
	loc   *time.Location
	check time.Time // HH:MM
}

func New(timezone, checkTime string) (*Scheduler, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, fmt.Errorf("load timezone %q: %w", timezone, err)
	}
	t, err := time.Parse("15:04", checkTime)
	if err != nil {
		return nil, fmt.Errorf("parse check_time %q: %w", checkTime, err)
	}
	return &Scheduler{loc: loc, check: t}, nil
}

// NextRun returns the next time >= now at the configured check time.
func (s *Scheduler) NextRun(now time.Time) time.Time {
	local := now.In(s.loc)
	target := time.Date(local.Year(), local.Month(), local.Day(),
		s.check.Hour(), s.check.Minute(), 0, 0, s.loc)
	if !target.After(local) {
		target = target.AddDate(0, 0, 1)
	}
	return target
}

// DurationUntil returns time until next run.
func (s *Scheduler) DurationUntil(now time.Time) time.Duration {
	d := s.NextRun(now).Sub(now)
	if d <= 0 {
		return time.Second
	}
	return d
}
