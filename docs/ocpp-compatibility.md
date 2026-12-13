# OCPP Compatibility

## Supported Version

**OCPP 1.6-J** (JSON over WebSocket). This is the only version supported.

OCPP 2.0.1 support was evaluated and deferred — see [OCPP 2.0.1 Support Evaluation](./ocpp-2.0.1-evaluation.md).

## Supported Inbound Messages (Charger → CSMS)

The CSMS processes the following inbound OCPP messages:

| Message | Handler | Description |
|---------|---------|-------------|
| `BootNotification` | `HandleBootNotification` | Charger registration; stores vendor, model, firmware |
| `StatusNotification` | `HandleStatusNotification` | Connector status updates (Available, Charging, Faulted, etc.) |
| `MeterValues` | `HandleMeterValues` | Power, energy, and current readings |
| `StartTransaction` | `HandleStartTransaction` | Charging session start |
| `StopTransaction` | `HandleStopTransaction` | Charging session end |
| `Heartbeat` | `HandleHeartbeat` | Charger liveness check |

## Supported Outbound Commands (CSMS → Charger)

| Command | Description |
|---------|-------------|
| `RemoteStartTransaction` | Start charging remotely |
| `RemoteStopTransaction` | Stop active charging remotely |
| `SetChargingProfile` | Apply current limit profile |
| `ClearChargingProfile` | Remove charging profile |

### SetChargingProfile Constraints

This CSMS uses `TxDefaultProfile` with `Relative` kind and a single charging schedule period. See [Hardware Reference](./hardware/abb-terra-ac.md) for charger-specific constraints.

**Important:** `SetChargingProfile` is **local-only** — charging profiles are managed by this CSMS and are never sent to any upstream system.

## Connector Status Values

The CSMS tracks the following connector statuses (matching OCPP 1.6 spec):

- `Available`
- `Preparing`
- `Charging`
- `SuspendedEV`
- `SuspendedEVSE`
- `Finishing`
- `Reserved`
- `Unavailable`
- `Faulted`

## Proxy Relay

The OSS core has no proxy relay. All OCPP messages are processed locally and nothing is ever forwarded to a vendor cloud or any other upstream CSMS. The commercial edition builds on this core and can relay selected messages upstream.

## WebSocket Configuration

| Parameter | Default | Description |
|-----------|---------|-------------|
| Port | `8887` | OCPP WebSocket server port |
| Path | `/{ws}` | WebSocket endpoint path |

The path `/{ws}` is required by the `ocpp-go` library — it matches the standard OCPP URL pattern.

## Security

- No TLS support in the base CSMS (terminate with a reverse proxy in production)
- No authentication at the OCPP layer (charger identity is derived from `chargePointIdentity` in `BootNotification`)
- For production deployments, use a reverse proxy (nginx, Caddy) with TLS termination and IP allowlisting