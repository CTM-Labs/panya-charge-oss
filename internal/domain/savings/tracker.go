// Package savings estimates the money saved by charging, attributing meter
// deltas to solar or grid energy and pricing them with the tariff active at
// the time of charging.
//
// Attribution rule: a meter delta counts as solar energy when the grid is
// drawing zero or exporting (grid power <= 0) AND the grid reading is fresh;
// otherwise it counts as grid energy.
//
// Savings rule:
//   - Solar kWh saves the avoided grid import minus the forgone export:
//     solar kWh × (active grid rate − export price).
//   - Grid kWh is measured against the baseline/default grid price:
//     grid kWh × (baseline grid price − active grid rate). Charging in a
//     cheaper tariff window saves money; charging at the baseline saves zero.
package savings

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/CTM-Labs/panya-charge-oss/internal/domain/smartcharging"
)

// TariffWindow is a time-of-day window with its own grid price. Start is
// inclusive and end is exclusive. When start is later than end the window
// crosses midnight.
type TariffWindow struct {
	Start       string
	End         string
	PricePerKWh float64
}

type tariffWindow struct {
	startMin    int
	endMin      int
	pricePerKWh float64
}

// Tariff holds the electricity prices used for savings estimation. GridPricePerKWh
// is both the rate outside every configured window and the baseline for grid
// charging savings.
type Tariff struct {
	GridPricePerKWh   float64
	ExportPricePerKWh float64
	Currency          string

	loc     *time.Location
	windows []tariffWindow
}

// NewTariff parses tariff windows and validates the tariff. Windows use the
// configured schedule timezone. Windows are checked in order; the first match
// wins and times outside every window use GridPricePerKWh.
func NewTariff(gridPricePerKWh, exportPricePerKWh float64, currency, timezone string, windows []TariffWindow) (Tariff, error) {
	if gridPricePerKWh < 0 || exportPricePerKWh < 0 {
		return Tariff{}, fmt.Errorf("tariff prices must be >= 0, got grid %f export %f", gridPricePerKWh, exportPricePerKWh)
	}
	if currency == "" {
		return Tariff{}, fmt.Errorf("currency must not be empty")
	}

	var loc *time.Location
	tz := strings.TrimSpace(timezone)
	if tz != "" {
		l, err := time.LoadLocation(tz)
		if err == nil {
			loc = l
		} else if len(windows) > 0 {
			return Tariff{}, fmt.Errorf("invalid schedule timezone %q for tariff windows: %w", tz, err)
		}
	}

	parsed := make([]tariffWindow, 0, len(windows))
	for i, w := range windows {
		startMin, err := smartcharging.ParseMinutesOfDay(w.Start)
		if err != nil {
			return Tariff{}, fmt.Errorf("tariff window %d start: %w", i+1, err)
		}
		endMin, err := smartcharging.ParseMinutesOfDay(w.End)
		if err != nil {
			return Tariff{}, fmt.Errorf("tariff window %d end: %w", i+1, err)
		}
		if startMin == endMin {
			return Tariff{}, fmt.Errorf("tariff window %d start %q and end %q must differ", i+1, w.Start, w.End)
		}
		if w.PricePerKWh < 0 {
			return Tariff{}, fmt.Errorf("tariff window %d price must be >= 0, got %f", i+1, w.PricePerKWh)
		}
		parsed = append(parsed, tariffWindow{startMin: startMin, endMin: endMin, pricePerKWh: w.PricePerKWh})
	}
	if len(parsed) > 0 && loc == nil {
		return Tariff{}, fmt.Errorf("charging.schedule.timezone is required for tariff windows")
	}

	return Tariff{
		GridPricePerKWh:   gridPricePerKWh,
		ExportPricePerKWh: exportPricePerKWh,
		Currency:          currency,
		loc:               loc,
		windows:           parsed,
	}, nil
}

// GridPriceAt returns the grid price active at t, falling back to the baseline
// grid price outside every window.
func (t Tariff) GridPriceAt(at time.Time) float64 {
	if len(t.windows) == 0 {
		return t.GridPricePerKWh
	}
	loc := at
	if t.loc != nil {
		loc = at.In(t.loc)
	}
	minute := loc.Hour()*60 + loc.Minute()
	for _, w := range t.windows {
		if w.inWindow(minute) {
			return w.pricePerKWh
		}
	}
	return t.GridPricePerKWh
}

