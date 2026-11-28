import type { Device, DeviceBoard, DeviceInterface } from '@/services/hoptrace';

export interface ParsedPortName {
  prefix: string;
  canonicalPrefix: string;
  slot: number;
  subslot: number;
  port: number;
  isOptical: boolean;
}

export interface PortSlotView {
  name: string;
  shortLabel: string;
  portNumber: number;
  isOptical: boolean;
  iface?: DeviceInterface;
}

export interface BoardView {
  key: string;
  slot: number;
  subslot: number;
  name: string;
  primaryPrefix: string;
  uplinkPrefix?: string;
  primaryPorts: PortSlotView[];
  uplinkPorts: PortSlotView[];
  source: 'configured' | 'auto';
}

export const BOARD_PREFIX_OPTIONS = [
  { label: 'GigabitEthernet (千兆电/光)', value: 'GigabitEthernet' },
  { label: 'XGigabitEthernet (万兆光)', value: 'XGigabitEthernet' },
  { label: 'Ten-GigabitEthernet (H3C 万兆)', value: 'Ten-GigabitEthernet' },
  { label: '10GE (万兆光)', value: '10GE' },
  { label: '25GE (25G 光口)', value: '25GE' },
  { label: '40GE (40G 光口)', value: '40GE' },
  { label: '100GE (100G 光口)', value: '100GE' },
  { label: 'Ethernet (以太网)', value: 'Ethernet' },
  { label: 'FastEthernet (百兆电)', value: 'FastEthernet' },
];

export const BOARD_PRESETS: { key: string; label: string; boards: DeviceBoard[] }[] = [
  {
    key: '24ge_4xge',
    label: '1U 盒式：24×GigabitEthernet + 4×XGigabitEthernet',
    boards: [
      {
        slot: 0,
        subslot: 0,
        name: '24G电 + 4×10G光',
        prefix: 'GigabitEthernet',
        portCount: 24,
        startPort: 1,
        uplinkPrefix: 'XGigabitEthernet',
        uplinkCount: 4,
        uplinkStart: 1,
      },
    ],
  },
  {
    key: '48ge_4xge',
    label: '1U 盒式：48×GigabitEthernet + 4×XGigabitEthernet',
    boards: [
      {
        slot: 0,
        subslot: 0,
        name: '48G电 + 4×10G光',
        prefix: 'GigabitEthernet',
        portCount: 48,
        startPort: 1,
        uplinkPrefix: 'XGigabitEthernet',
        uplinkCount: 4,
        uplinkStart: 1,
      },
    ],
  },
  {
    key: 'stack_2x24',
    label: '2台堆叠：Slot 1/0 & Slot 2/0 (各 24GE + 4XGE)',
    boards: [
      {
        slot: 1,
        subslot: 0,
        name: '成员 1 (24GE+4XGE)',
        prefix: 'GigabitEthernet',
        portCount: 24,
        startPort: 1,
        uplinkPrefix: 'XGigabitEthernet',
        uplinkCount: 4,
        uplinkStart: 1,
      },
      {
        slot: 2,
        subslot: 0,
        name: '成员 2 (24GE+4XGE)',
        prefix: 'GigabitEthernet',
        portCount: 24,
        startPort: 1,
        uplinkPrefix: 'XGigabitEthernet',
        uplinkCount: 4,
        uplinkStart: 1,
      },
    ],
  },
  {
    key: 'chassis_3board',
    label: '框式核心 3业务板：2×24GE+4XGE + 1×24XGE',
    boards: [
      {
        slot: 1,
        subslot: 0,
        name: 'LPU-1 24口千兆板',
        prefix: 'GigabitEthernet',
        portCount: 24,
        startPort: 1,
        uplinkPrefix: 'XGigabitEthernet',
        uplinkCount: 4,
        uplinkStart: 1,
      },
      {
        slot: 2,
        subslot: 0,
        name: 'LPU-2 24口千兆板',
        prefix: 'GigabitEthernet',
        portCount: 24,
        startPort: 1,
        uplinkPrefix: 'XGigabitEthernet',
        uplinkCount: 4,
        uplinkStart: 1,
      },
      {
        slot: 3,
        subslot: 0,
        name: 'LPU-3 24口万兆光板',
        prefix: 'XGigabitEthernet',
        portCount: 24,
        startPort: 1,
        uplinkPrefix: '40GE',
        uplinkCount: 2,
        uplinkStart: 1,
      },
    ],
  },
];

