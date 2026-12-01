package biz

import (
	"fmt"
	"strconv"
	"strings"
)

// sanitizeControlLine 校验管控参数/接口名不包含换行符、NUL、管道或分号注入字符。
func sanitizeControlLine(s string) (string, error) {
	s = strings.TrimSpace(s)
	for _, r := range s {
		if r == '\n' || r == '\r' || r == 0 || r == ';' || r == '|' || r == '`' {
			return "", ErrControlInvalidState
		}
	}
	return s, nil
}

func xmlEscape(s string) string {
	repl := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return repl.Replace(s)
}

func formatDotMAC(mac string) string {
	m := NormalizeMAC(mac)
	if m == "" {
		return ""
	}
	h := strings.ReplaceAll(m, ":", "")
	return h[0:4] + "." + h[4:8] + "." + h[8:12]
}

// buildVendorCommand 按设备厂商与写协议生成正向执行载荷与对称回滚载荷。
// 支持协议: netconf / ssh / snmp / sim
// 支持厂商方言: Huawei (VRP), H3C (Comware), Cisco/Arista/ZTE (IOS), Ruijie (RGOS), Juniper (Junos)
func buildVendorCommand(vendor, action, proto string, ifIndex int, ifName, epMAC, param, prev string) (preview, rollback string, err error) {
	cleanIf, err := sanitizeControlLine(ifName)
	if err != nil {
		return "", "", err
	}
	cleanParam, err := sanitizeControlLine(param)
	if err != nil {
		return "", "", err
	}
	cleanPrev, err := sanitizeControlLine(prev)
	if err != nil {
		return "", "", err
	}

	if proto == ProtoSNMP {
		return buildSNMPSetCommand(action, ifIndex, cleanParam, cleanPrev)
	}
	if proto == ProtoNetconf {
		return buildNetconfCommand(vendor, action, cleanIf, cleanParam, cleanPrev)
	}

	switch strings.ToLower(strings.TrimSpace(vendor)) {
	case "cisco", "arista", "zte":
		return buildCiscoIOSCommand(action, cleanIf, epMAC, cleanParam, cleanPrev)
	case "ruijie":
		return buildRuijieRGOSCommand(action, cleanIf, epMAC, cleanParam, cleanPrev)
	case "h3c":
		return buildH3CComwareCommand(action, cleanIf, epMAC, cleanParam, cleanPrev)
	default:
		return buildHuaweiVRPCommand(action, cleanIf, epMAC, cleanParam, cleanPrev)
	}
}

// buildHuaweiCommand 保持向后兼容辅助函数名(默认华为方言)。
func buildHuaweiCommand(action, proto, ifName, epMAC, param, prev string) (string, string, error) {
	return buildVendorCommand("Huawei", action, proto, 1, ifName, epMAC, param, prev)
}

func buildSNMPSetCommand(action string, ifIndex int, param, prev string) (string, string, error) {
	if ifIndex <= 0 {
		return "", "", ErrControlInvalidState
	}
	switch action {
	case ActionShutdownPort:
		return fmt.Sprintf("SNMPSET int 1.3.6.1.2.1.2.2.1.7.%d = 2", ifIndex),
			fmt.Sprintf("SNMPSET int 1.3.6.1.2.1.2.2.1.7.%d = 1", ifIndex), nil
	case ActionUndoShutdownPort:
		return fmt.Sprintf("SNMPSET int 1.3.6.1.2.1.2.2.1.7.%d = 1", ifIndex),
			fmt.Sprintf("SNMPSET int 1.3.6.1.2.1.2.2.1.7.%d = 2", ifIndex), nil
	case ActionSetPortDesc:
		if param == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("SNMPSET str 1.3.6.1.2.1.31.1.1.1.18.%d = %s", ifIndex, param),
			fmt.Sprintf("SNMPSET str 1.3.6.1.2.1.31.1.1.1.18.%d = %s", ifIndex, prev), nil
	case ActionPoeReset:
		return fmt.Sprintf("SNMPSET int 1.3.6.1.2.1.105.1.1.1.3.1.%d = 2\nSNMPSET int 1.3.6.1.2.1.105.1.1.1.3.1.%d = 1", ifIndex, ifIndex),
			fmt.Sprintf("SNMPSET int 1.3.6.1.2.1.105.1.1.1.3.1.%d = 1", ifIndex), nil
	default:
		return "", "", ErrControlInvalidState
	}
}

