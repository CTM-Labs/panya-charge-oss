# Home Assistant Integration Guide

This guide walks through connecting an OCPP 1.6-J compatible EV charger to
Home Assistant via the `panya-charge-oss` app.

## Architecture

```
Charger ──OCPP 1.6-J WebSocket──→ Panya Charge OSS app ──MQTT──→ Home Assistant
                                          ↑                            
                               Supervisor API (entity polling)
                                          ↓
                              Grid/Solar/Consumption sensors
```

The app acts as a CSMS (Central System Management System). It speaks OCPP
to the charger and MQTT to Home Assistant. Charger entities are discovered
automatically via MQTT Discovery. Energy sensors are read directly via the
Supervisor API — no bridge automations needed.

---

## Prerequisites

| Requirement | Details |
|-------------|---------|
| Home Assistant | 2024.x or newer (MQTT Discovery support) |
| MQTT Broker | Mosquitto broker app (recommended) or external broker |
| OCPP 1.6-J Charger | Target: ABB Terra AC (owner-tested on one real charger at home; also simulator/automated tests). Other chargers unverified — please share results in [GitHub issues](https://github.com/CTM-Labs/panya-charge-oss/issues) |
| Network | Charger must reach HA on port 8887 (TCP) |

### 1. Install the App

See the **[Install Guide](add-on-install.md)** for step-by-step installation.

Quick version:
1. **Settings → Apps → Install app → Menu → Repositories**
2. Add: `https://github.com/CTM-Labs/panya-charge-oss`
3. Install **Panya Charge OSS**
4. Set charging parameters and energy entity IDs in the Configuration tab
5. Start the app

The app auto-discovers the MQTT broker via the Supervisor API — no manual broker config needed.

### 2. Point Your Charger at the CSMS

In your charger's web interface or configuration menu, set the OCPP backend URL:

```
ws://<ha-ip>:8887/{ws}
```

- Use your Home Assistant host's LAN IP address
- The `/{ws}` path suffix is **required**
- Set a charger identity (usually the serial number) — this becomes `<id>` in all MQTT topics

For the **ABB Terra AC** specifically:
- Firmware ≥ 1.8.32 required for OCPP 1.6-J
- Menu: **Settings → Backend → OCPP URL**
- Set the charge point ID in the same menu

### 3. Verify the Charger Connected

Check the app logs (Configuration tab → Log). You should see:

```
INFO boot notification charger_id=ABB-001243 model=Terra-AC firmware=1.8.32
INFO mqtt discovery published charger_id=ABB-001243
```

### 4. Verify Entities in Home Assistant

Once `BootNotification` fires, the app publishes MQTT Discovery payloads.
Home Assistant picks these up within a few seconds.

1. Go to **Settings → Devices & Services → MQTT**
2. You should see a device matching your charger (named by manufacturer + model)
3. Click into it — you should see the entities listed below

If entities don't appear:
- Confirm MQTT is integrated in HA (**Settings → Devices & Services** — look for "MQTT")
- Check the discovery topic in the MQTT integration's "Listening to a topic" debugger:
  ```
  panya/homeassistant/#  (if base_topic is "panya")
  ```
- The CSMS publishes discovery payloads as **retained** messages, so restarting HA will re-trigger discovery

---

## Entities

The charger appears as a single **device** in Home Assistant, with the
following entities grouped under it.

### Primary Entities (device dashboard)

| Entity | Type | Unit | Description |
|--------|------|------|-------------|
| Status | sensor | — | Connector status: `Available`, `Preparing`, `Charging`, `SuspendedEV`, `SuspendedEVSE`, `Finishing`, `Faulted` |
| Charging Power | sensor | kW | Instantaneous charging power (3 decimals) |
| Session Energy | sensor | kWh | Cumulative charging energy — Energy Dashboard compatible |
| Grid Power | sensor | W | Grid net power (negative = exporting to grid) |
| Solar Power | sensor | W | Solar production *(only if `solar_entity_id` configured)* |
| Home Consumption | sensor | W | Whole-home consumption *(only if `consumption_entity_id` configured)* |

### Configuration Entities (under "Configuration" section)

| Entity | Type | Range | Description |
|--------|------|-------|-------------|
| Charging Current | number | `min_amps` – `max_amps` | Slider to set the active current limit |
| Charging | switch | — | Start / stop the charging session |
| Charging Mode | select | `auto` / `manual` | `manual` exempts the charger from smart charging |
| Solar Threshold | number | 0 – 10000 W | Solar gate threshold. One shared value for all chargers (see Smart Charging Setup) |

All entities use the `charge/<id>/online` topic as availability — HA marks
the device as unavailable when the charger disconnects from the CSMS.

---

## Energy Dashboard

The **Session Energy** sensor has `state_class: total_increasing`, making it
compatible with HA's Energy Dashboard.

To add your charger's energy consumption to the dashboard:

1. Go to **Settings → Energy**
2. Under **Electricity grid**, click **Add consumption**
3. Select the charger's **Session Energy** sensor
4. (Optional) Under **Solar production**, add your solar production sensor for net calculation

This gives you per-charger energy usage alongside your home's overall consumption.

---

## Smart Charging Setup

`panya-charge-oss` adjusts charging current based on power surplus. The app
reads energy entities directly via the Supervisor API every 10 seconds — no
MQTT bridge automations needed.

### Configuration

In the app Configuration tab, set these fields:

| Field | What to enter |
|-------|---------------|
| `solar_entity_id` | Your solar production sensor (e.g. `sensor.enphase_envoy_current_power_production`) |
| `consumption_entity_id` | Your whole-home consumption sensor (e.g. `sensor.enphase_envoy_home_power_consumption`) |
| `grid_entity_id` | Your grid power sensor (e.g. `sensor.grid_power`). Positive = importing, negative = exporting |
| `forecast_entity_id` | Optional solar power forecast sensor (e.g. `sensor.solcast_pv_forecast_power_now` or `sensor.power_production_now`) |
| `forecast_attribute` | Optional numeric attribute on the forecast entity to use instead of entity state (e.g. Solcast `estimate10`). Falls back to entity state when missing |

### Strategy Selection

| What you have | What to set |
|---|---|
| Solar + consumption sensors | `solar_entity_id` + `consumption_entity_id` (recommended — most accurate) |
| Solar + consumption + forecast | Set all three — forecast is used only while live solar is unavailable or stale |
| Grid power sensor only | `grid_entity_id` (simplest) |
| All sensors | Set all — controller cross-validates live solar and consumption |

When solar + consumption are both set, the controller calculates surplus as
`solar − consumption`. If live solar is unavailable or stale and
`forecast_entity_id` is set, it falls back to `forecast − consumption`. Setting
`forecast_attribute` to a numeric attribute such as Solcast `estimate10` uses
that attribute instead of the entity state, falling back to entity state when
the attribute is missing. Conservative estimates reduce grid draw risk but can
undercharge on normal days. This fallback still requires
`consumption_entity_id`; otherwise the controller uses grid power. Forecast
solar power is a prediction, so keep live solar metering as the primary input
when it is available. If only grid is set, it uses the grid sign directly.

### Common Entity IDs

Verify your entity IDs in **Developer Tools → States**. Common patterns:

| Integration | Solar Sensor | Consumption Sensor | Grid Sensor |
|---|---|---|---|
| Enphase Envoy | `sensor.enphase_envoy_current_power_production` | `sensor.enphase_envoy_home_power_consumption` | `sensor.enphase_envoy_grid_power` |
| SolarEdge | `sensor.solaredge_production_pwr` | *(none)* | `sensor.solaredge_net_energy_meter_watts` |
| P1 Meter (DSMR) | *(none)* | *(none)* | `sensor.utility_meter_grid_power` |
| Shelly 3EM | `sensor.shelly_em_xxx_channel_0_power` | *(varies)* | *(varies)* |
| Fronius | `sensor.fronius_smart_meter_power_active_phase_1` | *(none)* | `sensor.fronius_smart_meter_power` |

> **Note**: Entity names vary by configuration and HA version. Check your actual
> entities in HA Developer Tools.

See the [Enphase Envoy Integration Guide](enphase-integration.md) for a detailed walkthrough.

### How the Controller Responds

- **Surplus available** → increases charging current (up to `max_amps`)
- **Drawing from grid** → decreases current (down to `min_amps`)
- **No fresh data for 60s** → falls back to `min_amps` (6A) as a safe state
- **Start/stop commands** → 180-second contactor cooldown enforced to prevent hardware damage

### Phases and Voltage

The current limit is `floor(surplus W / (phases × voltage))`. Set both in the add-on
Configuration tab (`phases`, `voltage`, defaults `1` and `230`) or with
`PANYA_CHARGING_PHASES` and `PANYA_CHARGING_VOLTAGE`.

Set `phases` to the number of phases the car charges on, not the number the charger is
wired for. A car with a single-phase onboard charger draws from one phase even on a
three-phase wallbox, so it needs `phases: 1`. A car that charges on three phases needs
`phases: 3`.

A `phases` value below the car's real phase count makes the limit too high and the car
imports from the grid. A value above it makes the limit too low and wastes surplus.
Check the car before you raise the value.

`voltage` is the phase-to-neutral voltage: 230 V in Europe, 120 V in North America. Do
not use the line-to-line voltage (400 V in Europe).

> **The consumption sensor must exclude the EV.** The controller computes surplus as
> `solar − consumption`, so the consumption entity must report house load only. If it
> includes the car's charging power, the surplus reads low and the limit drops. In that
> case leave `consumption_entity_id` empty and set only `grid_entity_id`: the grid
> reading already nets the car out.

### Solar Gate

The solar gate stops charging when solar production drops below a threshold,
and resumes when production recovers. Set the threshold in watts with the
`solar_threshold_w` app option, or at runtime with the **Solar Threshold**
number entity on any charger. A value of `0` disables the gate: charging is
then allowed regardless of solar production.

The threshold is one value shared by all chargers. Editing it on one charger
updates every charger's entity, and each charger publishes the current value
when it reconnects, so the entity survives restarts.

The gate debounces to protect the contactor: charging stops after solar stays
below the threshold for 3 controller ticks (about 30 seconds) and resumes
after it stays above for 2 ticks (about 20 seconds). The controller polls
every 10 seconds.

The gate marks a charger as stopped only after the charger accepted the stop.
A stop refused by the contactor cooldown is retried on the next tick and
logged. The gate stops any charge that starts while the gate is closed, and
it restarts only the charges it stopped.

### Low Surplus Action

When the surplus stays below `min_amps` for 3 controller ticks (about 30
seconds), the controller clamps the charge to `min_amps`. The
`low_surplus_action` option decides what happens then:

- `min_amps` (default) keeps the charge running at `min_amps`.
- `stop` stops the transaction. When the surplus can carry `min_amps` again
  for 2 ticks (about 20 seconds), the controller starts a new transaction.

The contactor cooldown applies to every stop and restart. A stop or restart
refused by the cooldown is retried on the next tick and logged. The controller
polls every 10 seconds. A refused stop is retried on every tick while the
condition lasts.

Start the charge from Home Assistant in these cases:

- The controller logged a failed restart. Only a restart refused by the
  cooldown is retried.
- The vehicle went to sleep after the stop. A restart creates a new
  transaction, and a sleeping vehicle may not wake up for it.
- You restarted the add-on. The controller keeps its list of stopped chargers
  in memory, so the restart forgot them.

With `stop`, use a consumption sensor that excludes the charger's own load.
If the sensor includes the charger, the surplus drops as the car charges. The
charge then cycles between stopped and charging whenever the true surplus is
between `min_amps` and twice `min_amps` in watts. At 230 V and 6 A that is
1380 W to 2760 W. The cooldown limits the cycle to once per
`contactor_cooldown_sec`.

### Scheduled Charging

Scheduled charging windows add time-of-day rules on top of solar charging.
Enable them with `schedule_enabled` and set an explicit IANA timezone with
`schedule_timezone` (for example `Asia/Bangkok`). The timezone is required
when the schedule is enabled so overnight windows and weekday filters use
local time rather than UTC.

Set `schedule_start` and `schedule_end` as `HH:MM`. Start is inclusive and end
is exclusive. If start is later than end the window crosses midnight and is
anchored to the weekday it starts on. For example `start: "22:00"`,
`end: "06:00"` with `schedule_days: [mon]` covers Monday 22:00 through
Tuesday 06:00, including Tuesday's early-morning hours.

`schedule_days` is a comma-separated list of weekday names. Three-letter and
full names are accepted in any case (`mon`/`Monday` through `sun`/`Sunday`).
Leave it empty to allow every day.

`schedule_amps` is the current limit applied inside the window. A value of `0`
uses `max_amps`. Inside the window the controller forces this limit regardless
of solar production or grid readings.

Two modes are available:

- `offpeak` stops charging outside the window, including transactions started
  outside the window, and resumes stopped charges inside the window.
- `solar_offpeak` charges at `schedule_amps` inside the window and leaves
  charging outside the window to the normal solar surplus, solar gate and
  low-surplus behaviour. It does not schedule-stop transactions outside the
  window.

The safety rules still apply. Stale energy data reverts chargers to safe amps
first, before the schedule runs. The contactor cooldown applies to schedule
stops and resumes: a stop or resume refused by the cooldown is retried on the
next tick. Manual overrides skip the charger in both modes, inside and outside
the window.

---

## Vendor-Specific Guides

- [Enphase Envoy Integration](enphase-integration.md) — Enphase solar setup for smart charging

---

## Manual Control

You can control the charger manually via the HA UI entities, or directly
via MQTT topics.

### From the HA UI

- Toggle **Charging** switch to start/stop
- Move the **Charging Current** slider to change the active current limit

### From MQTT

```bash
# Set current limit to 16A for all chargers
mosquitto_pub -h <broker> -t "panya/charge/command/set_amps" -m "16"

# Start charging
mosquitto_pub -h <broker> -t "panya/charge/command/state" -m "start"

# Stop charging
mosquitto_pub -h <broker> -t "panya/charge/command/state" -m "stop"

# Control a specific charger (by ID)
mosquitto_pub -h <broker> -t "panya/charge/ABB-001243/command/set_amps" -m "10"
mosquitto_pub -h <broker> -t "panya/charge/ABB-001243/command/state" -m "start"
```

---

## Example Dashboard Card

Here's a YAML dashboard card for your charger. Replace `ABB-001243` with your
charger ID and entity IDs as shown in HA.

```yaml
type: vertical-stack
title: EV Charger
cards:
  - type: glance
    entities:
      - entity: sensor.abb_001243_status
        name: Status
      - entity: binary_sensor.abb_001243_online
        name: Online
  - type: entities
    entities:
      - entity: sensor.abb_001243_charging_power
        name: Power
      - entity: sensor.abb_001243_session_energy
        name: Session Energy
      - type: divider
      - entity: number.abb_001243_charging_current
        name: Current Limit
      - entity: switch.abb_001243_charging
        name: Charging
```

---

## Troubleshooting

### Charger doesn't connect to CSMS

| Check | How |
|-------|-----|
| OCPP URL format | Must be `ws://<ip>:8887/{ws}` — the `/{ws}` suffix is required |
| Port reachable | `telnet <csms-ip> 8887` from the charger's network |
| CSMS logs | Set `log_level: debug` and look for WebSocket handshake errors |
| Charger firmware | ABB Terra AC needs ≥ 1.8.32 for OCPP 1.6-J |

### Entities don't appear in HA

| Check | How |
|-------|-----|
| MQTT integration active | **Settings → Devices & Services** — look for "MQTT" with no errors |
| Broker connectivity | CSMS logs should show `mqtt subscriber connected` |
| Discovery topic | Use the MQTT integration's "Listen to topic" tool on `panya/homeassistant/#` |
| Retained messages | Discovery payloads are retained — restart HA to re-trigger discovery |

### Smart charging isn't adjusting

| Check | How |
|-------|-----|
| Grid data flowing | Monitor `panya/grid/power` — should update every few seconds |
| Data staleness | If no grid data for 60s, controller reverts to 6A (safe state) |
| Contactor cooldown | After start/stop, 180-second lockout prevents further commands |
| Log level | Set to `debug` to see controller decisions in logs |

### `SetChargingProfile` rejected by charger

- Use `TxDefaultProfile` (not `ChargePointMaxProfile`) — the CSMS handles this automatically
- For ABB Terra AC: use stack level 1 (max-1, working around a known firmware bug)
- Relative 0-100 kind, startPeriod = 0, limit > 0 — all handled by the CSMS

---

## Further Reading

- [MQTT Discovery specification](https://www.home-assistant.io/integrations/mqtt/#mqtt-discovery)
- [HA Energy Dashboard](https://www.home-assistant.io/docs/energy/)
- [OCPP 1.6-J specification](https://openchargealliance.org/downloads/)
- [Development guide](development.md) — architecture, testing, debugging
- [OCPP compatibility notes](ocpp-compatibility.md) — charger-specific quirks