export function normalizePrefix(raw: string): string {
  const s = raw.trim().toLowerCase();
  if (s === 'ge' || s === 'gi' || s === 'gig' || s === 'gigabitethernet') return 'GigabitEthernet';
  if (s === 'xge' || s === 'xgigabitethernet') return 'XGigabitEthernet';
  if (s === 'te' || s === 'tengigabitethernet' || s === 'ten-gigabitethernet' || s === '10ge') return 'XGigabitEthernet';
  if (s === '25ge' || s === 'twentyfivegige') return '25GE';
  if (s === '40ge' || s === 'fortygige' || s === 'forty-gigabitethernet') return '40GE';
  if (s === '100ge' || s === 'hundredgige') return '100GE';
  if (s === 'fa' || s === 'fastethernet') return 'FastEthernet';
  if (s === 'eth' || s === 'ethernet') return 'Ethernet';
  return raw.trim();
}

export function isOpticalPrefix(prefix: string): boolean {
  const p = prefix.toLowerCase();
  return (
    p.includes('xgig') ||
    p.includes('ten-gig') ||
    p.includes('10ge') ||
    p.includes('25ge') ||
    p.includes('40ge') ||
    p.includes('100ge') ||
    p.includes('sfp') ||
    p.includes('fiber')
  );
}

export function shortPrefix(prefix: string): string {
  const p = normalizePrefix(prefix);
  switch (p) {
    case 'GigabitEthernet':
      return 'GE';
    case 'XGigabitEthernet':
      return 'XGE';
    case 'FastEthernet':
      return 'FE';
    case 'Ethernet':
      return 'Eth';
    default:
      return p;
  }
}

/** 解析 (X)GigabitEthernet x/x/x 或 Eth x/y 格式的物理接口名 */
export function parseInterfaceName(name: string): ParsedPortName | null {
  const trimmed = (name || '').trim();
  // 跳过明显逻辑口（Vlanif / LoopBack / NULL / Eth-Trunk / Bridge-Aggregation / MEth 等）
  if (/^(vlan|loop|null|eth-trunk|port-channel|bridge-agg|tunnel|inloop|console|aux|meth|mgmt)/i.test(trimmed)) {
    return null;
  }
  const m3 = trimmed.match(/^([A-Za-z0-9-]+?)\s*(\d+)\/(\d+)\/(\d+)$/);
  if (m3) {
    const prefix = m3[1];
    return {
      prefix,
      canonicalPrefix: normalizePrefix(prefix),
      slot: Number(m3[2]),
      subslot: Number(m3[3]),
      port: Number(m3[4]),
      isOptical: isOpticalPrefix(prefix),
    };
  }
  const m2 = trimmed.match(/^([A-Za-z0-9-]+?)\s*(\d+)\/(\d+)$/);
  if (m2) {
    const prefix = m2[1];
    return {
      prefix,
      canonicalPrefix: normalizePrefix(prefix),
      slot: Number(m2[2]),
      subslot: 0,
      port: Number(m2[3]),
      isOptical: isOpticalPrefix(prefix),
    };
  }
  return null;
}

function buildInterfaceIndex(interfaces: DeviceInterface[]): Map<string, DeviceInterface> {
  const map = new Map<string, DeviceInterface>();
  for (const it of interfaces) {
    const rawKey = (it.name || '').trim().toLowerCase();
    if (rawKey) map.set(rawKey, it);
    const parsed = parseInterfaceName(it.name);
    if (parsed) {
      const canon = `${parsed.canonicalPrefix.toLowerCase()}:${parsed.slot}/${parsed.subslot}/${parsed.port}`;
      map.set(canon, it);
      const loose = `${parsed.slot}/${parsed.subslot}/${parsed.port}`;
      if (!map.has(loose)) map.set(loose, it);
    }
  }
  return map;
}

function lookupInterface(
  index: Map<string, DeviceInterface>,
  prefix: string,
  slot: number,
  subslot: number,
  port: number,
): DeviceInterface | undefined {
  const full = `${prefix}${slot}/${subslot}/${port}`.toLowerCase();
  if (index.has(full)) return index.get(full);
  const canon = `${normalizePrefix(prefix).toLowerCase()}:${slot}/${subslot}/${port}`;
  if (index.has(canon)) return index.get(canon);
  return undefined;
}