func buildNetconfCommand(vendor, action, ifName, param, prev string) (string, string, error) {
	isHuawei := strings.EqualFold(strings.TrimSpace(vendor), "huawei") || vendor == ""
	switch action {
	case ActionShutdownPort:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		if isHuawei {
			return netconfIfAdmin(ifName, "down"), netconfIfAdmin(ifName, "up"), nil
		}
		return netconfIETFIfEnabled(ifName, false), netconfIETFIfEnabled(ifName, true), nil
	case ActionUndoShutdownPort:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		if isHuawei {
			return netconfIfAdmin(ifName, "up"), netconfIfAdmin(ifName, "down"), nil
		}
		return netconfIETFIfEnabled(ifName, true), netconfIETFIfEnabled(ifName, false), nil
	case ActionSetPortDesc:
		if ifName == "" || param == "" {
			return "", "", ErrControlInvalidState
		}
		return netconfIETFIfDesc(ifName, param), netconfIETFIfDesc(ifName, prev), nil
	default:
		// 其余二层私有动作(改 VLAN / 黑洞 MAC / PoE 重启)强制要求走 SSH 或 SNMP,禁止生成非法 XML
		return "", "", ErrControlInvalidState
	}
}

func netconfIfAdmin(ifName, status string) string {
	return fmt.Sprintf(`<edit-config><target><running/></target><config><ifm xmlns="urn:huawei:yang:huawei-ifm"><interfaces><interface><name>%s</name><ifAdminStatus>%s</ifAdminStatus></interface></interfaces></ifm></config></edit-config>`,
		xmlEscape(ifName), xmlEscape(status))
}

func netconfIETFIfEnabled(ifName string, enabled bool) string {
	val := "false"
	if enabled {
		val = "true"
	}
	return fmt.Sprintf(`<edit-config><target><running/></target><config><interfaces xmlns="urn:ietf:params:xml:ns:yang:ietf-interfaces"><interface><name>%s</name><enabled>%s</enabled></interface></interfaces></config></edit-config>`,
		xmlEscape(ifName), val)
}

func netconfIETFIfDesc(ifName, desc string) string {
	return fmt.Sprintf(`<edit-config><target><running/></target><config><interfaces xmlns="urn:ietf:params:xml:ns:yang:ietf-interfaces"><interface><name>%s</name><description>%s</description></interface></interfaces></config></edit-config>`,
		xmlEscape(ifName), xmlEscape(desc))
}

func parseVLANOrFail(s string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || v < 1 || v > 4094 {
		return 0, ErrControlInvalidState
	}
	return v, nil
}

func defaultVLANStr(prev string) string {
	if v, err := strconv.Atoi(strings.TrimSpace(prev)); err == nil && v >= 1 && v <= 4094 {
		return strconv.Itoa(v)
	}
	return "1"
}

