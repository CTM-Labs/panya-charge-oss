package proxy

import (
	"testing"
)

func TestRouteDecision_String(t *testing.T) {
	cases := []struct {
		decision RouteDecision
		want     string
	}{
		{DecisionLocalOnly, "local_only"},
		{DecisionUpstreamOnly, "upstream_only"},
		{DecisionBoth, "both"},
		{RouteDecision(99), "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := tc.decision.String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRouteDecision_ShouldForward(t *testing.T) {
	if !DecisionUpstreamOnly.ShouldForward() {
		t.Fatal("UpstreamOnly should forward")
	}
	if !DecisionBoth.ShouldForward() {
		t.Fatal("Both should forward")
	}
	if DecisionLocalOnly.ShouldForward() {
		t.Fatal("LocalOnly should not forward")
	}
}

func TestDefaultPolicy_Inbound(t *testing.T) {
	p := DefaultPolicy()

	cases := []struct {
		action string
		want   RouteDecision
	}{
		{ActionBootNotification, DecisionBoth},
		{ActionHeartbeat, DecisionBoth},
		{ActionAuthorize, DecisionUpstreamOnly},
		{ActionStartTransaction, DecisionBoth},
		{ActionStopTransaction, DecisionBoth},
		{ActionStatusNotification, DecisionBoth},
		{ActionMeterValues, DecisionBoth},
		{ActionDataTransfer, DecisionUpstreamOnly},
		{ActionFirmwareStatusNotification, DecisionUpstreamOnly},
		{ActionDiagnosticsStatusNotification, DecisionUpstreamOnly},
	}

	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			got := p.Decide(tc.action)
			if got != tc.want {
				t.Fatalf("inbound %s: got %s, want %s", tc.action, got, tc.want)
			}
		})
	}
}

func TestDecide_UnknownAction_DefaultsToLocalOnly(t *testing.T) {
	p := DefaultPolicy()

	got := p.Decide("NonexistentAction")
	if got != DecisionLocalOnly {
		t.Fatalf("unknown inbound action: got %s, want local_only (safe default)", got)
	}
}
