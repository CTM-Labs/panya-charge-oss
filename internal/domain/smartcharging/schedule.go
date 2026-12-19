package smartcharging

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ScheduleMode selects how a charging schedule combines with solar charging.
type ScheduleMode string

const (
	ScheduleModeOffpeak      ScheduleMode = "offpeak"
	ScheduleModeSolarOffpeak ScheduleMode = "solar_offpeak"
)

const allDaysMask uint8 = 0x7f // bits 0-6, one per weekday

// Schedule is a charging window in a specific timezone with weekday filtering.
// Start is inclusive and end is exclusive. When start is later than end the
// window crosses midnight and is anchored to the weekday on which it starts.
type Schedule struct {
	mode     ScheduleMode
	startMin int
	endMin   int
	days     uint8
	loc      *time.Location
}

// NewSchedule parses and validates a schedule.
func NewSchedule(mode, start, end string, days []string, timezone string) (*Schedule, error) {
	m, err := parseScheduleMode(mode)
	if err != nil {
		return nil, err
	}
	startMin, err := ParseMinutesOfDay(start)
	if err != nil {
		return nil, err
	}
	endMin, err := ParseMinutesOfDay(end)
	if err != nil {
		return nil, err
	}
	if startMin == endMin {
		return nil, fmt.Errorf("schedule start %q and end %q must differ", start, end)
	}
	tz := strings.TrimSpace(timezone)
	if tz == "" {
		return nil, fmt.Errorf("schedule timezone is required")
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("invalid schedule timezone %q: %w", tz, err)
	}
	mask := allDaysMask
	if len(days) > 0 {
		mask = 0
		for _, day := range days {
			wd, err := parseWeekday(day)
			if err != nil {
				return nil, err
			}
			mask |= 1 << uint(wd)
		}
	}
	return &Schedule{
		mode:     m,
		startMin: startMin,
		endMin:   endMin,
		days:     mask,
		loc:      loc,
	}, nil
}

func parseScheduleMode(s string) (ScheduleMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(ScheduleModeOffpeak):
		return ScheduleModeOffpeak, nil
	case string(ScheduleModeSolarOffpeak), "solar+offpeak":
		return ScheduleModeSolarOffpeak, nil
	default:
		return "", fmt.Errorf("unknown schedule mode %q", s)
	}
}

// ParseMinutesOfDay parses HH:MM into minutes since midnight.
func ParseMinutesOfDay(s string) (int, error) {
	s = strings.TrimSpace(s)
	if len(s) != 5 || s[2] != ':' || s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' || s[3] < '0' || s[3] > '9' || s[4] < '0' || s[4] > '9' {
		return 0, fmt.Errorf("invalid schedule time %q (want HH:MM)", s)
	}
	hour, _ := strconv.Atoi(s[:2])
	minute, _ := strconv.Atoi(s[3:])
	if hour > 23 || minute > 59 {
		return 0, fmt.Errorf("invalid schedule time %q (want HH:MM)", s)
	}
	return hour*60 + minute, nil
}

func parseWeekday(s string) (time.Weekday, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "sun", "sunday":
		return time.Sunday, nil
	case "mon", "monday":
		return time.Monday, nil
	case "tue", "tuesday":
		return time.Tuesday, nil
	case "wed", "wednesday":
		return time.Wednesday, nil
	case "thu", "thursday":
		return time.Thursday, nil
	case "fri", "friday":
		return time.Friday, nil
	case "sat", "saturday":
		return time.Saturday, nil
	default:
		return 0, fmt.Errorf("unknown schedule weekday %q", s)
	}
}

// Mode returns the schedule mode.
func (s *Schedule) Mode() ScheduleMode {
	return s.mode
}

// InWindow reports whether t falls inside the schedule window. Start is
// inclusive and end is exclusive. An overnight window's early-morning part is
// filtered by the weekday on which the window started.
func (s *Schedule) InWindow(t time.Time) bool {
	local := t.In(s.loc)
	minute := local.Hour()*60 + local.Minute()
	var day time.Weekday
	if s.startMin < s.endMin {
		if minute < s.startMin || minute >= s.endMin {
			return false
		}
		day = local.Weekday()
	} else if minute >= s.startMin {
		day = local.Weekday()
	} else if minute < s.endMin {
		day = local.AddDate(0, 0, -1).Weekday()
	} else {
		return false
	}
	return s.days&(1<<uint(day)) != 0
}
