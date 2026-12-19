package smartcharging

import (
	"testing"
	"time"
)

func TestScheduleModeAliasAndConstants(t *testing.T) {
	s, err := NewSchedule("offpeak", "22:00", "06:00", nil, "UTC")
	if err != nil {
		t.Fatalf("NewSchedule: %v", err)
	}
	if s.Mode() != ScheduleModeOffpeak {
		t.Errorf("Mode() = %q, want %q", s.Mode(), ScheduleModeOffpeak)
	}

	s, err = NewSchedule("solar+offpeak", "09:00", "17:00", nil, "UTC")
	if err != nil {
		t.Fatalf("NewSchedule solar+offpeak alias: %v", err)
	}
	if s.Mode() != ScheduleModeSolarOffpeak {
		t.Errorf("Mode() = %q, want %q", s.Mode(), ScheduleModeSolarOffpeak)
	}
}

func TestScheduleWindowBoundaries(t *testing.T) {
	s, err := NewSchedule("offpeak", "09:00", "17:00", nil, "UTC")
	if err != nil {
		t.Fatalf("NewSchedule: %v", err)
	}
	day := func(h, m int) time.Time {
		return time.Date(2024, 1, 1, h, m, 0, 0, time.UTC)
	}
	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"before start", day(8, 59), false},
		{"start inclusive", day(9, 0), true},
		{"middle", day(13, 30), true},
		{"end exclusive", day(17, 0), false},
		{"at end minus one minute", day(16, 59), true},
		{"after end", day(17, 1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := s.InWindow(tt.at); got != tt.want {
				t.Errorf("InWindow(%s) = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
}

func TestScheduleOvernightWindow(t *testing.T) {
	s, err := NewSchedule("offpeak", "22:00", "06:00", nil, "UTC")
	if err != nil {
		t.Fatalf("NewSchedule: %v", err)
	}
	day := func(d, h, m int) time.Time {
		return time.Date(2024, 1, d, h, m, 0, 0, time.UTC)
	}
	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"before start", day(1, 21, 59), false},
		{"start inclusive", day(1, 22, 0), true},
		{"late night", day(1, 23, 59), true},
		{"after midnight", day(2, 0, 0), true},
		{"early morning", day(2, 5, 59), true},
		{"end exclusive", day(2, 6, 0), false},
		{"closed daytime", day(2, 12, 0), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := s.InWindow(tt.at); got != tt.want {
				t.Errorf("InWindow(%s) = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
}

func TestScheduleWeekdayFilteringAcrossMidnight(t *testing.T) {
	s, err := NewSchedule("offpeak", "22:00", "06:00", []string{"mon"}, "UTC")
	if err != nil {
		t.Fatalf("NewSchedule: %v", err)
	}
	// 2024-01-01 is Monday, 2024-01-02 Tuesday.
	monday := func(h, m int) time.Time {
		return time.Date(2024, 1, 1, h, m, 0, 0, time.UTC)
	}
	tuesday := func(h, m int) time.Time {
		return time.Date(2024, 1, 2, h, m, 0, 0, time.UTC)
	}
	sunday := func(h, m int) time.Time {
		return time.Date(2023, 12, 31, h, m, 0, 0, time.UTC)
	}
	tests := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"monday evening belongs to monday", monday(22, 0), true},
		{"tuesday early morning belongs to monday window", tuesday(2, 0), true},
		{"tuesday evening belongs to tuesday", tuesday(22, 0), false},
		{"monday early morning belongs to sunday window", monday(2, 0), false},
		{"sunday evening belongs to sunday", sunday(22, 0), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := s.InWindow(tt.at); got != tt.want {
				t.Errorf("InWindow(%s) = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
}

func TestScheduleTimezoneConversion(t *testing.T) {
	s, err := NewSchedule("offpeak", "22:00", "06:00", []string{"tuesday"}, "Asia/Bangkok")
	if err != nil {
		t.Fatalf("NewSchedule: %v", err)
	}
	// UTC Tuesday 16:30 is Bangkok Tuesday 23:30, inside Tuesday's evening window.
	inside := time.Date(2024, 1, 2, 16, 30, 0, 0, time.UTC)
	if !s.InWindow(inside) {
		t.Errorf("InWindow(%s UTC) = false, want true (Bangkok Tuesday 23:30)", inside)
	}
	// UTC Tuesday 10:00 is Bangkok Tuesday 17:00, outside the window.
	outside := time.Date(2024, 1, 2, 10, 0, 0, 0, time.UTC)
	if s.InWindow(outside) {
		t.Errorf("InWindow(%s UTC) = true, want false (Bangkok Tuesday 17:00)", outside)
	}
	// UTC Monday 23:00 is Bangkok Tuesday 06:00, the exclusive end boundary.
	end := time.Date(2024, 1, 1, 23, 0, 0, 0, time.UTC)
	if s.InWindow(end) {
		t.Errorf("InWindow(%s UTC) = true, want false (Bangkok Tuesday 06:00 end boundary)", end)
	}
}

func TestScheduleEmptyDaysMeansAllDays(t *testing.T) {
	day := time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC)
	offpeakAll := mustSchedule(t, "offpeak", "11:00", "13:00", nil, "UTC")
	if !offpeakAll.InWindow(day) {
		t.Error("nil days should mean all days")
	}
	overnightAll := mustSchedule(t, "offpeak", "22:00", "06:00", []string{}, "UTC")
	if !overnightAll.InWindow(time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)) {
		t.Error("empty days should mean all days, including overnight tail")
	}
}

func TestScheduleWeekdayFullNamesCaseInsensitive(t *testing.T) {
	s, err := NewSchedule("offpeak", "09:00", "17:00", []string{"Monday", "WEDNESDAY", "sat", "SUN"}, "UTC")
	if err != nil {
		t.Fatalf("NewSchedule: %v", err)
	}
	if !s.InWindow(time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC)) {
		t.Error("Monday should be accepted")
	}
	if !s.InWindow(time.Date(2024, 1, 3, 10, 0, 0, 0, time.UTC)) {
		t.Error("Wednesday should be accepted")
	}
	if s.InWindow(time.Date(2024, 1, 2, 10, 0, 0, 0, time.UTC)) {
		t.Error("Tuesday was not listed")
	}
}

func TestScheduleInvalidInputs(t *testing.T) {
	mustErr := func(t *testing.T, mode, start, end string, days []string, tz string) {
		t.Helper()
		if _, err := NewSchedule(mode, start, end, days, tz); err == nil {
			t.Errorf("NewSchedule(%q, %q, %q, %v, %q) succeeded, want error", mode, start, end, days, tz)
		}
	}
	mustErr(t, "", "22:00", "06:00", nil, "UTC")
	mustErr(t, "bogus", "22:00", "06:00", nil, "UTC")
	mustErr(t, "offpeak", "22:00", "22:00", nil, "UTC")
	mustErr(t, "offpeak", "24:00", "06:00", nil, "UTC")
	mustErr(t, "offpeak", "22:60", "06:00", nil, "UTC")
	mustErr(t, "offpeak", "22", "06:00", nil, "UTC")
	mustErr(t, "offpeak", "22:5", "06:00", nil, "UTC")
	mustErr(t, "offpeak", "abc", "06:00", nil, "UTC")
	mustErr(t, "offpeak", "22:00", "06:00", nil, "")
	mustErr(t, "offpeak", "22:00", "06:00", nil, "Mars/Olympus")
	mustErr(t, "offpeak", "22:00", "06:00", []string{"mon", "funday"}, "UTC")
	mustErr(t, "offpeak", "22:00", "06:00", []string{""}, "UTC")
}

func mustSchedule(t *testing.T, mode, start, end string, days []string, tz string) *Schedule {
	t.Helper()
	s, err := NewSchedule(mode, start, end, days, tz)
	if err != nil {
		t.Fatalf("NewSchedule(%q, %q, %q, %v, %q): %v", mode, start, end, days, tz, err)
	}
	return s
}
