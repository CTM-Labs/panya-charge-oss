# panya-charge-oss

[![License: Apache 2.0](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.25-00ADD8.svg)](https://go.dev)
[![OCPP](https://img.shields.io/badge/OCPP-1.6--J-green.svg)](https://openchargealliance.org/)

> ⚠️ **Alpha.** The author runs this CSMS at home with an ABB Terra AC
> (owner-tested on one real charger), and it is covered by simulator and
> automated tests. Compatibility with other chargers is not verified — if you
> try it with another charger, please share your results in
> [GitHub issues](https://github.com/CTM-Labs/panya-charge-oss/issues).
> Use at your own risk. See [Target Hardware](docs/hardware/abb-terra-ac.md)
> for details.

Open-source OCPP 1.6-J protocol bridge for EV chargers. Connects an OCPP 1.6-J compatible charger to Home Assistant, enabling smart charging with solar surplus optimization.

Thai documentation: [Thai README](README.th.md) and [Thai install guide](docs/add-on-install.th.md).

## What It Does

- **OCPP 1.6-J CSMS** — WebSocket server for EV charger connectivity
- **Home Assistant** — Auto-discovers charger entities via MQTT Discovery
- **Smart Charging** — Adjusts charging current based on solar surplus, reading grid/solar/consumption entities directly via the HA Supervisor API
- **Safety** — 180s contactor cooldown, 6A fallback on data staleness

See the [OCPP compatibility reference](docs/ocpp-compatibility.md) for the supported message set.

## Install

Install from the Home Assistant app store:

[![Add app repository to My Home Assistant](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2FCTM-Labs%2Fpanya-charge-oss)

1. Go to **Settings → Apps → Install app → Menu → Repositories**
2. Add: `https://github.com/CTM-Labs/panya-charge-oss`
3. Click **Panya Charge OSS** → **Install**
4. Configure charging parameters and energy entity IDs in the app Configuration tab
5. Set your charger's OCPP URL to `ws://<HA-IP>:8887/{ws}`

See **[Install Guide](docs/add-on-install.md)** for full details and troubleshooting.

## Status Page

The app serves a read-only status page via HA ingress — click **Open Web UI** on the app page. Shows runtime information: OCPP URL, MQTT connection state, connected chargers, smart charging readings, and configured energy entity IDs.

![Web UI status page showing the OCPP URL, MQTT connection, a connected demo charger, smart charging readings, and configured energy entity IDs (demo data)](docs/images/webui-status-v041.png)

Each charger appears in Home Assistant as a device with its sensors and controls, discovered automatically via MQTT:

![Home Assistant device page for a demo charger, showing device info, sensors, and charging controls (demo data)](docs/images/ha-device-page.png)

## Smart Charging Setup

In the app Configuration tab, set the energy entity IDs for your solar/grid/consumption sensors:

- **grid_entity_id** — e.g. `sensor.grid_power` (negative = surplus/exporting)
- **solar_entity_id** — e.g. `sensor.enphase_envoy_current_power_production`
- **consumption_entity_id** — e.g. `sensor.home_power_consumption`
- **forecast_entity_id** — optional solar power forecast sensor, e.g. `sensor.solcast_pv_forecast_power_now`, used only as a fallback when live solar is unavailable or stale and consumption data is available
- **forecast_attribute** — optional numeric attribute on the forecast entity, e.g. Solcast `estimate10`, used instead of entity state; missing attributes fall back to entity state. Conservative estimates reduce grid draw risk but can undercharge on normal days

Smart charging activates when grid power goes negative (surplus). If no entity IDs are configured, smart charging is disabled gracefully. See **[Enphase Integration Guide](docs/enphase-integration.md)** for details.

The solar gate adds an on/off rule on top: charging stops while solar production stays below `solar_threshold_w` (default `0`, gate disabled). Set it in the app Configuration tab or on the **Solar Threshold** entity in HA. The threshold is one shared value for all chargers. See **[Home Assistant Guide](docs/home-assistant.md)**.

Scheduled charging windows add time-of-day rules. Enable `schedule_enabled` with an explicit IANA `schedule_timezone`, a `schedule_start`/`schedule_end` HH:MM window (start inclusive, end exclusive; overnight windows are anchored to the start weekday), optional `schedule_days`, and `schedule_amps` inside the window (`0` uses `max_amps`). `offpeak` stops charging outside the window; `solar_offpeak` charges at window amps inside the window and follows solar surplus outside. See **[Scheduled Charging](docs/home-assistant.md#scheduled-charging)**.

## Savings

Panya estimates the money saved by charging, published as HA sensors: **Session Savings** per charger and **Monthly Savings** on the global device, in your tariff currency. Configure `tariff_grid_price`, `tariff_export_price`, `tariff_currency`, and `tariff_tou_windows` in the add-on Configuration tab or YAML. Energy is attributed to solar while grid power is at or below zero and the grid reading is fresh; everything else counts as grid. Solar savings per kWh = active grid rate − export price. Grid charging savings per kWh = baseline grid price − active grid rate, so charging in a cheaper TOU window saves money. `tariff_grid_price` is the baseline and the rate outside every TOU window. TOU windows use `schedule_timezone`, are matched in order, use start inclusive and end exclusive, and cross midnight when start is later than end. Values are kept in memory: they reset on restart, and month totals reset each calendar month. See **[Tariff and Savings](docs/add-on-install.md#tariff-and-savings)**.

When the solar surplus stays below `min_amps`, the controller clamps the charge to `min_amps`. Set `low_surplus_action` to `stop` to stop the transaction instead. The controller restarts it when the surplus returns. With `stop`, use a consumption sensor that excludes the charger's own load. See **[Home Assistant Guide](docs/home-assistant.md)**.

The current limit is `floor(surplus W / (phases × voltage))`. Set `phases` to the number of phases the car charges on (`1` or `3`, default `1`) and `voltage` to your phase-to-neutral voltage (default `230`). See **[Home Assistant Guide](docs/home-assistant.md)**.

## For Developers

To embed the CSMS in your own Go application, see
[docs/development.md](docs/development.md).

## License

Apache 2.0 — see [LICENSE](LICENSE)