func buildHuaweiVRPCommand(action, ifName, epMAC, param, prev string) (string, string, error) {
	hwMAC := formatHuaweiMAC(epMAC)
	switch action {
	case ActionShutdownPort:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("system-view\ninterface %s\n shutdown\nquit", ifName),
			fmt.Sprintf("system-view\ninterface %s\n undo shutdown\nquit", ifName), nil
	case ActionUndoShutdownPort:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("system-view\ninterface %s\n undo shutdown\nquit", ifName),
			fmt.Sprintf("system-view\ninterface %s\n shutdown\nquit", ifName), nil
	case ActionPoeReset:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("system-view\ninterface %s\n undo poe enable\n poe enable\nquit", ifName),
			fmt.Sprintf("system-view\ninterface %s\n poe enable\nquit", ifName), nil
	case ActionSetPortVLAN:
		vlan, err := parseVLANOrFail(param)
		if ifName == "" || err != nil {
			return "", "", ErrControlInvalidState
		}
		oldVLAN := defaultVLANStr(prev)
		return fmt.Sprintf("system-view\ninterface %s\n port default vlan %d\nquit", ifName, vlan),
			fmt.Sprintf("system-view\ninterface %s\n port default vlan %s\nquit", ifName, oldVLAN), nil
	case ActionSetPortDesc:
		if ifName == "" || param == "" {
			return "", "", ErrControlInvalidState
		}
		rb := fmt.Sprintf("system-view\ninterface %s\n undo description\nquit", ifName)
		if prev != "" {
			rb = fmt.Sprintf("system-view\ninterface %s\n description %s\nquit", ifName, prev)
		}
		return fmt.Sprintf("system-view\ninterface %s\n description %s\nquit", ifName, param), rb, nil
	case ActionBlockEndpoint:
		if hwMAC == "" {
			return "", "", ErrControlInvalidState
		}
		vlan := defaultVLANStr(firstNonEmpty(param, prev))
		return fmt.Sprintf("system-view\nmac-address blackhole %s vlan %s\nquit", hwMAC, vlan),
			fmt.Sprintf("system-view\nundo mac-address blackhole %s vlan %s\nquit", hwMAC, vlan), nil
	case ActionUnblockEndpoint:
		if hwMAC == "" {
			return "", "", ErrControlInvalidState
		}
		vlan := defaultVLANStr(firstNonEmpty(param, prev))
		return fmt.Sprintf("system-view\nundo mac-address blackhole %s vlan %s\nquit", hwMAC, vlan),
			fmt.Sprintf("system-view\nmac-address blackhole %s vlan %s\nquit", hwMAC, vlan), nil
	default:
		return "", "", ErrControlInvalidState
	}
}

func buildH3CComwareCommand(action, ifName, epMAC, param, prev string) (string, string, error) {
	hwMAC := formatHuaweiMAC(epMAC)
	switch action {
	case ActionShutdownPort:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("system-view\ninterface %s\n shutdown\nquit", ifName),
			fmt.Sprintf("system-view\ninterface %s\n undo shutdown\nquit", ifName), nil
	case ActionUndoShutdownPort:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("system-view\ninterface %s\n undo shutdown\nquit", ifName),
			fmt.Sprintf("system-view\ninterface %s\n shutdown\nquit", ifName), nil
	case ActionPoeReset:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("system-view\ninterface %s\n undo poe enable\n poe enable\nquit", ifName),
			fmt.Sprintf("system-view\ninterface %s\n poe enable\nquit", ifName), nil
	case ActionSetPortVLAN:
		vlan, err := parseVLANOrFail(param)
		if ifName == "" || err != nil {
			return "", "", ErrControlInvalidState
		}
		oldVLAN := defaultVLANStr(prev)
		return fmt.Sprintf("system-view\ninterface %s\n port access vlan %d\nquit", ifName, vlan),
			fmt.Sprintf("system-view\ninterface %s\n port access vlan %s\nquit", ifName, oldVLAN), nil
	case ActionSetPortDesc:
		if ifName == "" || param == "" {
			return "", "", ErrControlInvalidState
		}
		rb := fmt.Sprintf("system-view\ninterface %s\n undo description\nquit", ifName)
		if prev != "" {
			rb = fmt.Sprintf("system-view\ninterface %s\n description %s\nquit", ifName, prev)
		}
		return fmt.Sprintf("system-view\ninterface %s\n description %s\nquit", ifName, param), rb, nil
	case ActionBlockEndpoint:
		if hwMAC == "" {
			return "", "", ErrControlInvalidState
		}
		vlan := defaultVLANStr(firstNonEmpty(param, prev))
		return fmt.Sprintf("system-view\nmac-address blackhole %s vlan %s\nquit", hwMAC, vlan),
			fmt.Sprintf("system-view\nundo mac-address blackhole %s vlan %s\nquit", hwMAC, vlan), nil
	case ActionUnblockEndpoint:
		if hwMAC == "" {
			return "", "", ErrControlInvalidState
		}
		vlan := defaultVLANStr(firstNonEmpty(param, prev))
		return fmt.Sprintf("system-view\nundo mac-address blackhole %s vlan %s\nquit", hwMAC, vlan),
			fmt.Sprintf("system-view\nmac-address blackhole %s vlan %s\nquit", hwMAC, vlan), nil
	default:
		return "", "", ErrControlInvalidState
	}
}

