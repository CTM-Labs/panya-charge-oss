// Package savings estimates the money saved by solar-charged energy.
// Pure Go — no I/O dependencies.
//
// Attribution rule: a meter delta counts as solar energy when the grid is
// drawing zero or exporting (grid power <= 0) AND the grid reading is fresh;
// otherwise it counts as grid energy. Savings per kWh = grid retail price −
// solar export (buyback) price: every solar kWh avoids buying one at retail
// but forgoes selling it back.
package savings

import (
	"sync"
	"time"
)

// Tariff holds the electricity prices used for savings estimation.
type Tariff struct {
	GridPricePerKWh   float64
	ExportPricePerKWh float64
	Currency          string
}

// Totals holds attributed energy and the money saved on the solar part.
type Totals struct {
	SolarKWh float64
	GridKWh  float64
	Savings  float64
	Currency string
}

// Tracker attributes cumulative meter registers to solar vs grid energy,
// per charging session and per calendar month. All values are in-memory:
// they reset on restart, and month totals reset each calendar month.
type Tracker struct {
	tariff Tariff

	lastRegisterWh map[string]float64
	session        map[string]Totals // keyed by chargerID
	lastSession    map[string]Totals // finalized sessions, kept for reporting
	month          Totals
	monthKey       string

	mu sync.Mutex

	gridNow   func() float64
	gridFresh func() bool
}

// NewTracker returns a Tracker using tariff for savings math. gridNow returns
// current grid power in watts (negative = exporting); gridFresh reports
// whether that reading is current.
func NewTracker(tariff Tariff, gridNow func() float64, gridFresh func() bool) *Tracker {
	return &Tracker{
		tariff:         tariff,
		lastRegisterWh: make(map[string]float64),
		session:        make(map[string]Totals),
		lastSession:    make(map[string]Totals),
		monthKey:       currentMonthKey(),
		gridNow:        gridNow,
		gridFresh:      gridFresh,
	}
}

// OnMeter records a cumulative meter register reading (Wh) for a charger.
// The delta since the last register is attributed to solar or grid and added
// to the charger's session totals and the month totals.
func (t *Tracker) OnMeter(chargerID string, registerWh float64) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.rolloverIfNeeded()

	last, seen := t.lastRegisterWh[chargerID]
	if !seen {
		// First sighting: the register may hold the charger's lifetime energy,
		// so seed it without attributing anything.
		t.lastRegisterWh[chargerID] = registerWh
		return
	}
	delta := registerWh - last
	if registerWh < last {
		// Register went backwards: new session or register reset — the
		// whole register counts as new energy.
		delta = registerWh
	}
	t.lastRegisterWh[chargerID] = registerWh
	if delta <= 0 {
		return
	}

	kWh := delta / 1000.0
	isSolar := t.gridNow() <= 0 && t.gridFresh()

	sess := t.session[chargerID]
	if isSolar {
		sess.SolarKWh += kWh
		t.month.SolarKWh += kWh
	} else {
		sess.GridKWh += kWh
		t.month.GridKWh += kWh
	}
	sess.Currency = t.tariff.Currency
	t.session[chargerID] = sess
}

// OnSessionEnd finalizes the charger's session totals and resets its session
// entry. Month totals keep accumulating. Returns the finalized session
// (zero value if the charger had no recorded energy).
func (t *Tracker) OnSessionEnd(chargerID string) Totals {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.rolloverIfNeeded()

	sess := t.session[chargerID]
	delete(t.session, chargerID)
	if sess.SolarKWh > 0 || sess.GridKWh > 0 {
		t.lastSession[chargerID] = sess
	}
	return t.withSavings(sess)
}

// Session returns the charger's active session totals, or the last finished
// one if no session is active.
func (t *Tracker) Session(chargerID string) Totals {
	t.mu.Lock()
	defer t.mu.Unlock()

	sess := t.session[chargerID]
	if sess.SolarKWh == 0 && sess.GridKWh == 0 {
		sess = t.lastSession[chargerID]
	}
	return t.withSavings(sess)
}

// Month returns the current calendar month's totals.
func (t *Tracker) Month() Totals {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.rolloverIfNeeded()
	return t.withSavings(t.month)
}

// withSavings applies the publish-side savings math: a solar kWh avoids
// buying one at retail but forgoes the export price it could have earned.
func (t *Tracker) withSavings(tot Totals) Totals {
	tot.Savings = tot.SolarKWh * (t.tariff.GridPricePerKWh - t.tariff.ExportPricePerKWh)
	tot.Currency = t.tariff.Currency
	return tot
}

// rolloverIfNeeded resets month totals when the calendar month changed.
// Caller must hold t.mu.
func (t *Tracker) rolloverIfNeeded() {
	key := currentMonthKey()
	if key != t.monthKey {
		t.monthKey = key
		t.month = Totals{}
	}
}

func currentMonthKey() string {
	return time.Now().Format("2006-01")
}
