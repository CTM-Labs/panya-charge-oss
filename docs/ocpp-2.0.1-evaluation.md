# OCPP 2.0.1 Support Evaluation

- **Status:** Decided — **No-Go (Deferred)**
- **Issue:** [#53](https://github.com/CTM-Labs/panya-charge-oss/issues/53)
- **Date:** 2026-12-13

## Decision Summary

**Recommendation: No-Go for now (defer OCPP 2.0.1 support).**

`panya-charge-oss` will remain OCPP 1.6-J only for the foreseeable future. Supporting OCPP 2.0.1 requires meaningful protocol-adapter and domain-model changes (string transaction IDs, EVSE hierarchy, unified `TransactionEvent` handling, and dual-protocol WebSocket dispatch) while delivering little immediate value for the project's primary residential Home Assistant use case.

## 1. Demand & Charger Support

### Primary Hardware Target (ABB Terra AC W22-G5-R-0)

- The ABB Terra AC wallbox line is natively documented and OCA-certified for **OCPP 1.6-J** (see ABB Terra AC Wallbox OCPP 1.6 Implementation Overview v1.8 and [`docs/hardware/abb-terra-ac.md`](./hardware/abb-terra-ac.md)).
- ABB's OCA OCPP 2.0.1 certifications target commercial DC fast chargers (e.g., Terra 184), not the residential Terra AC wallbox.
- OCPP 1.6-J is already owner-tested on one ABB Terra AC at home (also covered by simulator and automated tests); other chargers remain unverified.

### Broader Residential Market

- OCPP 1.6-J is still the universal baseline across residential AC wallboxes (ABB Terra AC, Wallbox, Easee, Zaptec, Alfen, etc.) and Home Assistant OCPP integrations.
- OCPP 2.0.1 (IEC 63584) adoption is growing primarily in commercial fleets and DC fast charging, driven by features such as ISO 15118 Plug & Charge, standardized Device Model configuration, tariff/cost display, and built-in security profiles. These are outside the core scope of a lightweight, local-only OSS MQTT bridge.

## 2. Library Maturity (`github.com/xBlaz3kx/ocpp-go v0.24.0`)

`go.mod` already depends on `github.com/xBlaz3kx/ocpp-go v0.24.0`, which includes an `ocpp2.0.1` package covering all 17 functional blocks (`authorization`, `availability`, `data`, `diagnostics`, `display`, `firmware`, `iso15118`, `localauth`, `meter`, `provisioning`, `remotecontrol`, `reservation`, `security`, `smartcharging`, `tariffcost`, `transactions`, `types`).

However, two practical limitations apply:

1. **Maturity:** The upstream README marks OCPP 2.0.1 as *"examples working, but will need more real-world testing"*, and OCPP 2.0.1 variable management is still on the roadmap.
2. **No built-in dual-protocol server:** `ocpp16.NewCentralSystem` and `ocpp2.NewCSMS` each instantiate their own `ocppj.Server` and `ws.Server`, binding a single WebSocket subprotocol (`ocpp1.6` or `ocpp2.0.1`). Running both versions on the same port and path requires a custom HTTP/WebSocket multiplexer in front of `ocpp-go`.

## 3. Technical Design Notes (For Future Reference)

If OCPP 2.0.1 is adopted later, the following areas must be addressed.

### 3.1 WebSocket Subprotocol Negotiation

Chargers advertise their supported OCPP versions in the `Sec-WebSocket-Protocol` HTTP upgrade header (e.g., `ocpp2.0.1, ocpp1.6`).

Two deployment options exist:

| Option | Approach | Pros | Cons |
|--------|----------|------|------|
| **A. Subprotocol multiplexer (preferred)** | Single listener (`:8887/{ws}`) inspects `Sec-WebSocket-Protocol` before upgrade and dispatches `ocpp2.0.1` to `ocpp2.CSMS` and `ocpp1.6` to `ocpp16.CentralSystem`. | Single URL for all chargers; matches OCPP spec negotiation. | Requires custom HTTP handler / `ws.Server` integration outside `ocpp-go`'s default `Start()`. |
| **B. Separate path or port** | Serve 1.6 on `/{ws}` (or `:8887`) and 2.0.1 on `/v201/{ws}` (or `:8888`). | Zero custom WS plumbing; uses `ocpp-go` defaults directly. | Users must configure different URLs per protocol version; extra port exposure in HA add-on. |

### 3.2 Message Mapping (1.6-J → 2.0.1)

| OCPP 1.6-J | OCPP 2.0.1 | Key Differences |
|------------|------------|-----------------|
| `BootNotification` | `BootNotification` | Adds `reason` enum; vendor/model/firmware nested under `chargingStation`. |
| `StatusNotification` | `StatusNotification` | Reduced to 5 connector states (`Available`, `Occupied`, `Reserved`, `Unavailable`, `Faulted`). Charging sub-states (`Charging`, `EVConnected`, `SuspendedEV`, `SuspendedEVSE`, `Idle`) move to `TransactionEvent.transactionInfo.chargingState`. |
| `StartTransaction` | `TransactionEvent` (`eventType: Started`) | Unified event message. **`transactionId` is a `string`** (e.g. UUID) instead of an `int`. |
| `MeterValues` (in-session) | `TransactionEvent` (`eventType: Updated`) | Periodic meter readings during a session arrive inside `TransactionEvent.meterValue` (standalone `MeterValues` still exists for non-transaction readings). |
| `StopTransaction` | `TransactionEvent` (`eventType: Ended`) | Includes `stoppedReason` and final `meterValue`. |
| `Heartbeat` | `Heartbeat` | Unchanged semantics. |
| `RemoteStartTransaction` | `RequestStartTransaction` | Requires `remoteStartId`, `idToken` (typed struct), and optional `evseId`. |
| `RemoteStopTransaction` | `RequestStopTransaction` | Takes string `transactionId`. |

**Domain impact:** `internal/domain/session` and `internal/domain/ports` currently model OCPP transaction IDs as `int` and connectors as a flat `connectorId`. Supporting 2.0.1 requires generalizing transaction IDs to `string` and mapping the 2.0.1 3-tier hierarchy (Charging Station → EVSE → Connector) onto the domain model.

### 3.3 Smart Charging Differences

- **Domain layer (`internal/domain/smartcharging`):** Pure Go and protocol-agnostic (solar surplus calculation, 180s contactor cooldown, 6A minimum, 60s MQTT disconnect fallback). **No domain logic changes needed.**
- **Outbound adapter (`internal/adapter/outbound/ocpp`):**
  - `SetChargingProfile` targets an `evseId` instead of a flat `connectorId`.
  - `chargingProfile.chargingSchedule` is an **array** (1–3 schedules) rather than a single schedule object, and `chargingSchedulePeriod` supports `numberPhases` and `phaseToUse`.
  - `chargingProfilePurpose` adds `ChargingStationExternalConstraints` and `ChargingStationMaxProfile` alongside `TxDefaultProfile` and `TxProfile`.
  - `ClearChargingProfile` uses `chargingProfileId` and `chargingProfileCriteria` (`evseId`, `chargingProfilePurpose`, `stackLevel`).
  - `SetChargingProfile` remains **local-only** and is never relayed upstream, matching the existing invariant.

## 4. Revisit Triggers

Re-evaluate this decision (flip to **Go**) if any of the following occur:

1. **Hardware requirement:** A target residential charger or user-reported charger supports *only* OCPP 2.0.1 with no 1.6-J fallback.
2. **Feature demand:** Concrete user demand for OCPP 2.0.1-only capabilities in Home Assistant (e.g., ISO 15118 vehicle SoC reporting or bidirectional/V2G smart charging).
3. **Commercial edition need:** The commercial `panya-charge` platform requires OCPP 2.0.1 for commercial/fleet chargers, justifying the introduction of a version-agnostic OCPP adapter seam in the OSS core.
