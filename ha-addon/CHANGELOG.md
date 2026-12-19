# Changelog

## 0.7.0

### Features

* **savings:** include grid charging and TOU tariffs in savings ([#86](https://github.com/CTM-Labs/panya-charge-oss/issues/86)) ([c04354a](https://github.com/CTM-Labs/panya-charge-oss/commit/c04354a123db19ca50ef540434f09bf47588dc5d))

## 0.6.0

### Features

* **smart-charging:** add optional solar forecast fallback ([#81](https://github.com/CTM-Labs/panya-charge-oss/issues/81)) ([9255829](https://github.com/CTM-Labs/panya-charge-oss/commit/9255829c9b10abd945d8e8f7378c68b31e5cc092))
* **smartcharging:** add scheduled off-peak charging windows ([#71](https://github.com/CTM-Labs/panya-charge-oss/issues/71)) ([473a6a0](https://github.com/CTM-Labs/panya-charge-oss/commit/473a6a053ca4defbbeda46f64cfc66150939f5da))


### Bug Fixes

* **site:** safe-area top spacing and sticky header ([#78](https://github.com/CTM-Labs/panya-charge-oss/issues/78)) ([03976dd](https://github.com/CTM-Labs/panya-charge-oss/commit/03976dd15e65a42947ad1857c92d38509d0cb446))


### Documentation

* add bilingual (EN/TH) GitHub Pages landing site ([#72](https://github.com/CTM-Labs/panya-charge-oss/issues/72)) ([#73](https://github.com/CTM-Labs/panya-charge-oss/issues/73)) ([0aebdbe](https://github.com/CTM-Labs/panya-charge-oss/commit/0aebdbee608d5897c329fe07770ce8d4074dceeb))
* **i18n:** add Thai add-on translations and docs ([#70](https://github.com/CTM-Labs/panya-charge-oss/issues/70)) ([399e616](https://github.com/CTM-Labs/panya-charge-oss/commit/399e616eeaa2089934301314c8db90c9a3e5dd88))
* **site:** auto-sync release highlights and extract features.json ([#76](https://github.com/CTM-Labs/panya-charge-oss/issues/76)) ([6008a43](https://github.com/CTM-Labs/panya-charge-oss/commit/6008a4388a1988e9f9f71ebb66d1b2a96b326de4)), closes [#75](https://github.com/CTM-Labs/panya-charge-oss/issues/75)

## 0.5.0

### Features

* **savings:** report estimated money savings per session and month ([#64](https://github.com/CTM-Labs/panya-charge-oss/issues/64)) ([ca0d9db](https://github.com/CTM-Labs/panya-charge-oss/commit/ca0d9dbe892e57cf55bead83ae0e635ed826581d))


### Bug Fixes

* **a11y:** raise muted and error text contrast to WCAG AA ([#48](https://github.com/CTM-Labs/panya-charge-oss/issues/48)) ([#55](https://github.com/CTM-Labs/panya-charge-oss/issues/55)) ([d51c532](https://github.com/CTM-Labs/panya-charge-oss/commit/d51c532b1348ae50342a8169d2f7962af178126d))
* **ha-addon:** correct tariff float schema so add-on stays visible in HA store ([#68](https://github.com/CTM-Labs/panya-charge-oss/issues/68)) ([85589e5](https://github.com/CTM-Labs/panya-charge-oss/commit/85589e5210889b51f920a1e3d412b6675bb4895a))
* **smart-charging:** configurable solar threshold, synced HA entities, documented solar gate ([#59](https://github.com/CTM-Labs/panya-charge-oss/issues/59)) ([46b898f](https://github.com/CTM-Labs/panya-charge-oss/commit/46b898f744281c85e85d24a5edb05b45f96dfea2))
* **smart-charging:** make low-surplus stop real and retry cooldown-refused gate commands ([#63](https://github.com/CTM-Labs/panya-charge-oss/issues/63)) ([e8abe2b](https://github.com/CTM-Labs/panya-charge-oss/commit/e8abe2be77c6447238ace944f158f2953eabaa25))


### Documentation

* **ocpp:** add OCPP 2.0.1 support evaluation ([#57](https://github.com/CTM-Labs/panya-charge-oss/issues/57)) ([57bab27](https://github.com/CTM-Labs/panya-charge-oss/commit/57bab27b1f7c5dee1fd4cd5b0c125ff6c750fa47))
* **readme:** link OCPP compatibility reference ([#61](https://github.com/CTM-Labs/panya-charge-oss/issues/61)) ([31987ab](https://github.com/CTM-Labs/panya-charge-oss/commit/31987ab055d52111e3127433dbdcfaaa2c6f29e0))
* update alpha status and add demo screenshots ([#60](https://github.com/CTM-Labs/panya-charge-oss/issues/60)) ([4fd8afb](https://github.com/CTM-Labs/panya-charge-oss/commit/4fd8afb7d54d27d9b0c82c5663d3fd44905829e8))
* update HA install path for Apps rename (Refs [#65](https://github.com/CTM-Labs/panya-charge-oss/issues/65)) ([#66](https://github.com/CTM-Labs/panya-charge-oss/issues/66)) ([3c88761](https://github.com/CTM-Labs/panya-charge-oss/commit/3c88761ad3588ecaceea410e32050f901e441337))

## 0.4.1

### Bug Fixes

* **ci:** migrate release-please to config-file + manifest-file ([#30](https://github.com/CTM-Labs/panya-charge-oss/issues/30)) ([#32](https://github.com/CTM-Labs/panya-charge-oss/issues/32)) ([751f39e](https://github.com/CTM-Labs/panya-charge-oss/commit/751f39e2b34ccb6beedcd3690d77fde0e635118c))
* review findings v0.4.0 (issue [#25](https://github.com/CTM-Labs/panya-charge-oss/issues/25)) ([#28](https://github.com/CTM-Labs/panya-charge-oss/issues/28)) ([50ea387](https://github.com/CTM-Labs/panya-charge-oss/commit/50ea387e408c328944ab2bd654b09de87c71699a))
* **webui:** show configured OCPP path in status URL and add copy button ([#56](https://github.com/CTM-Labs/panya-charge-oss/issues/56)) ([2f5707a](https://github.com/CTM-Labs/panya-charge-oss/commit/2f5707a66964db8099f42bb3fd04e292892922cf))


### Refactoring

* **proxy:** delete unreachable proxy relay subsystem ([#29](https://github.com/CTM-Labs/panya-charge-oss/issues/29)) ([35ddc33](https://github.com/CTM-Labs/panya-charge-oss/commit/35ddc3326ec6941c6a029a9e1df21eed1c4468f0)), closes [#26](https://github.com/CTM-Labs/panya-charge-oss/issues/26)

## 0.4.0

### Features

* **smart-charging:** add solar gate mode ([e387eec](https://github.com/chiabcc/panya-charge-oss/commit/e387eec75ad635bd32dfdd3e1e90aed001fec8fb))


### Bug Fixes

* **smart-charging:** debounce solar gate stop/restart for cloudy weather ([27d2705](https://github.com/chiabcc/panya-charge-oss/commit/27d27054658e8319e23840dc6a2fc320767692ba))

## 0.3.1

### Bug Fixes

* **mqtt:** use total_increasing for Charging Energy to avoid last_reset ([73a3087](https://github.com/chiabcc/panya-charge-oss/commit/73a30870ac53a03db5de319a24f14182f35676ab))

## 0.3.0

### Features

* **mqtt:** add per-session Charging Energy sensor ([e2ecf8a](https://github.com/chiabcc/panya-charge-oss/commit/e2ecf8ad96126c21bec1518b454366805335a0e5))

## 0.2.9

### Bug Fixes

* **lint:** move session recovery before meter parsing to avoid ineffassign ([275cd12](https://github.com/chiabcc/panya-charge-oss/commit/275cd12295b4aaf3280adb17ea4d338b258cb2e2))
* **mqtt:** retain session energy for HA energy dashboard ([828252c](https://github.com/chiabcc/panya-charge-oss/commit/828252c5c670277273147cde0b969288ba1f902e))
* **ocpp:** recover active session after CSMS restart ([2d346bd](https://github.com/chiabcc/panya-charge-oss/commit/2d346bdb0860bb71baa5adacec4e95d005c35388))
* **webui:** populate charging power and current limit on status page ([e6668a7](https://github.com/chiabcc/panya-charge-oss/commit/e6668a73b9dbdf630453b41249829804c6546fa1))

## 0.2.8

### Bug Fixes

* **ocpp:** apply current changes to live transactions via TxProfile ([5279345](https://github.com/chiabcc/panya-charge-oss/commit/527934565c529c169a3728bdbe60eb1fd79893ff))

## 0.2.7

### Bug Fixes

* **smart-charging:** honor manual charging current set from Home Assistant ([76b1729](https://github.com/chiabcc/panya-charge-oss/commit/76b1729211c4c5d61d64409fcdad8e8d79ab71ba))

## 0.2.6

- Smooth out smart charging near solar surplus threshold: charger now holds its current limit for 30 seconds before ramping down, and waits 20 seconds of consistent surplus before ramping back up. Prevents charging-current flapping during partly cloudy conditions.

## 0.2.5

### Bug Fixes

* **energy:** log when entity state is unavailable or unknown ([5a83970](https://github.com/chiabcc/panya-charge-oss/commit/5a839703281f1f884706d3d07fe8f6d72326a163))

## 0.2.4

- Fix smart charging still failing with 401 Unauthorized — earlier release used the wrong add-on manifest field (`homeassistant: true`, which is for pinning HA Core version, not for granting API access). Correct field is `homeassistant_api: true` which enables the HA REST API proxy at http://supervisor/core/api

## 0.2.3

### Bug Fixes

* **smart-charging:** correct Supervisor API base URL to avoid double /api/ ([2fc5d20](https://github.com/chiabcc/panya-charge-oss/commit/2fc5d2017ef9ec40568f26c1efdc13fed4d9ded8))

## 0.2.2

- Fix smart charging reading sensors failing with 401 Unauthorized — add-on now requests Home Assistant API access in its manifest so the Supervisor token can read entity states

## 0.2.1

- Fix smart charging never working — chargers stayed at minimum current (6A) with "energy data stale" warnings even when solar surplus was available
- Fix solar and consumption sensors reporting in kW (e.g. Enphase Envoy) being treated as watts — readings are now auto-converted so surplus calculations are correct

## 0.1.22

- Position as HA add-on only — remove standalone deployment from README and docs
- Fix icon and logo loading in Docker image
- Entity ID fields use plain text input in add-on config
- Restore external MQTT broker override fields
- Fix: disable smart charging controller when no energy entities configured (was forcing 6A every 10s)

## 0.1.19

- Entity selectors: pick grid/solar/consumption sensors from a dropdown instead of typing entity IDs
- Remove deprecated MQTT energy topic fields from add-on configuration
- Restore external MQTT broker override (mqtt_broker/username/password) for non-HA Mosquitto users
- Fix icon and logo not loading — copy image files into Docker image so sidebar shows the real icon

## 0.1.18

- Native HA entity reader: read solar/grid/consumption entities directly via Supervisor API
- MQTT energy input deprecated in favor of native HA entity reading

## 0.1.17

- Show MQTT input topics (grid/solar/consumption) on status page so users know where to publish sensor data

## 0.1.16

- Add brand icon (Panya Charge logo) for HA sidebar and add-on store
- Set maintainer: Chiab Code Code
- Add changelog visible in HA update dialog and Documentation tab
- Add green lightning favicon to status page

- Show real HA IP in OCPP URL on status page (auto-detected via browser)
- Remove `{ws}` wildcard from OCPP URL display

## 0.1.14

- Fix ingress 404 caused by `ingress_entry: /status` creating a double-slash URL

## 0.1.13

- Keep process alive when MQTT broker is unreachable
- Status page now shows live MQTT connection state (Connected/Disconnected)
- HA discovery messages auto-republish when MQTT reconnects
- Safety systems unchanged (stale timeout, 6A fallback, contactor cooldown)

## 0.1.12

- Serve status page directly at `GET /` (no redirect) to fix ingress 404
- Hide Config nav link in status-only mode

## 0.1.11

- Prefix ingress path on `/` to `/status` redirect

## 0.1.10

- Redirect `GET /` to `/status` in status-only mode

## 0.1.9

- Bind status page to `0.0.0.0:8888` for HA ingress proxy access (fixes 502)

## 0.1.8

- Diagnostic MQTT errors: print HTTP status code and response body on failure
- Added optional `mqtt_broker` / `mqtt_username` / `mqtt_password` fields for manual broker config
- Added clear error messages when MQTT service is unavailable

## 0.1.7

- Fix wrong Supervisor API endpoint (`/core/api/services/mqtt` to `/services/mqtt`)
- Correctly parse Supervisor envelope-wrapped response `{result, data}`

## 0.1.6

- Switch from HA base image to Alpine to eliminate `s6-overlay-suexec` error

## 0.1.5

- Drop bashio dependency, use plain bash + jq + Supervisor REST API

## 0.1.4

- Change run.sh shebang to `#!/usr/bin/env bashio`

## 0.1.3

- Per-arch GHCR images (`{arch}-panya-charge-oss`)
- Add `{arch}` placeholder to image field

## 0.1.2

- Add valid AppArmor profile

## 0.1.1

- Remove broken AppArmor profile

## 0.1.0

- Initial HA add-on release
- OCPP 1.6-J WebSocket server
- MQTT bridge with HA discovery
- Smart charging with solar surplus optimization
- Read-only status page via HA ingress
