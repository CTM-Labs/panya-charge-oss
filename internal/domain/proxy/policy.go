// Package proxy defines the routing policy for inbound OCPP messages
// (charger → CSMS). The policy decides for each OCPP 1.6 action whether it
// should be handled locally only, forwarded upstream, or both. The OSS core
// wires a no-op relay, so forwarding is a seam for the commercial edition;
// nothing is ever sent upstream here.
package proxy

// RouteDecision expresses what the router should do with a message.
type RouteDecision int

const (
	// DecisionLocalOnly handles the message in the local CSMS only.
	// The upstream vendor cloud must never see it.
	DecisionLocalOnly RouteDecision = iota

	// DecisionUpstreamOnly forwards the message to the upstream vendor cloud
	// without any local processing beyond logging.
	// Example: Authorize (vendor does idTag validation).
	DecisionUpstreamOnly

	// DecisionBoth processes the message locally AND forwards upstream.
	// Example: BootNotification, StartTransaction.
	DecisionBoth
)

// ShouldForward reports whether the decision requires upstream forwarding.
func (d RouteDecision) ShouldForward() bool {
	return d == DecisionUpstreamOnly || d == DecisionBoth
}

// String returns a human-readable name for logging.
func (d RouteDecision) String() string {
	switch d {
	case DecisionLocalOnly:
		return "local_only"
	case DecisionUpstreamOnly:
		return "upstream_only"
	case DecisionBoth:
		return "both"
	default:
		return "unknown"
	}
}

// OCPP 1.6 inbound action identifiers (CP → CSMS). These mirror the action
// strings used in the OCPP-J protocol and the ocpp-go library.
const (
	ActionBootNotification              = "BootNotification"
	ActionAuthorize                     = "Authorize"
	ActionDataTransfer                  = "DataTransfer"
	ActionHeartbeat                     = "Heartbeat"
	ActionMeterValues                   = "MeterValues"
	ActionStatusNotification            = "StatusNotification"
	ActionStartTransaction              = "StartTransaction"
	ActionStopTransaction               = "StopTransaction"
	ActionFirmwareStatusNotification    = "FirmwareStatusNotification"
	ActionDiagnosticsStatusNotification = "DiagnosticsStatusNotification"
)

// Policy holds the routing decisions for inbound OCPP messages.
// The zero value is an empty policy — use DefaultPolicy() for production defaults.
type Policy struct {
	inbound map[string]RouteDecision
}

// DefaultPolicy returns the production routing rules as specified in issue #9.
//
// Key rules:
//   - Authorize is UpstreamOnly — the vendor cloud owns idTag validation.
//   - BootNotification, Heartbeat, Start/StopTransaction, StatusNotification
//     are Both — local needs them AND the vendor cloud expects them.
//   - Firmware/Diagnostics status notifications are UpstreamOnly — vendor
//     owns firmware and support flows.
//
// Charging profiles (SetChargingProfile, ClearChargingProfile) are not in this
// table at all: they are outbound commands owned by the local smart charging
// logic and never leave this CSMS.
func DefaultPolicy() Policy {
	return Policy{
		inbound: map[string]RouteDecision{
			ActionBootNotification:              DecisionBoth,
			ActionHeartbeat:                     DecisionBoth,
			ActionAuthorize:                     DecisionUpstreamOnly,
			ActionStartTransaction:              DecisionBoth,
			ActionStopTransaction:               DecisionBoth,
			ActionStatusNotification:            DecisionBoth,
			ActionMeterValues:                   DecisionBoth,
			ActionDataTransfer:                  DecisionUpstreamOnly,
			ActionFirmwareStatusNotification:    DecisionUpstreamOnly,
			ActionDiagnosticsStatusNotification: DecisionUpstreamOnly,
		},
	}
}

// Decide returns the routing decision for an inbound OCPP action.
// Unknown actions default to DecisionLocalOnly (safe default — never
// accidentally leak an unknown message to the upstream vendor cloud).
func (p Policy) Decide(action string) RouteDecision {
	if d, ok := p.inbound[action]; ok {
		return d
	}
	return DecisionLocalOnly
}