/** 从 SNMP 采集的真实接口自动反推出建议的 DeviceBoard 配置 */
export function inferBoardsFromInterfaces(interfaces: DeviceInterface[]): DeviceBoard[] {
  const groups = new Map<
    string,
    { slot: number; subslot: number; byPrefix: Map<string, number[]> }
  >();

  for (const it of interfaces) {
    const parsed = parseInterfaceName(it.name);
    if (!parsed) continue;
    const key = `${parsed.slot}/${parsed.subslot}`;
    let g = groups.get(key);
    if (!g) {
      g = { slot: parsed.slot, subslot: parsed.subslot, byPrefix: new Map() };
      groups.set(key, g);
    }
    const list = g.byPrefix.get(parsed.canonicalPrefix) || [];
    list.push(parsed.port);
    g.byPrefix.set(parsed.canonicalPrefix, list);
  }

  const out: DeviceBoard[] = [];
  const sorted = [...groups.values()].sort((a, b) => a.slot - b.slot || a.subslot - b.subslot);

  for (const g of sorted) {
    const entries = [...g.byPrefix.entries()].sort((a, b) => {
      // 电口/千兆优先作为主端口，高速光口作为上联口
      const optDiff = Number(isOpticalPrefix(a[0])) - Number(isOpticalPrefix(b[0]));
      if (optDiff !== 0) return optDiff;
      return b[1].length - a[1].length;
    });
    if (entries.length === 0) continue;
    const [pPrefix, pPorts] = entries[0];
    pPorts.sort((a, b) => a - b);
    const pStart = pPorts[0];
    const pCount = Math.max(pPorts.length, pPorts[pPorts.length - 1] - pStart + 1);

    let uPrefix = '';
    let uCount = 0;
    let uStart = 1;
    if (entries.length > 1) {
      const [up, uPorts] = entries[1];
      uPorts.sort((a, b) => a - b);
      uPrefix = up;
      uStart = uPorts[0];
      uCount = Math.max(uPorts.length, uPorts[uPorts.length - 1] - uStart + 1);
    }

    out.push({
      slot: g.slot,
      subslot: g.subslot,
      name: `槽位 ${g.slot}/${g.subslot}`,
      prefix: pPrefix,
      portCount: Math.min(64, pCount),
      startPort: pStart,
      uplinkPrefix: uPrefix,
      uplinkCount: Math.min(24, uCount),
      uplinkStart: uStart,
    });
  }
  return out;
}

/** 生成设备的背板可视化视图（优先使用手工配置的 boards，否则自动从真实接口分组） */
export function buildDeviceBoardViews(device: Device, interfaces: DeviceInterface[] = []): BoardView[] {
  const ifIndex = buildInterfaceIndex(interfaces);
  const configured = device.boards && device.boards.length > 0;
  const boards = configured ? device.boards! : inferBoardsFromInterfaces(interfaces);

  if (boards.length === 0) return [];

  return boards.map((b, idx) => {
    const slot = b.slot ?? 0;
    const subslot = b.subslot ?? 0;
    const prefix = b.prefix || 'GigabitEthernet';
    const startPort = b.startPort > 0 ? b.startPort : 1;
    const primaryCount = Math.max(0, Math.min(64, b.portCount || 0));
    const primaryOptical = isOpticalPrefix(prefix);

    const primaryPorts: PortSlotView[] = [];
    for (let i = 0; i < primaryCount; i++) {
      const pNum = startPort + i;
      const iface = lookupInterface(ifIndex, prefix, slot, subslot, pNum);
      primaryPorts.push({
        name: iface?.name || `${prefix}${slot}/${subslot}/${pNum}`,
        shortLabel: `${shortPrefix(prefix)}${slot}/${subslot}/${pNum}`,
        portNumber: pNum,
        isOptical: primaryOptical,
        iface,
      });
    }

    const uplinkPorts: PortSlotView[] = [];
    const uplinkCount = Math.max(0, Math.min(24, b.uplinkCount || 0));
    if (uplinkCount > 0) {
      const uPrefix = b.uplinkPrefix || 'XGigabitEthernet';
      const uStart = b.uplinkStart > 0 ? b.uplinkStart : 1;
      for (let i = 0; i < uplinkCount; i++) {
        const pNum = uStart + i;
        const iface = lookupInterface(ifIndex, uPrefix, slot, subslot, pNum);
        uplinkPorts.push({
          name: iface?.name || `${uPrefix}${slot}/${subslot}/${pNum}`,
          shortLabel: `${shortPrefix(uPrefix)}${slot}/${subslot}/${pNum}`,
          portNumber: pNum,
          isOptical: true,
          iface,
        });
      }
    }

    return {
      key: `${slot}-${subslot}-${idx}`,
      slot,
      subslot,
      name: b.name || `槽位 ${slot}/${subslot}`,
      primaryPrefix: prefix,
      uplinkPrefix: uplinkCount > 0 ? b.uplinkPrefix || 'XGigabitEthernet' : undefined,
      primaryPorts,
      uplinkPorts,
      source: configured ? 'configured' : 'auto',
    };
  });
}
