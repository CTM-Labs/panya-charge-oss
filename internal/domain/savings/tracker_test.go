package savings

import (
	"math"
	"testing"
	"time"
)

func moneyClose(got, want float64) bool {
	return math.Abs(got-want) < 1e-9
}

func gridBusy() (func() float64, func() bool) {
	return func() float64 { return 5000 }, func() bool { return true }
}

func trackerAt(tariff Tariff, gridNow func() float64, gridFresh func() bool) *Tracker {
	return NewTracker(tariff, gridNow, gridFresh, func() time.Time {
		return time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	})
}

func bangkokTariff(t *testing.T) Tariff {
	t.Helper()
	tariff, err := NewTariff(4.20, 2.20, "THB", "Asia/Bangkok", []TariffWindow{
		{Start: "06:00", End: "22:00", PricePerKWh: 4.20},
		{Start: "22:00", End: "06:00", PricePerKWh: 2.80},
	})
	if err != nil {
		t.Fatalf("NewTariff: %v", err)
	}
	return tariff
}

func bangkokTime(hour int) time.Time {
	return time.Date(2026, 1, 15, hour, 0, 0, 0, time.FixedZone("ICT", 7*3600))
}

func TestAttribution_GridSign(t *testing.T) {
	gridNow, gridFresh := gridBusy()
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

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
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"},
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
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"},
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
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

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
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"},
		func() float64 { return 0 }, func() bool { return true })

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 2000) // 2 kWh solar at baseline rate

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
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 1000)
	final := tr.OnSessionEnd("C1", 1000)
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
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 2000)
	tr.OnSessionEnd("C1", 2000)

	if s := tr.Session("C1"); s.GridKWh != 2.0 {
		t.Errorf("Session after end = GridKWh %v, want 2.0 (last finished session)", s.GridKWh)
	}
}

func TestMonthRollover(t *testing.T) {
	tariff := bangkokTariff(t)
	now := bangkokTime(23) // offpeak window
	gridNow, gridFresh := gridBusy()
	tr := NewTracker(tariff, gridNow, gridFresh, func() time.Time { return now })

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 1000)
	if m := tr.Month(); m.GridKWh != 1.0 || !moneyClose(m.Savings, 1.4) {
		t.Fatalf("month before rollover = GridKWh %v Savings %v, want 1.0 and 1.4", m.GridKWh, m.Savings)
	}

	// Advance the calendar month past the stored month key.
	now = time.Date(2026, 2, 15, 23, 0, 0, 0, time.FixedZone("ICT", 7*3600))

	if m := tr.Month(); m.GridKWh != 0 || m.SolarKWh != 0 || m.Savings != 0 {
		t.Errorf("month totals after rollover = %+v, want zero", m)
	}

	// Energy after rollover lands in the fresh month.
	tr.OnMeter("C1", 2000)
	if m := tr.Month(); m.GridKWh != 1.0 || !moneyClose(m.Savings, 1.4) {
		t.Errorf("month after rollover = GridKWh %v Savings %v, want 1.0 and 1.4", m.GridKWh, m.Savings)
	}
}

func TestIndependentChargers(t *testing.T) {
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"},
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
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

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

func TestSessionStart_AttributesFirstMeterDelta(t *testing.T) {
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"},
		func() float64 { return -4140 }, func() bool { return true })

	// Transaction starts at 0 Wh; the first MeterValue reports the energy
	// delivered during the session. That delta must be attributed, not seeded.
	tr.OnSessionStart("C1", 0)
	tr.OnMeter("C1", 11040)

	sess := tr.Session("C1")
	if sess.SolarKWh != 11.04 {
		t.Errorf("SolarKWh = %v, want 11.04 (meterStart→first MeterValue delta)", sess.SolarKWh)
	}
	if !moneyClose(sess.Savings, 11.04*2.0) {
		t.Errorf("Session Savings = %v, want %v", sess.Savings, 11.04*2.0)
	}
}

func TestSessionStart_UsesLifetimeMeterStartAsBaseline(t *testing.T) {
	gridNow, gridFresh := gridBusy()
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

	tr.OnSessionStart("C1", 4321000)
	tr.OnMeter("C1", 4322000)

	if sess := tr.Session("C1"); sess.GridKWh != 1.0 {
		t.Errorf("GridKWh = %v, want 1.0 (first MeterValue delta from meterStart)", sess.GridKWh)
	}
}

func TestSessionEnd_AttributesMeterStopDelta(t *testing.T) {
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"},
		func() float64 { return -4140 }, func() bool { return true })

	tr.OnSessionStart("C1", 1000)
	tr.OnMeter("C1", 2000)               // 1 kWh attributed at first meter reading
	final := tr.OnSessionEnd("C1", 2500) // 0.5 kWh remaining to meterStop

	if final.SolarKWh != 1.5 {
		t.Errorf("finalized SolarKWh = %v, want 1.5", final.SolarKWh)
	}
	if !moneyClose(final.Savings, 1.5*2.0) {
		t.Errorf("finalized Savings = %v, want %v", final.Savings, 1.5*2.0)
	}
}

