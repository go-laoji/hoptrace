package biz

import (
	"strings"
	"testing"
)

func TestControlProtectionGuardrails(t *testing.T) {
	core := &Device{ID: 1, Name: "SW-Core", Role: RoleCore, Family: FamilySwitch, Managed: true}
	fw := &Device{ID: 2, Name: "FW-Edge", Role: RoleFirewall, Family: FamilyFirewall, Managed: true}
	acc := &Device{ID: 3, Name: "SW-Acc", Role: RoleAccess, Family: FamilySwitch, Managed: true}

	uplink := &Interface{DeviceID: 3, IfIndex: 24, Name: "GE0/0/24", Kind: IfKindUplink}
	edge := &Interface{DeviceID: 3, IfIndex: 1, Name: "GE0/0/1", Kind: IfKindEdge}

	if err := checkProtection(ActionShutdownPort, core, edge); err != ErrControlProtectedTarget {
		t.Fatalf("expected core switch to be protected, got %v", err)
	}
	if err := checkProtection(ActionBlockEndpoint, fw, edge); err != ErrControlProtectedTarget {
		t.Fatalf("expected firewall to be protected, got %v", err)
	}
	if err := checkProtection(ActionPoeReset, acc, uplink); err != ErrControlProtectedTarget {
		t.Fatalf("expected uplink port to be protected against PoE reset, got %v", err)
	}
	if err := checkProtection(ActionPoeReset, acc, edge); err != nil {
		t.Fatalf("expected access edge port PoE reset to be allowed, got %v", err)
	}
}

func TestMultiVendorControlDialectsSNMPSetAndInjectionGuard(t *testing.T) {
	// 1. Huawei VRP
	prev, rb, err := buildHuaweiCommand(ActionBlockEndpoint, ProtoSSH, "GE0/0/1", "f8:bc:12:11:22:01", "", "10")
	if err != nil || !strings.Contains(prev, "mac-address blackhole f8bc-1211-2201 vlan 10") || !strings.Contains(rb, "undo mac-address") {
		t.Fatalf("unexpected Huawei block cmd: err=%v prev=%s rb=%s", err, prev, rb)
	}

	// 2. Cisco IOS VLAN + PoE reset
	cPrev, cRb, err := buildVendorCommand("Cisco", ActionSetPortVLAN, ProtoSSH, 3, "Gi1/0/3", "", "20", "10")
	if err != nil || !strings.Contains(cPrev, "switchport access vlan 20") || !strings.Contains(cRb, "switchport access vlan 10") {
		t.Fatalf("unexpected Cisco VLAN cmd: err=%v prev=%s rb=%s", err, cPrev, cRb)
	}
	pPrev, _, err := buildVendorCommand("Cisco", ActionPoeReset, ProtoSSH, 3, "Gi1/0/3", "", "", "")
	if err != nil || !strings.Contains(pPrev, "power inline never") || !strings.Contains(pPrev, "power inline auto") {
		t.Fatalf("unexpected Cisco PoE reset cmd: err=%v prev=%s", err, pPrev)
	}

	// 3. H3C Comware VLAN
	hPrev, hRb, err := buildVendorCommand("H3C", ActionSetPortVLAN, ProtoSSH, 5, "GE1/0/5", "", "30", "15")
	if err != nil || !strings.Contains(hPrev, "port access vlan 30") || !strings.Contains(hRb, "port access vlan 15") {
		t.Fatalf("unexpected H3C VLAN cmd: err=%v prev=%s rb=%s", err, hPrev, hRb)
	}

	// 4. SNMP Set 跨厂商标准端口开关与 PoE 重启
	sPrev, sRb, err := buildVendorCommand("Ruijie", ActionShutdownPort, ProtoSNMP, 7, "Gi0/7", "", "", "")
	if err != nil || !strings.Contains(sPrev, "1.3.6.1.2.1.2.2.1.7.7 = 2") || !strings.Contains(sRb, "= 1") {
		t.Fatalf("unexpected SNMP Set cmd: err=%v prev=%s rb=%s", err, sPrev, sRb)
	}

	// 5. 防换行/XML 注入拦截
	if _, _, err := buildVendorCommand("Huawei", ActionSetPortDesc, ProtoSSH, 1, "GE0/0/1", "", "PC01\nundo shutdown", ""); err == nil {
		t.Fatal("expected newline command injection to be rejected")
	}
	ncPrev, _, err := buildVendorCommand("Cisco", ActionSetPortDesc, ProtoNetconf, 1, "Gi0/1", "", "Room <A&B>", "")
	if err != nil || !strings.Contains(ncPrev, "Room &lt;A&amp;B&gt;") {
		t.Fatalf("expected XML escaping in NETCONF description: err=%v xml=%s", err, ncPrev)
	}
}