func buildCiscoIOSCommand(action, ifName, epMAC, param, prev string) (string, string, error) {
	dotMAC := formatDotMAC(epMAC)
	switch action {
	case ActionShutdownPort:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("configure terminal\ninterface %s\n shutdown\nexit", ifName),
			fmt.Sprintf("configure terminal\ninterface %s\n no shutdown\nexit", ifName), nil
	case ActionUndoShutdownPort:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("configure terminal\ninterface %s\n no shutdown\nexit", ifName),
			fmt.Sprintf("configure terminal\ninterface %s\n shutdown\nexit", ifName), nil
	case ActionPoeReset:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("configure terminal\ninterface %s\n power inline never\n power inline auto\nexit", ifName),
			fmt.Sprintf("configure terminal\ninterface %s\n power inline auto\nexit", ifName), nil
	case ActionSetPortVLAN:
		vlan, err := parseVLANOrFail(param)
		if ifName == "" || err != nil {
			return "", "", ErrControlInvalidState
		}
		oldVLAN := defaultVLANStr(prev)
		return fmt.Sprintf("configure terminal\ninterface %s\n switchport access vlan %d\nexit", ifName, vlan),
			fmt.Sprintf("configure terminal\ninterface %s\n switchport access vlan %s\nexit", ifName, oldVLAN), nil
	case ActionSetPortDesc:
		if ifName == "" || param == "" {
			return "", "", ErrControlInvalidState
		}
		rb := fmt.Sprintf("configure terminal\ninterface %s\n no description\nexit", ifName)
		if prev != "" {
			rb = fmt.Sprintf("configure terminal\ninterface %s\n description %s\nexit", ifName, prev)
		}
		return fmt.Sprintf("configure terminal\ninterface %s\n description %s\nexit", ifName, param), rb, nil
	case ActionBlockEndpoint:
		if dotMAC == "" {
			return "", "", ErrControlInvalidState
		}
		vlan := defaultVLANStr(firstNonEmpty(param, prev))
		return fmt.Sprintf("configure terminal\nmac address-table static %s vlan %s drop", dotMAC, vlan),
			fmt.Sprintf("configure terminal\nno mac address-table static %s vlan %s drop", dotMAC, vlan), nil
	case ActionUnblockEndpoint:
		if dotMAC == "" {
			return "", "", ErrControlInvalidState
		}
		vlan := defaultVLANStr(firstNonEmpty(param, prev))
		return fmt.Sprintf("configure terminal\nno mac address-table static %s vlan %s drop", dotMAC, vlan),
			fmt.Sprintf("configure terminal\nmac address-table static %s vlan %s drop", dotMAC, vlan), nil
	default:
		return "", "", ErrControlInvalidState
	}
}

func buildRuijieRGOSCommand(action, ifName, epMAC, param, prev string) (string, string, error) {
	dotMAC := formatDotMAC(epMAC)
	switch action {
	case ActionPoeReset:
		if ifName == "" {
			return "", "", ErrControlInvalidState
		}
		return fmt.Sprintf("configure terminal\ninterface %s\n poe disable\n poe enable\nexit", ifName),
			fmt.Sprintf("configure terminal\ninterface %s\n poe enable\nexit", ifName), nil
	case ActionBlockEndpoint:
		if dotMAC == "" {
			return "", "", ErrControlInvalidState
		}
		vlan := defaultVLANStr(firstNonEmpty(param, prev))
		return fmt.Sprintf("configure terminal\nmac-address-table static %s vlan %s drop", dotMAC, vlan),
			fmt.Sprintf("configure terminal\nno mac-address-table static %s vlan %s drop", dotMAC, vlan), nil
	case ActionUnblockEndpoint:
		if dotMAC == "" {
			return "", "", ErrControlInvalidState
		}
		vlan := defaultVLANStr(firstNonEmpty(param, prev))
		return fmt.Sprintf("configure terminal\nno mac-address-table static %s vlan %s drop", dotMAC, vlan),
			fmt.Sprintf("configure terminal\nmac-address-table static %s vlan %s drop", dotMAC, vlan), nil
	default:
		return buildCiscoIOSCommand(action, ifName, epMAC, param, prev)
	}
}
