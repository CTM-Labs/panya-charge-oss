# Installing as a Home Assistant App

Connect any OCPP 1.6-J compatible EV charger to Home Assistant using the
Panya Charge OSS app. It bridges the charger's OCPP WebSocket into MQTT
topics that Home Assistant discovers automatically, no custom components,
no HACS repositories.

Thai install guide: [คู่มือการติดตั้งฉบับภาษาไทย](add-on-install.th.md).

---

## Prerequisites

| Requirement | Details |
|-------------|---------|
| **Home Assistant** | Supervised install (HAOS, HA Container on Docker, or OS on VM/container) with the Supervisor panel |
| **MQTT** | Home Assistant's built-in MQTT integration, configured and showing no errors |
| **Charger** | OCPP 1.6-J compatible. Target hardware: ABB Terra AC W22-G5-R-0 with firmware ≥ 1.8.32 |
| **Network** | Charger must reach the Home Assistant host on TCP port 8887 |

### Setting up MQTT in Home Assistant

If you don't already have MQTT set up:

1. Go to **Settings → Apps → Install app**
2. Install **Mosquitto broker**, start it, and enable **Start on boot**
3. Go to **Settings → Devices & Services → Add Integration → MQTT**
4. Enter your HA login credentials (the Mosquitto app uses HA authentication)
5. Verify the connection shows no errors

---

## Adding the Repository

