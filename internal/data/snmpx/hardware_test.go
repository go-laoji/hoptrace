package snmpx_test

import (
	"context"
	"testing"

	"hoptrace/internal/biz"
	"hoptrace/internal/data/snmpx"
	"hoptrace/internal/data/snmpx/sim"
)

func TestSimCollectorHardwareTelemetryDOMPoEVRRPRoutes(t *testing.T) {
	ctx := context.Background()
	col := snmpx.NewCollector(sim.NewDialer())
	col.Simulate = true
	cred := &biz.Credential{Version: "v2c", Community: "public"}

	// 1. 核心交换机: 光模块 DOM + VRRP + 三层路由表 + Ping RTT
	coreSnap, err := col.Collect(ctx, biz.Target{IP: "10.255.0.2", Credential: cred})
	if err != nil {
		t.Fatalf("collect core: %v", err)
	}
	if coreSnap.HARole != "master" || len(coreSnap.VrrpGroups) == 0 || len(coreSnap.Routes) == 0 {
		t.Fatalf("expected VRRP master and L3 routes on core, got role=%s vrrp=%d routes=%d",
			coreSnap.HARole, len(coreSnap.VrrpGroups), len(coreSnap.Routes))
	}
	if coreSnap.PingRttMs <= 0 {
		t.Fatalf("expected simulated Ping RTT > 0, got %f", coreSnap.PingRttMs)
	}
	hasDOM := false
	for _, it := range coreSnap.Interfaces {
		if it.OpticalPresent && it.OpticalRxDbm < 0 {
			hasDOM = true
			break
		}
	}
	if !hasDOM {
		t.Fatal("expected 10G core ports to report Optical DOM Rx/Tx dBm")
	}

	// 2. 接入交换机: PoE 预算与单口供电瓦数 + STP forwarding + PVID
	accSnap, err := col.Collect(ctx, biz.Target{IP: "10.255.0.12", Credential: cred})
	if err != nil {
		t.Fatalf("collect access switch: %v", err)
	}
	if accSnap.PoeBudgetW != 370 || accSnap.PoeUsedW <= 0 {
		t.Fatalf("expected PoE budget=370W and used>0 on access switch, got budget=%d used=%d",
			accSnap.PoeBudgetW, accSnap.PoeUsedW)
	}
	delivering := 0
	for _, it := range accSnap.Interfaces {
		if it.PoeStatus == "delivering" && it.PoePowerW > 0 {
			delivering++
		}
		if it.STPState == "" && it.IfType == 6 {
			t.Fatalf("expected STPState populated on port %s", it.Name)
		}
	}
	if delivering == 0 {
		t.Fatal("expected AP/Camera ports to report PoE delivering watts")
	}
}
