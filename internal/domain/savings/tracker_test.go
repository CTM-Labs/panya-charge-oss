package savings

import (
	"testing"
)

func gridBusy() (func() float64, func() bool) {
	return func() float64 { return 5000 }, func() bool { return true }
}

func TestAttribution_GridSign(t *testing.T) {
	gridNow, gridFresh := gridBusy()
	tr := NewTracker(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

	tr.OnMeter("C1", 0) // register baseline: contributes nothing
	tr.OnMeter("C1", 1000)

	sess := tr.Session("C1")
	if sess.GridKWh != 1.0 {
		t.Errorf("GridKWh = %v, want 1.0 (grid busy → grid attribution)", sess.GridKWh)
	}
	if sess.SolarKWh != 0 {
		t.Errorf("SolarKWh = %v, want 0 (grid busy → grid attribution)", sess.SolarKWh)
	}
}

func TestAttribution_SolarWhenGridZeroAndFresh(t *testing.T) {
	tr := NewTracker(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"},
		func() float64 { return 0 }, func() bool { return true })

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 1000)

	sess := tr.Session("C1")
	if sess.SolarKWh != 1.0 {
		t.Errorf("SolarKWh = %v, want 1.0 (grid at 0 → solar attribution)", sess.SolarKWh)
	}
	if sess.GridKWh != 0 {
		t.Errorf("GridKWh = %v, want 0", sess.GridKWh)
	}
}

func TestAttribution_StaleGridCountsAsGrid(t *testing.T) {
	// Grid reads 0 but the reading is stale — cannot trust solar surplus.
	tr := NewTracker(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"},
		func() float64 { return 0 }, func() bool { return false })

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 2000)

	sess := tr.Session("C1")
	if sess.GridKWh != 2.0 {
		t.Errorf("GridKWh = %v, want 2.0 (stale grid → grid attribution)", sess.GridKWh)
	}
	if sess.SolarKWh != 0 {
		t.Errorf("SolarKWh = %v, want 0 (stale grid → grid attribution)", sess.SolarKWh)
	}
}

func TestRegisterReset_MidSession(t *testing.T) {
	gridNow, gridFresh := gridBusy()
	tr := NewTracker(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 5000) // 5 kWh
	tr.OnMeter("C1", 200)  // register reset → 200 Wh counts fresh
	tr.OnMeter("C1", 700)  // +500 Wh

	sess := tr.Session("C1")
	if sess.GridKWh != 5.7 {
		t.Errorf("GridKWh = %v, want 5.7 (reset register counted from 0)", sess.GridKWh)
	}
}

func TestSavingsMath(t *testing.T) {
	tr := NewTracker(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"},
		func() float64 { return 0 }, func() bool { return true })

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 2000) // 2 kWh solar

	sess := tr.Session("C1")
	want := 2.0 * (4.2 - 2.2)
	if sess.Savings != want {
		t.Errorf("Savings = %v, want %v (solar kWh × price spread)", sess.Savings, want)
	}
	if sess.Currency != "THB" {
		t.Errorf("Currency = %q, want THB", sess.Currency)
	}

	month := tr.Month()
	if month.Savings != want {
		t.Errorf("month Savings = %v, want %v", month.Savings, want)
	}
}

func TestSessionEnd_ResetsSessionNotMonth(t *testing.T) {
	gridNow, gridFresh := gridBusy()
	tr := NewTracker(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 1000)
	final := tr.OnSessionEnd("C1")
	if final.GridKWh != 1.0 {
		t.Errorf("finalized GridKWh = %v, want 1.0", final.GridKWh)
	}

	// The finished session stays reportable.
	if sess := tr.Session("C1"); sess.GridKWh != 1.0 {
		t.Errorf("Session after end = GridKWh %v, want 1.0 (last finished session)", sess.GridKWh)
	}

	// Month totals keep accumulating.
	if m := tr.Month(); m.GridKWh != 1.0 {
		t.Errorf("month GridKWh after session end = %v, want 1.0", m.GridKWh)
	}

	// A new session starts fresh: the register reset (100 < 1000) counts
	// from zero instead of producing a negative delta.
	tr.OnMeter("C1", 100)
	tr.OnMeter("C1", 600)
	if s := tr.Session("C1"); s.GridKWh != 0.6 {
		t.Errorf("new session GridKWh = %v, want 0.6", s.GridKWh)
	}
	if m := tr.Month(); m.GridKWh != 1.6 {
		t.Errorf("month GridKWh = %v, want 1.6 (both sessions)", m.GridKWh)
	}
}

func TestSessionEnd_LastSessionReported(t *testing.T) {
	gridNow, gridFresh := gridBusy()
	tr := NewTracker(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 2000)
	tr.OnSessionEnd("C1")

	if s := tr.Session("C1"); s.GridKWh != 2.0 {
		t.Errorf("Session after end = GridKWh %v, want 2.0 (last finished session)", s.GridKWh)
	}
}

func TestMonthRollover(t *testing.T) {
	gridNow, gridFresh := gridBusy()
	tr := NewTracker(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 1000)
	if m := tr.Month(); m.GridKWh != 1.0 {
		t.Fatalf("month GridKWh = %v, want 1.0 before rollover", m.GridKWh)
	}

	// Simulate the calendar month advancing past the stored month key.
	tr.mu.Lock()
	tr.monthKey = "2000-01"
	tr.mu.Unlock()

	if m := tr.Month(); m.GridKWh != 0 || m.SolarKWh != 0 {
		t.Errorf("month totals after rollover = %+v, want zero", m)
	}

	// Energy after rollover lands in the fresh month.
	tr.OnMeter("C1", 2000)
	if m := tr.Month(); m.GridKWh != 1.0 {
		t.Errorf("month GridKWh after rollover = %v, want 1.0", m.GridKWh)
	}
}

func TestIndependentChargers(t *testing.T) {
	tr := NewTracker(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"},
		func() float64 { return 0 }, func() bool { return true })

	// Cumulative registers per charger are independent.
	tr.OnMeter("C1", 0)
	tr.OnMeter("C2", 0)
	tr.OnMeter("C1", 1000)
	tr.OnMeter("C2", 500)

	if s := tr.Session("C1"); s.SolarKWh != 1.0 {
		t.Errorf("C1 SolarKWh = %v, want 1.0", s.SolarKWh)
	}
	if s := tr.Session("C2"); s.SolarKWh != 0.5 {
		t.Errorf("C2 SolarKWh = %v, want 0.5", s.SolarKWh)
	}
	if m := tr.Month(); m.SolarKWh != 1.5 {
		t.Errorf("month SolarKWh = %v, want 1.5", m.SolarKWh)
	}
}

func TestFirstSighting_SeedsRegisterWithoutAttributing(t *testing.T) {
	gridNow, gridFresh := gridBusy()
	tr := NewTracker(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

	// A used charger reports its lifetime-cumulative register on first contact.
	tr.OnMeter("C1", 4321000)
	sess := tr.Session("C1")
	if sess.GridKWh != 0 || sess.SolarKWh != 0 {
		t.Errorf("first sighting attributed energy: GridKWh=%v SolarKWh=%v, want 0 (lifetime register must be seeded, not counted)", sess.GridKWh, sess.SolarKWh)
	}

	tr.OnMeter("C1", 4322000)
	sess = tr.Session("C1")
	if sess.GridKWh != 1.0 {
		t.Errorf("GridKWh = %v, want 1.0 (only the delta after seeding counts)", sess.GridKWh)
	}
}