func (w tariffWindow) inWindow(minute int) bool {
	if w.startMin < w.endMin {
		return minute >= w.startMin && minute < w.endMin
	}
	return minute >= w.startMin || minute < w.endMin
}

// Totals holds attributed energy and the money saved on all charging.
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
	session        map[string]Totals
	lastSession    map[string]Totals // finalized sessions, kept for reporting
	month          Totals
	monthKey       string

	mu sync.Mutex

	gridNow   func() float64
	gridFresh func() bool
	now       func() time.Time
}

// NewTracker returns a Tracker using tariff for savings math. gridNow returns
// current grid power in watts (negative = exporting); gridFresh reports
// whether that reading is current; now returns the charge time used for tariff
// windows and month rollover.
func NewTracker(tariff Tariff, gridNow func() float64, gridFresh func() bool, now func() time.Time) *Tracker {
	if now == nil {
		now = time.Now
	}
	t := &Tracker{
		tariff:         tariff,
		lastRegisterWh: make(map[string]float64),
		session:        make(map[string]Totals),
		lastSession:    make(map[string]Totals),
		gridNow:        gridNow,
		gridFresh:      gridFresh,
		now:            now,
	}
	t.monthKey = t.monthKeyAt(now())
	return t
}

// OnSessionStart seeds the charger register with the transaction's starting
// meter value, so the first MeterValue delta is attributed to the session
// instead of discarded as a lifetime register.
func (t *Tracker) OnSessionStart(chargerID string, meterStartWh float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lastRegisterWh[chargerID] = meterStartWh
}

// OnMeter records a cumulative meter register reading (Wh) for a charger.
// The delta since the last register is attributed to solar or grid and added
// to the charger's session totals and the month totals.
func (t *Tracker) OnMeter(chargerID string, registerWh float64) {
	t.mu.Lock()
	defer t.mu.Unlock()

	at := t.now()
	t.rolloverLocked(at)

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
	t.attributeLocked(chargerID, delta, at)
}

// OnSessionEnd attributes any energy between the last meter reading and the
// transaction's meterStop, then finalizes the charger's session totals and
// resets its session entry. Month totals keep accumulating. Returns the
// finalized session (zero value if the charger had no recorded energy).
func (t *Tracker) OnSessionEnd(chargerID string, meterStopWh float64) Totals {
	t.mu.Lock()
	defer t.mu.Unlock()

	at := t.now()
	t.rolloverLocked(at)

	if last, seen := t.lastRegisterWh[chargerID]; seen {
		delta := meterStopWh - last
		if meterStopWh < last {
			delta = meterStopWh
		}
		t.lastRegisterWh[chargerID] = meterStopWh
		t.attributeLocked(chargerID, delta, at)
	}

	sess := t.session[chargerID]
	delete(t.session, chargerID)
	if sess.SolarKWh > 0 || sess.GridKWh > 0 {
		t.lastSession[chargerID] = sess
	}
	return t.withCurrency(sess)
}

// Caller must hold t.mu.
func (t *Tracker) attributeLocked(chargerID string, deltaWh float64, at time.Time) {
	if deltaWh <= 0 {
		return
	}

	kWh := deltaWh / 1000.0
	isSolar := t.gridNow() <= 0 && t.gridFresh()
	rate := t.tariff.GridPriceAt(at)

	sess := t.session[chargerID]
	var savings float64
	if isSolar {
		sess.SolarKWh += kWh
		t.month.SolarKWh += kWh
		savings = kWh * (rate - t.tariff.ExportPricePerKWh)
	} else {
		sess.GridKWh += kWh
		t.month.GridKWh += kWh
		savings = kWh * (t.tariff.GridPricePerKWh - rate)
	}
	sess.Savings += savings
	t.month.Savings += savings
	sess.Currency = t.tariff.Currency
	t.session[chargerID] = sess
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
	return t.withCurrency(sess)
}

// Month returns the current calendar month's totals.
func (t *Tracker) Month() Totals {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.rolloverLocked(t.now())
	return t.withCurrency(t.month)
}

func (t *Tracker) withCurrency(tot Totals) Totals {
	tot.Currency = t.tariff.Currency
	return tot
}

// Caller must hold t.mu.
func (t *Tracker) rolloverLocked(at time.Time) {
	key := t.monthKeyAt(at)
	if key != t.monthKey {
		t.monthKey = key
		t.month = Totals{}
	}
}

func (t *Tracker) monthKeyAt(at time.Time) string {
	if t.tariff.loc != nil {
		at = at.In(t.tariff.loc)
	}
	return at.Format("2006-01")
}