func TestSessionEnd_MeterStopAtLastReadingDoesNotDoubleCount(t *testing.T) {
	gridNow, gridFresh := gridBusy()
	tr := trackerAt(Tariff{GridPricePerKWh: 4.2, ExportPricePerKWh: 2.2, Currency: "THB"}, gridNow, gridFresh)

	tr.OnSessionStart("C1", 0)
	tr.OnMeter("C1", 1000)
	final := tr.OnSessionEnd("C1", 1000)

	if final.GridKWh != 1.0 {
		t.Errorf("finalized GridKWh = %v, want 1.0 (no extra energy at meterStop)", final.GridKWh)
	}
}

func TestTOU_SolarSavingsUseRateActiveAtChargeTime(t *testing.T) {
	now := bangkokTime(10) // peak window
	tr := NewTracker(bangkokTariff(t), func() float64 { return 0 }, func() bool { return true },
		func() time.Time { return now })

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 1000) // 1 kWh solar at peak 4.20 → saves 2.00
	now = bangkokTime(23)  // offpeak window
	tr.OnMeter("C1", 2000) // 1 kWh solar at offpeak 2.80 → saves 0.60

	sess := tr.Session("C1")
	if !moneyClose(sess.Savings, 2.60) {
		t.Errorf("Session Savings = %v, want 2.60 (peak solar 2.00 + offpeak solar 0.60)", sess.Savings)
	}
	if sess.Currency != "THB" {
		t.Errorf("Currency = %q, want THB", sess.Currency)
	}
	if month := tr.Month(); !moneyClose(month.Savings, 2.60) {
		t.Errorf("Month Savings = %v, want 2.60", month.Savings)
	}
}

func TestTOU_GridChargingOffpeakSavesAgainstBaseline(t *testing.T) {
	now := bangkokTime(23) // offpeak window price 2.80
	gridNow, gridFresh := gridBusy()
	tr := NewTracker(bangkokTariff(t), gridNow, gridFresh,
		func() time.Time { return now })

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 1000) // 1 kWh grid at 2.80 vs baseline 4.20 → saves 1.40

	sess := tr.Session("C1")
	if sess.GridKWh != 1.0 {
		t.Errorf("GridKWh = %v, want 1.0", sess.GridKWh)
	}
	if !moneyClose(sess.Savings, 1.40) {
		t.Errorf("Session Savings = %v, want 1.40 (grid kWh × peak-baseline spread)", sess.Savings)
	}
	if month := tr.Month(); !moneyClose(month.Savings, 1.40) {
		t.Errorf("Month Savings = %v, want 1.40", month.Savings)
	}
}

func TestTOU_GridChargingPeakSavesZero(t *testing.T) {
	now := bangkokTime(10) // peak window price equals baseline 4.20
	gridNow, gridFresh := gridBusy()
	tr := NewTracker(bangkokTariff(t), gridNow, gridFresh,
		func() time.Time { return now })

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 1000)

	sess := tr.Session("C1")
	if sess.GridKWh != 1.0 {
		t.Errorf("GridKWh = %v, want 1.0", sess.GridKWh)
	}
	if sess.Savings != 0 {
		t.Errorf("Session Savings = %v, want 0 (charging at baseline saves nothing)", sess.Savings)
	}
}

func TestTOU_SessionAndMonthIncludeSolarAndGrid(t *testing.T) {
	tariff, err := NewTariff(4.20, 2.20, "THB", "Asia/Bangkok", []TariffWindow{
		{Start: "22:00", End: "06:00", PricePerKWh: 2.80},
	})
	if err != nil {
		t.Fatalf("NewTariff: %v", err)
	}
	now := bangkokTime(23) // offpeak window
	gridW := 0.0
	tr := NewTracker(tariff, func() float64 { return gridW }, func() bool { return true },
		func() time.Time { return now })

	tr.OnMeter("C1", 0)
	tr.OnMeter("C1", 1000) // 1 kWh solar at 2.80 → saves 0.60
	gridW = 5000
	tr.OnMeter("C1", 2000) // 1 kWh grid at 2.80 vs baseline 4.20 → saves 1.40

	const want = 0.60 + 1.40
	sess := tr.Session("C1")
	if sess.SolarKWh != 1.0 || sess.GridKWh != 1.0 {
		t.Errorf("Session energy = solar %v grid %v, want 1.0 and 1.0", sess.SolarKWh, sess.GridKWh)
	}
	if !moneyClose(sess.Savings, want) {
		t.Errorf("Session Savings = %v, want %v", sess.Savings, want)
	}
	month := tr.Month()
	if month.SolarKWh != 1.0 || month.GridKWh != 1.0 {
		t.Errorf("Month energy = solar %v grid %v, want 1.0 and 1.0", month.SolarKWh, month.GridKWh)
	}
	if !moneyClose(month.Savings, want) {
		t.Errorf("Month Savings = %v, want %v", month.Savings, want)
	}
}