[![Add app repository to My Home Assistant](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2FCTM-Labs%2Fpanya-charge-oss)

Or add it manually:

1. In Home Assistant, go to **Settings → Apps → Install app**
2. Open the top-right **Menu** and select **Repositories**
3. Select **Add**, paste the repository URL, and select **Add**:

   ```
   https://github.com/CTM-Labs/panya-charge-oss
   ```

4. The **Panya Charge OSS** app will now appear in your app store

> **Migrating from the old repository URL:** If you installed the app from `https://github.com/chiabcc/panya-charge-oss`, you do not need to change anything: that URL redirects to `https://github.com/CTM-Labs/panya-charge-oss`, and Home Assistant keeps receiving updates through the redirect.
>
> To switch to the new URL anyway, do this in order, because Supervisor refuses to remove a repository that has an installed app:
>
> 1. In **Settings → Apps → Panya Charge OSS**, note your configuration values
> 2. Uninstall the app
> 3. **Settings → Apps → Install app → Menu → Repositories**, remove `https://github.com/chiabcc/panya-charge-oss`, add `https://github.com/CTM-Labs/panya-charge-oss`
> 4. Install **Panya Charge OSS** from the new repository
> 5. Re-enter your configuration values

---

## Installing the App

1. Click **Panya Charge OSS** from the app store
2. Click **Install**
3. Wait for installation to complete

> **Note:** You'll see `services: mqtt: need` in the status area. This is normal. The app won't start until MQTT is configured. MQTT must be set up *before* starting the app.

---

## Configuring the App

The configuration is split across four groups in the app's **Configuration** tab.

### MQTT Settings

| Field | Default | Description |
|-------|---------|-------------|
| `base_topic` | `panya` | Top-level MQTT topic prefix. Must be unique if running multiple CSMS instances on the same broker |
| `client_id` | `panya-charge` | MQTT client identifier |

> **Tip:** If you run multiple CSMS instances against the same broker, use different base topics (e.g. `panya-garage`, `panya-driveway`).

### Logging

| Field | Default | Description |
|-------|---------|-------------|
| `log_level` | `info` | Log verbosity: `debug`, `info`, `warn`, or `error` |
| `log_format` | `text` | Output format: `text` or `json` |

Set to `debug` when troubleshooting connection issues.

### Charging Parameters

| Field | Default | Description |
|-------|---------|-------------|
| `min_amps` | `6` | Minimum charging current. Per IEC 61851, must be ≥ 6A |
| `max_amps` | `32` | Maximum charging current. Per Type 2 / 22 kW single-phase limit |
| `default_amps` | `6` | Current applied when the charger first connects or when smart charging falls back |
| `contactor_cooldown_sec` | `180` | Minimum seconds between start/stop commands to protect the charger contactor |
| `solar_threshold_w` | `0` | Solar gate threshold in watts. Charging stops while solar production stays below this value. `0` disables the gate |
| `phases` | `1` | Number of phases the car charges on: `1` or `3`. The surplus is divided by `phases × voltage` to get the amp limit |
| `voltage` | `230` | Phase-to-neutral grid voltage in volts: 230 V in Europe, 120 V in North America. Do not use the line-to-line voltage (400 V) |
| `low_surplus_action` | `min_amps` | What happens when the surplus stays below `min_amps` for about 30 seconds. `min_amps` keeps the charge running at the minimum current. `stop` stops the transaction and restarts it when the surplus recovers |
| `schedule_enabled` | `false` | Enable scheduled charging windows |
| `schedule_mode` | `offpeak` | `offpeak` stops charging outside the window. `solar_offpeak` charges at window amps inside the window and follows solar surplus outside |
| `schedule_start` | `22:00` | Window start in `HH:MM`, inclusive |
| `schedule_end` | `06:00` | Window end in `HH:MM`, exclusive |
| `schedule_days` | all days | Comma-separated weekday filter (`mon,tue,...`, three-letter or full names). Empty means all days |
| `schedule_timezone` | *(empty)* | Explicit IANA timezone required when the schedule is enabled, e.g. `Asia/Bangkok` |
| `schedule_amps` | `0` | Current limit inside the window. `0` uses `max_amps` |

Scheduled charging uses an explicit timezone and an `HH:MM` window. Start is
inclusive and end is exclusive. If start is later than end the window crosses
midnight and belongs to the weekday it starts on, so `schedule_days: mon`
covers Monday 22:00 through Tuesday 06:00. In `offpeak` mode charging is stopped
outside the window and resumed inside it, including transactions started outside
the window. In `solar_offpeak` mode the window forces `schedule_amps`, while
outside the window normal solar surplus and low-surplus behaviour applies.
Stale energy data still reverts to safe amps first, and the contactor cooldown
applies. Manual overrides are skipped inside and outside the window.

With `low_surplus_action: stop`, use a consumption sensor that excludes the
charger's own load. A sensor that includes the charger makes the surplus drop
as the car charges, and the charge can then cycle between stopped and
charging. See the [Home Assistant Guide](home-assistant.md) for when that
happens and for the full behaviour.

### Tariff and Savings

These options set the prices used by the **Session Savings** and **Monthly Savings** sensors.

| Field | Default | Description |
|-------|---------|-------------|
| `tariff_grid_price` | `4.2` | Baseline/default grid electricity price per kWh. Also the rate outside every TOU window |
| `tariff_export_price` | `2.2` | Export electricity price per kWh |
| `tariff_currency` | `THB` | Currency code shown on the savings sensors and status page |
| `tariff_tou_windows` | *(empty)* | Comma-separated time-of-use windows as `HH:MM-HH:MM=price`, e.g. `22:00-06:00=2.80,06:00-22:00=4.20`. Uses `schedule_timezone`. Leave empty to use `tariff_grid_price` all day |

Solar savings per kWh are the active grid rate minus the export price. Grid charging savings per kWh are the baseline `tariff_grid_price` minus the active grid rate. Charging in a cheaper TOU window shows positive savings, charging at the baseline shows zero, and charging in a window priced above the baseline shows a negative saving.

TOU windows use the timezone from `schedule_timezone` (for example `Asia/Bangkok`), so set `schedule_timezone` when you configure windows even if scheduled charging is disabled. Start is inclusive and end is exclusive. A window with start later than end crosses midnight. Windows are checked in order and the first match wins. Times outside every window use `tariff_grid_price`. Month totals reset at the start of each calendar month in that timezone.

In YAML the windows are a list:

```yaml
charging:
  schedule:
    timezone: Asia/Bangkok
tariff:
  grid_price_per_kwh: 4.20
  export_price_per_kwh: 2.20
  currency: "THB"
  tou_windows:
    - start: "06:00"
      end: "22:00"
      price_per_kwh: 4.20
    - start: "22:00"
      end: "06:00"
      price_per_kwh: 2.80
```

The same windows can be set with the environment variable:

```bash
PANYA_TARIFF_TOU_WINDOWS="22:00-06:00=2.80,06:00-22:00=4.20"
```

### Energy Entity IDs (Smart Charging)

These entity IDs feed power data into the smart charging controller. The
app reads them directly via the Supervisor API every 10 seconds — no
MQTT bridge automations needed.

| Field | Description |
|-------|-------------|
| `grid_entity_id` | Grid power entity (e.g. `sensor.grid_power`). Positive = importing, negative = exporting (surplus) |
| `solar_entity_id` | Solar production entity (e.g. `sensor.enphase_envoy_current_power_production`) |
| `consumption_entity_id` | Whole-home consumption entity (e.g. `sensor.enphase_envoy_home_power_consumption`). Must exclude the EV's charging power. If your only consumption sensor includes the EV, leave this empty and set `grid_entity_id` instead: the grid reading already nets the car out |
| `forecast_entity_id` | Optional solar power forecast entity (e.g. `sensor.solcast_pv_forecast_power_now` or `sensor.power_production_now`). Used only when live solar is unavailable or stale, and only when consumption is available |
| `forecast_attribute` | Optional numeric attribute on the forecast entity to use instead of entity state (e.g. Solcast `estimate10`). Missing attributes fall back to entity state. Conservative estimates reduce grid draw risk but can undercharge on normal days |

When solar + consumption are both set, the controller calculates surplus as
`solar − consumption`. If live solar is unavailable or stale and
`forecast_entity_id` is set with consumption available, it uses
`forecast − consumption` as a fallback. Setting `forecast_attribute` to a
numeric attribute such as Solcast `estimate10` uses that attribute instead of
the entity state, falling back to entity state when the attribute is missing.
Otherwise it uses grid power. Conservative estimates reduce grid draw risk but
can undercharge on normal days. Use a consumption sensor that excludes the
charger's own load. Leave all entity IDs empty to disable smart charging.

To charge only from solar surplus, set `solar_threshold_w` above `0`. The
threshold is shared by all chargers and can also be changed at runtime with
the Solar Threshold entity. See the [Home Assistant Guide](home-assistant.md)
for the full behaviour.

See [Enphase Integration Guide](enphase-integration.md) for sensor setup details.

### Advanced

| Field | Default | Description |
|-------|---------|-------------|
| `disconnect_threshold_sec` | `60` | Seconds without MQTT data before falling back to safe state (`min_amps`) |

### Applying Configuration

After editing, click **Save** at the bottom of the Configuration tab. The
app restarts automatically, which takes approximately 10 seconds.

---

## Pointing Your Charger at the CSMS

In your charger's web interface or configuration menu, set the OCPP backend
URL:

```
ws://<HA-IP>:8887/{ws}
```

**Use the Home Assistant host's LAN IP address, not the app DNS name
(like `core-panya_charge_oss`). Chargers cannot resolve internal DNS names.**
If you're unsure of the IP, check **Settings → System → Network** in Home
Assistant.

For **ABB Terra AC** chargers:

1. Navigate to **Settings → Backend → OCPP**
2. Set **OCPP URL** to the address above
3. Set the **Charge Point ID** to a unique identifier (usually the serial
   number). This ID appears in all MQTT topics under `charge/<id>/...`

---

## Verifying Everything Works

### 1. Start the App

Click **Start** on the app page. You should see `Started` in the status
area within 10 seconds.

### 2. Watch the Logs

Go to the **Logs** tab on the app page. On startup, you should see:

```
INFO mqtt subscriber connected broker=tcp://<host>:1883
INFO ocpp server listening port=8887
INFO csms started
```

If you don't see `mqtt subscriber connected`, the app can't reach the MQTT
broker. Double-check your MQTT integration in Home Assistant.

### 3. Confirm the Charger Connected

When the charger boots (or after you save a new OCPP URL), it sends a
`BootNotification`. Look for:

```
INFO boot notification charger_id=<id> model=<model> firmware=<version>
INFO mqtt discovery published charger_id=<id>
```

If nothing appears after 30 seconds:

- Confirm the charger's OCPP URL exactly matches `ws://<HA-IP>:8887/{ws}`
- Check that port 8887 is reachable from the charger's network
- Set `log_level` to `debug` and restart the app

### 4. Check Home Assistant Entities

Once `BootNotification` fires, Home Assistant auto-discovers the charger's
entities within a few seconds:

1. Go to **Settings → Devices & Services → MQTT**
2. You should see a device matching your charger (named by manufacturer and
   model)
3. Click into it to see the entities listed below

See [docs/home-assistant.md](home-assistant.md) for the full entity reference.

### 5. Open the Status Page

Click **Open Web UI** on the app page. The status page loads via HA ingress,
showing:

- **OCPP URL** — the WebSocket address to enter in your charger's settings
- **MQTT Connection** — connected/disconnected badge + broker address
- **Chargers** — table with ID, model, status, connector, power, current limit
- **Smart Charging** — enabled/disabled, safe amps, grid/solar/consumption readings

The page auto-refreshes every 10 seconds.

### 6. Test Control

- Toggle the **Charging** switch in the HA UI to start/stop a session
- Adjust the **Charging Current** slider to change the current limit

---

## Behavior Notes

### Config Save = Restart

Saving configuration restarts the app. This creates approximately a 30-second
gap where the charger is disconnected. If you're in the middle of a charging
session, plan your config changes accordingly.

### MQTT Disconnect Safe Fallback

If the CSMS loses its MQTT connection for more than
`disconnect_threshold_sec` seconds (default 60), it falls back to
`min_amps` (6A) as a safe state. Charging resumes at the previous level once
MQTT data flow returns.

### Multiple Chargers

The same CSMS instance accepts connections from multiple chargers simultaneously.
Each charger's data flows under its own ID in the MQTT topics:

```
<base_topic>/charge/<charger-id>/status
<base_topic>/charge/<charger-id>/power
<base_topic>/charge/<charger-id>/energy
```

---

## Troubleshooting

### App won't start

**Symptom:** Clicking Start does nothing, or logs show `services: mqtt: need`

**Cause:** The MQTT service isn't available.

**Fix:**

1. Confirm the MQTT integration is configured in Home Assistant (**Settings →
   Devices & Services**. Look for "MQTT" with no red error banner.
2. Restart the Mosquitto broker app if it's not running
3. Try starting the Panya Charge app again

### Charger can't connect to CSMS

**Symptom:** No `boot notification` in the app logs after changing the
charger's OCPP URL.

**Checklist:**

- The URL must use the **HA host's LAN IP**, not
  `core-panya_charge_oss` or `homeassistant.local`. Chargers can't resolve
  internal DNS names.
- The URL must use `ws://` (not `http://` or `wss://` unless you've set up TLS)
- The path must be exactly `/{ws}` (case-sensitive)
- Port 8887 must be reachable from the charger's network (no firewall/VLAN
  blocking)

Test connectivity from a terminal on the same network as the charger:

```
telnet <HA-IP> 8887
```

### Configuration changes aren't applying

**Cause:** The app needs to restart after saving.

**Fix:**

1. Make sure you clicked **Save** (not just closing the tab)
2. Wait ~10 seconds for the restart to complete
3. Check the Logs tab. The app should show fresh startup messages.
4. Verify the effective config by checking the log output after restart

### Entities don't appear in Home Assistant

**Checklist:**

- MQTT integration is active with no errors
- Discovery topic is being listened to: in the MQTT integration settings,
  check that it's subscribing to `<base_topic>/homeassistant/#`
- Discovery payloads are retained. Restarting Home Assistant re-triggers discovery.
- Set `log_level` to `debug` and look for `mqtt discovery published`

### Smart charging isn't adjusting current

**Checklist:**

- Energy entity IDs are set in Configuration (e.g. `grid_entity_id`)
- Entities have valid numeric states (not "unavailable" or "unknown")
- If no fresh data within `disconnect_threshold_sec` seconds, the controller
  falls back to `min_amps` (6A)
- After a start/stop command, the `contactor_cooldown_sec` lockout prevents
  further adjustments for 180 seconds

### `SetChargingProfile` rejected by charger

This is handled automatically by the CSMS. If you still see rejections:

- The CSMS uses `TxDefaultProfile` (not `ChargePointMaxProfile`)
- For ABB Terra AC: it uses stack level 1 to work around a known firmware bug
- Relative 0-100 kind, `startPeriod = 0`, and limit > 0 are all applied
  automatically

---

## Migrating from a previous standalone setup

If you were running panya-charge-oss as a standalone binary, migrate your
`config.yaml` values to the app Configuration tab fields:

| config.yaml key | App field |
|-----------------|-------------|
| `server.ocpp_port` | _Fixed at 8887 in the app; no field_ |
| `server.log_level` | `log_level` |
| `server.log_format` | `log_format` |
| `mqtt.broker` | _Auto-populated from HA Services API; no field_ |
| `mqtt.client_id` | `client_id` |
| `mqtt.base_topic` | `base_topic` |
| `mqtt.username` | _Auto-populated from HA Services API; no field_ |
| `mqtt.password` | _Auto-populated from HA Services API; no field_ |
| `charging.min_amps` | `min_amps` |
| `charging.max_amps` | `max_amps` |
| `charging.default_amps` | `default_amps` |
| `charging.contactor_cooldown_sec` | `contactor_cooldown_sec` |
| `charging.phases` | `phases` |
| `charging.voltage` | `voltage` |
| `mqtt.disconnect_threshold_sec` | `disconnect_threshold_sec` |
| _(energy input — use entity IDs now)_ | `grid_entity_id`, `solar_entity_id`, `consumption_entity_id` |

The `mqtt.broker`, `mqtt.username`, and `mqtt.password` are fetched
automatically from Home Assistant's Services API. You don't need to enter
them. The `ocpp_port` is fixed at 8887 and can't be changed.

The app's WebUI is disabled by default and not exposed in the app
environment. If you were relying on the WebUI, continue using the standalone
binary or access the charger directly.

---

## Further Reading

- [Home Assistant Integration Guide](home-assistant.md) - entity reference,
  energy dashboard wiring, manual MQTT control
- [Smart Charging with HA Sensors](home-assistant.md#smart-charging-with-ha-sensors)
  wiring grid, solar, and consumption sensors
- [Config WebUI](webui.md) - optional web interface (developer/embedding use only)
- [ABB Terra AC Hardware Notes](hardware/abb-terra-ac.md) - charger-specific
  quirks and firmware details
- [OCPP Compatibility Notes](ocpp-compatibility.md) - charger-specific
  behaviors and known issues
