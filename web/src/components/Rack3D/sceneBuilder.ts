import * as THREE from 'three';
import {
  buildDeviceBoardViews,
  isOpticalPrefix,
  normalizePrefix,
  parseInterfaceName,
} from '@/components/DevicePortPanel/boardUtils';
import type { Device, DeviceInterface, Endpoint, Rack, RackLink, RackScene } from '@/services/hoptrace';

// 标准 EIA-310 1U 高度（米）
export const U_HEIGHT = 0.0445;
export const RACK_BASE_HEIGHT = 0.06;
export const RACK_TOP_HEIGHT = 0.07;
export const RACK_COL_GAP = 0.92;
export const RACK_ROW_GAP = 2.1;

export interface CableMediaInfo {
  media: 'fiber-40g' | 'fiber-10g' | 'copper-uplink' | 'copper-access';
  label: string;
  color: string;
  radius: number;
  isFiber: boolean;
}

export interface RackSlotPlaneMeta {
  rack: Rack;
  rx: number;
  rz: number;
  uTotal: number;
  equipW: number;
  frontSlotZ: number;
  occupiedU: Set<number>;
}

export interface PickMeta {
  kind: 'rack' | 'device' | 'endpoint' | 'link' | 'slot' | 'slotPlane';
  rack?: Rack;
  device?: Device;
  endpoint?: Endpoint;
  link?: RackLink;
  mediaInfo?: CableMediaInfo;
  uStart?: number;
  maxAvailableU?: number;
  slotPlane?: RackSlotPlaneMeta;
}

export interface BuiltSceneResult {
  root: THREE.Group;
  pickables: THREE.Object3D[];
  rackCenters: Map<string, THREE.Vector3>;
  deviceCenters: Map<string, THREE.Vector3>;
  endpointCenters: Map<string, THREE.Vector3>;
  boundsCenter: THREE.Vector3;
  boundsRadius: number;
  pulsingMaterials: THREE.MeshStandardMaterial[];
  applySelection: (opts: {
    selectedRackId?: string | null;
    selectedDeviceId?: string | null;
    selectedEndpointId?: string | null;
    selectedLinkId?: string | null;
    showLinks?: boolean;
    showLabels?: boolean;
  }) => void;
  dispose: () => void;
}

const FAMILY_ACCENT: Record<string, string> = {
  switch: '#38bdf8',
  firewall: '#f97316',
  router: '#22d3ee',
  'wlan-ac': '#c084fc',
  unknown: '#94a3b8',
};

const STATUS_COLOR: Record<string, string> = {
  online: '#22c55e',
  offline: '#ef4444',
  unknown: '#94a3b8',
};

const RACK_STATUS_COLOR: Record<string, string> = {
  normal: '#22c55e',
  warning: '#f59e0b',
  offline: '#ef4444',
};

/** 规范化接口名用于精确端口坐标匹配 (如 GE0/0/1 -> gigabitethernet:0/0/1) */
function canonicalPortKey(ifName?: string): string {
  const raw = (ifName || '').trim();
  if (!raw) return '';
  const parsed = parseInterfaceName(raw);
  if (parsed) {
    return `${parsed.canonicalPrefix.toLowerCase()}:${parsed.slot}/${parsed.subslot}/${parsed.port}`;
  }
  return raw.toLowerCase();
}

/** 识别链路的物理线缆介质（光纤 vs 电口网线） */
export function classifyCableMedia(link: RackLink): CableMediaInfo {
  const names = `${link.aIfName || ''} ${link.bIfName || ''}`.toLowerCase();
  if (/(40ge|100ge|forty|hundred|qsfp)/i.test(names)) {
    return {
      media: 'fiber-40g',
      label: '单模光纤 (40G/100G QSFP)',
      color: '#eab308',
      radius: 0.0056,
      isFiber: true,
    };
  }
  if (isOpticalPrefix(link.aIfName || '') || isOpticalPrefix(link.bIfName || '')) {
    return {
      media: 'fiber-10g',
      label: '多模光纤 (10G/25G SFP+)',
      color: '#06b6d4',
      radius: 0.0052,
      isFiber: true,
    };
  }
  if (link.aIsEndpoint || link.bIsEndpoint || link.kind === 'access') {
    return {
      media: 'copper-access',
      label: '电口网线 (服务器接入 Cat6)',
      color: '#16a34a',
      radius: 0.0068,
      isFiber: false,
    };
  }
  return {
    media: 'copper-uplink',
    label: '电口网线 (GE/RJ45 Cat6)',
    color: '#2563eb',
    radius: 0.0068,
    isFiber: false,
  };
}

/** 将正交折线路径转换为带平滑圆角的 3D CurvePath（整齐的结构化布线效果） */
function buildRoundedOrthogonalPath(waypoints: THREE.Vector3[], cornerRadius = 0.025): THREE.CurvePath<THREE.Vector3> {
  // 去除连续重复点
  const pts: THREE.Vector3[] = [];
  for (const p of waypoints) {
    if (pts.length === 0 || pts[pts.length - 1].distanceTo(p) > 0.002) {
      pts.push(p.clone());
    }
  }
  const path = new THREE.CurvePath<THREE.Vector3>();
  if (pts.length < 2) return path;
  if (pts.length === 2) {
    path.add(new THREE.LineCurve3(pts[0], pts[1]));
    return path;
  }

  let cursor = pts[0].clone();
  for (let i = 1; i < pts.length - 1; i++) {
    const prev = pts[i - 1];
    const curr = pts[i];
    const next = pts[i + 1];
    const d1 = prev.distanceTo(curr);
    const d2 = curr.distanceTo(next);
    const r = Math.min(cornerRadius, d1 * 0.42, d2 * 0.42);
    if (r < 0.003) {
      path.add(new THREE.LineCurve3(cursor, curr));
      cursor = curr.clone();
      continue;
    }
    const dirIn = new THREE.Vector3().subVectors(curr, prev).normalize();
    const dirOut = new THREE.Vector3().subVectors(next, curr).normalize();
    const pBefore = curr.clone().addScaledVector(dirIn, -r);
    const pAfter = curr.clone().addScaledVector(dirOut, r);

    if (cursor.distanceTo(pBefore) > 0.001) {
      path.add(new THREE.LineCurve3(cursor, pBefore));
    }
    path.add(new THREE.QuadraticBezierCurve3(pBefore, curr, pAfter));
    cursor = pAfter;
  }
  const last = pts[pts.length - 1];
  if (cursor.distanceTo(last) > 0.001) {
    path.add(new THREE.LineCurve3(cursor, last));
  }
  return path;
}

function createURulerTexture(uHeight: number): THREE.CanvasTexture {
  const width = 64;
  const pxPerU = 28;
  const height = Math.max(256, uHeight * pxPerU);
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d')!;

  ctx.fillStyle = '#f8fafc';
  ctx.fillRect(0, 0, width, height);

  ctx.strokeStyle = '#cbd5e1';
  ctx.lineWidth = 1;
  ctx.font = 'bold 14px ui-monospace, SFMono-Regular, Menlo, monospace';
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';

  for (let u = 1; u <= uHeight; u++) {
    const yBottom = height - (u - 1) * pxPerU;
    const yTop = height - u * pxPerU;
    const yMid = (yBottom + yTop) / 2;

    if (u % 2 === 0) {
      ctx.fillStyle = '#e2e8f0';
      ctx.fillRect(0, yTop, width, pxPerU);
    }

    ctx.beginPath();
    ctx.moveTo(0, yTop);
    ctx.lineTo(width, yTop);
    ctx.stroke();

    ctx.fillStyle = u % 5 === 0 ? '#0f172a' : '#475569';
    ctx.fillText(String(u), width / 2, yMid);
  }

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.anisotropy = 4;
  return tex;
}

function createRackHeaderTexture(rack: Rack): THREE.CanvasTexture {
  const canvas = document.createElement('canvas');
  canvas.width = 512;
  canvas.height = 112;
  const ctx = canvas.getContext('2d')!;

  ctx.fillStyle = '#ffffff';
  ctx.fillRect(0, 0, canvas.width, canvas.height);

  ctx.strokeStyle = '#cbd5e1';
  ctx.lineWidth = 4;
  ctx.strokeRect(2, 2, canvas.width - 4, canvas.height - 4);

  const stColor = RACK_STATUS_COLOR[rack.status] || '#22c55e';
  ctx.fillStyle = stColor;
  ctx.fillRect(0, 0, 14, canvas.height);

  ctx.fillStyle = '#0f172a';
  ctx.font = 'bold 30px -apple-system, BlinkMacSystemFont, sans-serif';
  ctx.textBaseline = 'top';
  const title = rack.code ? `${rack.code} · ${rack.name}` : rack.name;
  ctx.fillText(title.slice(0, 24), 26, 16);

  ctx.fillStyle = '#475569';
  ctx.font = '20px ui-monospace, SFMono-Regular, Menlo, monospace';
  const usageText = `${rack.usedU}/${rack.uHeight}U  ·  ${rack.onlineDeviceCount}/${rack.deviceCount} 在线`;
  ctx.fillText(usageText, 26, 60);

  const ratio = rack.uHeight > 0 ? Math.min(1, rack.usedU / rack.uHeight) : 0;
  ctx.fillStyle = '#e2e8f0';
  ctx.fillRect(26, 92, 460, 10);
  ctx.fillStyle = ratio > 0.85 ? '#ef4444' : ratio > 0.65 ? '#f59e0b' : '#22c55e';
  ctx.fillRect(26, 92, Math.max(4, Math.round(460 * ratio)), 10);

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.anisotropy = 4;
  return tex;
}

interface FaceplateBuildResult {
  texture: THREE.CanvasTexture;
  portUVs: Map<string, { u: number; v: number }>;
}

function createDeviceFaceplateTexture(
  device: Device,
  uHeight: number,
  deviceInterfaces: DeviceInterface[] = [],
): FaceplateBuildResult {
  const boards = buildDeviceBoardViews(device, deviceInterfaces);
  const portUVs = new Map<string, { u: number; v: number }>();
  const width = 768;
  const height = Math.max(88, Math.min(480, Math.max(uHeight, boards.length) * 80));
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d')!;

  const grad = ctx.createLinearGradient(0, 0, 0, height);
  grad.addColorStop(0, '#475569');
  grad.addColorStop(0.5, '#334155');
  grad.addColorStop(1, '#1e293b');
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, width, height);

  ctx.strokeStyle = '#94a3b8';
  ctx.lineWidth = 2;
  ctx.strokeRect(1, 1, width - 2, height - 2);

  const accent = FAMILY_ACCENT[device.family] || FAMILY_ACCENT.unknown;
  ctx.fillStyle = accent;
  ctx.fillRect(0, 0, width, 7);

  ctx.fillStyle = '#94a3b8';
  for (const x of [12, width - 12]) {
    ctx.beginPath();
    ctx.arc(x, height * 0.25, 4, 0, Math.PI * 2);
    ctx.arc(x, height * 0.75, 4, 0, Math.PI * 2);
    ctx.fill();
  }

  const stColor = STATUS_COLOR[device.status] || STATUS_COLOR.unknown;
  ctx.fillStyle = stColor;
  ctx.beginPath();
  ctx.arc(34, 30, 6, 0, Math.PI * 2);
  ctx.fill();

  ctx.fillStyle = '#f8fafc';
  ctx.font = 'bold 20px -apple-system, BlinkMacSystemFont, sans-serif';
  ctx.textBaseline = 'middle';
  ctx.fillText((device.name || device.mgmtIp || 'Device').slice(0, 16), 50, 30);

  ctx.fillStyle = '#cbd5e1';
  ctx.font = '14px ui-monospace, SFMono-Regular, Menlo, monospace';
  const sub = [device.mgmtIp, device.model].filter(Boolean).join(' · ');
  ctx.fillText(sub.slice(0, 22), 50, 56);

  const registerPortUV = (name: string, cx: number, cy: number) => {
    const uv = { u: cx / width, v: 1 - cy / height };
    const canon = canonicalPortKey(name);
    if (canon) portUVs.set(canon, uv);
    portUVs.set(name.trim().toLowerCase(), uv);
  };

  const portStartX = 276;
  const portAreaW = width - portStartX - 24;

  if (boards.length > 0) {
    const padTop = 12;
    const padBottom = 10;
    const boardGap = 6;
    const boardH = Math.max(
      28,
      Math.floor((height - padTop - padBottom - (boards.length - 1) * boardGap) / boards.length),
    );

    boards.forEach((b, bIdx) => {
      const by = padTop + bIdx * (boardH + boardGap);
      ctx.fillStyle = 'rgba(15, 23, 42, 0.55)';
      ctx.fillRect(portStartX, by, portAreaW, boardH);
      ctx.strokeStyle = '#64748b';
      ctx.lineWidth = 1;
      ctx.strokeRect(portStartX, by, portAreaW, boardH);

      ctx.fillStyle = '#38bdf8';
      ctx.font = 'bold 12px ui-monospace, SFMono-Regular, Menlo, monospace';
      ctx.textBaseline = 'middle';
      ctx.fillText(`S${b.slot}/${b.subslot}`, portStartX + 6, by + boardH / 2);

      const innerX = portStartX + 46;
      const innerW = portAreaW - 52;
      const hasUplink = b.uplinkPorts.length > 0;
      const uplinkW = hasUplink ? Math.min(116, b.uplinkPorts.length * 22 + 10) : 0;
      const primaryW = innerW - uplinkW - (hasUplink ? 8 : 0);

      const pCount = b.primaryPorts.length;
      if (pCount > 0) {
        const rows = pCount >= 12 ? 2 : 1;
        const cols = Math.ceil(pCount / rows);
        const gap = 3;
        const pw = Math.max(6, Math.min(16, Math.floor((primaryW - (cols - 1) * gap) / cols)));
        const ph = rows === 2 ? Math.max(7, Math.min(14, Math.floor((boardH - 10) / 2))) : Math.min(18, boardH - 10);
        const sy = by + (boardH - (rows * ph + (rows - 1) * 3)) / 2;

        b.primaryPorts.forEach((p, idx) => {
          const r = rows === 2 ? idx % 2 : 0;
          const c = rows === 2 ? Math.floor(idx / 2) : idx;
          const px = innerX + c * (pw + gap);
          const py = sy + r * (ph + 3);
          ctx.fillStyle = '#020617';
          ctx.fillRect(px, py, pw, ph);
          ctx.strokeStyle = p.isOptical ? '#06b6d4' : '#64748b';
          ctx.lineWidth = 1;
          ctx.strokeRect(px, py, pw, ph);
          if (p.iface?.operStatus === 'up') {
            ctx.fillStyle = p.iface.kind === 'uplink' || p.iface.kind === 'lag' ? '#38bdf8' : '#22c55e';
            ctx.fillRect(px + 1, py + 1, Math.max(3, pw - 4), 3);
          }
          registerPortUV(p.name, px + pw / 2, py + ph / 2);
          // 同时注册标准化名称（防配置前缀与采集简称不一致）
          registerPortUV(
            `${normalizePrefix(b.primaryPrefix)}${b.slot}/${b.subslot}/${p.portNumber}`,
            px + pw / 2,
            py + ph / 2,
          );
        });
      }

      if (hasUplink) {
        const ux = innerX + primaryW + 8;
        const uCount = b.uplinkPorts.length;
        const gap = 3;
        const pw = Math.max(8, Math.min(18, Math.floor((uplinkW - (uCount - 1) * gap) / uCount)));
        const ph = Math.min(18, boardH - 10);
        const sy = by + (boardH - ph) / 2;

        b.uplinkPorts.forEach((p, idx) => {
          const px = ux + idx * (pw + gap);
          ctx.fillStyle = '#0c4a6e';
          ctx.fillRect(px, sy, pw, ph);
          ctx.strokeStyle = '#06b6d4';
          ctx.lineWidth = 1;
          ctx.strokeRect(px, sy, pw, ph);
          if (p.iface?.operStatus === 'up') {
            ctx.fillStyle = '#38bdf8';
            ctx.fillRect(px + 2, sy + 2, Math.max(3, pw - 4), 3);
          }
          registerPortUV(p.name, px + pw / 2, sy + ph / 2);
          if (b.uplinkPrefix) {
            registerPortUV(
              `${normalizePrefix(b.uplinkPrefix)}${b.slot}/${b.subslot}/${p.portNumber}`,
              px + pw / 2,
              sy + ph / 2,
            );
          }
        });
      }
    });
  } else {
    const portCount = Math.min(24, Math.max(8, device.interfaceCount || (device.family === 'switch' ? 24 : 8)));
    const rows = portCount > 12 ? 2 : 1;
    const cols = Math.ceil(portCount / rows);
    const gap = 4;
    const pw = Math.min(18, Math.floor((portAreaW - (cols - 1) * gap) / cols));
    const ph = rows === 2 ? Math.min(16, Math.floor((height - 24) / 2)) : Math.min(20, height - 28);
    const startY = (height - (rows * ph + (rows - 1) * 6)) / 2;

    for (let r = 0; r < rows; r++) {
      for (let c = 0; c < cols; c++) {
        const idx = r * cols + c;
        if (idx >= portCount) break;
        const px = portStartX + c * (pw + gap);
        const py = startY + r * (ph + 6);

        ctx.fillStyle = '#020617';
        ctx.fillRect(px, py, pw, ph);
        ctx.strokeStyle = c >= cols - 4 && device.family === 'switch' ? '#06b6d4' : '#64748b';
        ctx.lineWidth = 1;
        ctx.strokeRect(px, py, pw, ph);

        if (device.status === 'online' && idx % 3 !== 2) {
          ctx.fillStyle = idx % 5 === 0 ? '#38bdf8' : '#22c55e';
          ctx.fillRect(px + 2, py + 2, 4, 3);
        }
        if (deviceInterfaces[idx]) {
          registerPortUV(deviceInterfaces[idx].name, px + pw / 2, py + ph / 2);
        }
      }
    }
  }

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.anisotropy = 4;
  return { texture: tex, portUVs };
}

/** 绘制机房服务器 / 可上架终端的 3D 前面板贴图（硬盘托架 + 状态灯 + NIC 网口） */
function createServerFaceplateTexture(ep: Endpoint, uHeight: number): FaceplateBuildResult {
  const portUVs = new Map<string, { u: number; v: number }>();
  const width = 768;
  const height = Math.max(88, Math.min(320, uHeight * 80));
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d')!;

  const grad = ctx.createLinearGradient(0, 0, 0, height);
  grad.addColorStop(0, '#3f3f46');
  grad.addColorStop(0.5, '#27272a');
  grad.addColorStop(1, '#18181b');
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, width, height);

  ctx.strokeStyle = '#a1a1aa';
  ctx.lineWidth = 2;
  ctx.strokeRect(1, 1, width - 2, height - 2);

  // 顶部紫色服务器标识条
  ctx.fillStyle = '#9333ea';
  ctx.fillRect(0, 0, width, 7);

  // 左侧电源/状态 LED 与名称
  const stColor = ep.status === 'online' ? '#22c55e' : '#ef4444';
  ctx.fillStyle = stColor;
  ctx.beginPath();
  ctx.arc(32, 30, 6, 0, Math.PI * 2);
  ctx.fill();

  ctx.fillStyle = '#fafafa';
  ctx.font = 'bold 20px -apple-system, BlinkMacSystemFont, sans-serif';
  ctx.textBaseline = 'middle';
  ctx.fillText((ep.name || ep.ip || ep.mac).slice(0, 18), 48, 30);

  ctx.fillStyle = '#d4d4d8';
  ctx.font = '14px ui-monospace, SFMono-Regular, Menlo, monospace';
  ctx.fillText([ep.ip, ep.vendor].filter(Boolean).join(' · ').slice(0, 24), 48, 56);

  // 中部硬盘托架阵列
  const bayStartX = 290;
  const bayCount = uHeight >= 2 ? 8 : 4;
  const bayCols = 4;
  const bayRows = Math.ceil(bayCount / bayCols);
  const bw = 72;
  const bh = Math.min(26, Math.floor((height - 26) / bayRows));
  const startY = (height - (bayRows * bh + (bayRows - 1) * 6)) / 2;
  for (let r = 0; r < bayRows; r++) {
    for (let c = 0; c < bayCols; c++) {
      const bx = bayStartX + c * (bw + 8);
      const by = startY + r * (bh + 6);
      ctx.fillStyle = '#09090b';
      ctx.fillRect(bx, by, bw, bh);
      ctx.strokeStyle = '#52525b';
      ctx.lineWidth = 1;
      ctx.strokeRect(bx, by, bw, bh);
      ctx.fillStyle = ep.status === 'online' ? '#22c55e' : '#52525b';
      ctx.fillRect(bx + 4, by + 4, 4, bh - 8);
    }
  }

  // 右侧 NIC0 / NIC1 网口
  const nicX = width - 92;
  const nicY = height / 2 - 12;
  for (let i = 0; i < 2; i++) {
    const px = nicX + i * 32;
    ctx.fillStyle = '#020617';
    ctx.fillRect(px, nicY, 24, 24);
    ctx.strokeStyle = i === 0 ? '#22c55e' : '#64748b';
    ctx.lineWidth = 1.5;
    ctx.strokeRect(px, nicY, 24, 24);
    if (i === 0 && ep.status === 'online') {
      ctx.fillStyle = '#22c55e';
      ctx.fillRect(px + 3, nicY + 3, 6, 4);
    }
    const uv = { u: (px + 12) / width, v: 1 - (nicY + 12) / height };
    portUVs.set(`nic${i}`, uv);
  }

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.anisotropy = 4;
  return { texture: tex, portUVs };
}

interface RackLayoutMeta {
  rack: Rack;
  rx: number;
  rz: number;
  rackW: number;
  rackD: number;
  totalH: number;
  leftDuctX: number;
  rightDuctX: number;
  frontZ: number;
}

export function buildRackSceneGraph(
  sceneData: RackScene,
  opts: {
    selectedRackId?: string | null;
    selectedDeviceId?: string | null;
    selectedEndpointId?: string | null;
    selectedLinkId?: string | null;
    showLinks?: boolean;
    showLabels?: boolean;
  },
): BuiltSceneResult {
  const root = new THREE.Group();
  const pickables: THREE.Object3D[] = [];
  const rackCenters = new Map<string, THREE.Vector3>();
  const deviceCenters = new Map<string, THREE.Vector3>();
  const endpointCenters = new Map<string, THREE.Vector3>();
  const rackMetaById = new Map<string, RackLayoutMeta>();

  // 精确端口 3D 坐标索引: key = "dev:<id>:<canonPort>" | "dev:<id>:__default__" | "ep:<id>:nic0"
  const portWorldAnchors = new Map<string, { pos: THREE.Vector3; rackId: string; isRear: boolean }>();
  const pulsingMaterials: THREE.MeshStandardMaterial[] = [];

  const geometries: THREE.BufferGeometry[] = [];
  const materials: THREE.Material[] = [];
  const textures: THREE.Texture[] = [];

  const trackGeo = <T extends THREE.BufferGeometry>(g: T): T => {
    geometries.push(g);
    return g;
  };
  const trackMat = <T extends THREE.Material>(m: T): T => {
    materials.push(m);
    return m;
  };
  const trackTex = <T extends THREE.Texture>(t: T): T => {
    textures.push(t);
    return t;
  };

  const racks = sceneData.racks || [];
  const devices = sceneData.devices || [];
  const endpoints = sceneData.endpoints || [];
  const links = sceneData.links || [];
  const allInterfaces = sceneData.interfaces || [];

  const interfacesByDevice = new Map<string, DeviceInterface[]>();
  for (const it of allInterfaces) {
    const list = interfacesByDevice.get(it.deviceId) || [];
    list.push(it);
    interfacesByDevice.set(it.deviceId, list);
  }

  const devicesByRack = new Map<string, Device[]>();
  for (const d of devices) {
    if (!d.rackId || d.rackId === '0') continue;
    const list = devicesByRack.get(d.rackId) || [];
    list.push(d);
    devicesByRack.set(d.rackId, list);
  }

  const endpointsByRack = new Map<string, Endpoint[]>();
  for (const e of endpoints) {
    if (!e.rackId || e.rackId === '0') continue;
    const list = endpointsByRack.get(e.rackId) || [];
    list.push(e);
    endpointsByRack.set(e.rackId, list);
  }

  // 按 row/col 排布机柜并居中
  const labelObjects: THREE.Object3D[] = [];
  const linkGroup = new THREE.Group();
  root.add(linkGroup);
  const rackWires = new Map<string, THREE.Object3D>();
  const deviceWires = new Map<string, THREE.Object3D>();
  const endpointWires = new Map<string, THREE.Object3D>();
  const linkMeshRecords: { mesh: THREE.Mesh; link: RackLink; colorHex: string; isFiber: boolean }[] = [];
  const cableMatPool = new Map<string, THREE.MeshStandardMaterial>();
  const getCableMat = (colorHex: string, isFiber: boolean, highlighted: boolean, dimmed: boolean) => {
    const key = `${colorHex}:${isFiber ? 1 : 0}:${highlighted ? 1 : 0}:${dimmed ? 1 : 0}`;
    let mat = cableMatPool.get(key);
    if (!mat) {
      mat = trackMat(
        new THREE.MeshStandardMaterial({
          color: colorHex,
          emissive: colorHex,
          emissiveIntensity: highlighted ? 0.55 : 0.1,
          roughness: isFiber ? 0.25 : 0.45,
          metalness: isFiber ? 0.25 : 0.1,
          transparent: dimmed,
          opacity: dimmed ? 0.22 : 1,
        }),
      );
      cableMatPool.set(key, mat);
    }
    return mat;
  };

  const sortedRacks = [...racks].sort((a, b) => a.row - b.row || a.col - b.col || Number(a.id) - Number(b.id));
  const rawPositions = sortedRacks.map((rack, idx) => {
    const col = rack.col > 0 ? rack.col - 1 : idx;
    const row = rack.row > 0 ? rack.row - 1 : 0;
    return { rack, x: col * RACK_COL_GAP, z: row * RACK_ROW_GAP };
  });

  let minX = Infinity;
  let maxX = -Infinity;
  let minZ = Infinity;
  let maxZ = -Infinity;
  for (const p of rawPositions) {
    minX = Math.min(minX, p.x);
    maxX = Math.max(maxX, p.x);
    minZ = Math.min(minZ, p.z);
    maxZ = Math.max(maxZ, p.z);
  }
  const offsetX = rawPositions.length > 0 ? (minX + maxX) / 2 : 0;
  const offsetZ = rawPositions.length > 0 ? (minZ + maxZ) / 2 : 0;

  let maxRackHeight = 2.0;

  // 浅色明亮风格共享材质
  const postMat = trackMat(new THREE.MeshStandardMaterial({ color: '#475569', metalness: 0.45, roughness: 0.4 }));
  const plateMat = trackMat(new THREE.MeshStandardMaterial({ color: '#334155', metalness: 0.4, roughness: 0.45 }));
  const glassSideMat = trackMat(
    new THREE.MeshStandardMaterial({
      color: '#cbd5e1',
      metalness: 0.1,
      roughness: 0.35,
      transparent: true,
      opacity: 0.2,
      depthWrite: false,
    }),
  );
  const chassisSideMat = trackMat(new THREE.MeshStandardMaterial({ color: '#334155', metalness: 0.35, roughness: 0.5 }));
  const serverSideMat = trackMat(new THREE.MeshStandardMaterial({ color: '#27272a', metalness: 0.4, roughness: 0.45 }));

  // 共享 U 位标尺贴图与材质（相同 U 数的机柜复用同一份 CanvasTexture，大幅降低显存占用）
  const rulerMatCache = new Map<number, THREE.MeshBasicMaterial>();
  const getRulerMat = (uTotal: number) => {
    let mat = rulerMatCache.get(uTotal);
    if (!mat) {
      const tex = trackTex(createURulerTexture(uTotal));
      mat = trackMat(new THREE.MeshBasicMaterial({ map: tex }));
      rulerMatCache.set(uTotal, mat);
    }
    return mat;
  };
  const slotPlaneMat = trackMat(
    new THREE.MeshBasicMaterial({
      color: '#94a3b8',
      transparent: true,
      opacity: 0.04,
      side: THREE.DoubleSide,
      depthWrite: false,
    }),
  );

  // 渲染机柜、网络设备与上架服务器
  for (const pos of rawPositions) {
    const { rack } = pos;
    const rx = pos.x - offsetX;
    const rz = pos.z - offsetZ;
    const uTotal = rack.uHeight > 0 ? rack.uHeight : 42;
    const rackW = Math.max(0.55, (rack.widthMm || 600) / 1000);
    const rackD = Math.max(0.7, (rack.depthMm || 1000) / 1000);
    const innerH = uTotal * U_HEIGHT;
    const totalH = RACK_BASE_HEIGHT + innerH + RACK_TOP_HEIGHT;
    maxRackHeight = Math.max(maxRackHeight, totalH);

    rackMetaById.set(rack.id, {
      rack,
      rx,
      rz,
      rackW,
      rackD,
      totalH,
      leftDuctX: rx - rackW / 2 - 0.035,
      rightDuctX: rx + rackW / 2 + 0.035,
      frontZ: rz + rackD / 2,
    });

    const rackGroup = new THREE.Group();
    rackGroup.position.set(rx, 0, rz);
    root.add(rackGroup);

    const isRackSelected = opts.selectedRackId === rack.id;
    rackCenters.set(rack.id, new THREE.Vector3(rx, totalH / 2, rz));

    const baseMesh = new THREE.Mesh(trackGeo(new THREE.BoxGeometry(rackW, RACK_BASE_HEIGHT, rackD)), plateMat);
    baseMesh.position.set(0, RACK_BASE_HEIGHT / 2, 0);
    baseMesh.castShadow = true;
    baseMesh.receiveShadow = true;
    baseMesh.userData = { kind: 'rack', rack } as PickMeta;
    rackGroup.add(baseMesh);
    pickables.push(baseMesh);

    const topMesh = new THREE.Mesh(trackGeo(new THREE.BoxGeometry(rackW, RACK_TOP_HEIGHT, rackD)), plateMat);
    topMesh.position.set(0, RACK_BASE_HEIGHT + innerH + RACK_TOP_HEIGHT / 2, 0);
    topMesh.castShadow = true;
    topMesh.userData = { kind: 'rack', rack } as PickMeta;
    rackGroup.add(topMesh);
    pickables.push(topMesh);

    const statusHex = RACK_STATUS_COLOR[rack.status] || '#22c55e';
    const ledMat = trackMat(
      new THREE.MeshStandardMaterial({
        color: statusHex,
        emissive: statusHex,
        emissiveIntensity: 0.9,
        roughness: 0.2,
      }),
    );
    if (rack.status === 'warning' || rack.status === 'offline') {
      pulsingMaterials.push(ledMat);
    }
    const ledBar = new THREE.Mesh(trackGeo(new THREE.BoxGeometry(rackW - 0.08, 0.014, 0.018)), ledMat);
    ledBar.position.set(0, totalH - 0.015, rackD / 2 + 0.005);
    rackGroup.add(ledBar);

    {
      const headerTex = trackTex(createRackHeaderTexture(rack));
      const headerMat = trackMat(new THREE.MeshBasicMaterial({ map: headerTex }));
      const headerPlane = new THREE.Mesh(trackGeo(new THREE.PlaneGeometry(rackW - 0.02, 0.13)), headerMat);
      headerPlane.position.set(0, totalH + 0.085, rackD / 2);
      headerPlane.userData = { kind: 'rack', rack } as PickMeta;
      headerPlane.visible = opts.showLabels !== false;
      rackGroup.add(headerPlane);
      labelObjects.push(headerPlane);
      pickables.push(headerPlane);
    }

    const postSize = 0.032;
    const postGeo = trackGeo(new THREE.BoxGeometry(postSize, innerH, postSize));
    const postCoords: [number, number][] = [
      [-rackW / 2 + postSize / 2, -rackD / 2 + postSize / 2],
      [rackW / 2 - postSize / 2, -rackD / 2 + postSize / 2],
      [-rackW / 2 + postSize / 2, rackD / 2 - postSize / 2],
      [rackW / 2 - postSize / 2, rackD / 2 - postSize / 2],
    ];
    for (const [px, pz] of postCoords) {
      const post = new THREE.Mesh(postGeo, postMat);
      post.position.set(px, RACK_BASE_HEIGHT + innerH / 2, pz);
      post.castShadow = true;
      post.userData = { kind: 'rack', rack } as PickMeta;
      rackGroup.add(post);
      pickables.push(post);
    }

    const sideGeo = trackGeo(new THREE.BoxGeometry(0.008, innerH, rackD - postSize * 2));
    for (const sx of [-rackW / 2 + 0.004, rackW / 2 - 0.004]) {
      const side = new THREE.Mesh(sideGeo, glassSideMat);
      side.position.set(sx, RACK_BASE_HEIGHT + innerH / 2, 0);
      rackGroup.add(side);
    }
    const backMesh = new THREE.Mesh(
      trackGeo(new THREE.BoxGeometry(rackW - postSize * 2, innerH, 0.008)),
      glassSideMat,
    );
    backMesh.position.set(0, RACK_BASE_HEIGHT + innerH / 2, -rackD / 2 + 0.004);
    rackGroup.add(backMesh);

    const rulerPlane = new THREE.Mesh(trackGeo(new THREE.PlaneGeometry(0.036, innerH)), getRulerMat(uTotal));
    rulerPlane.position.set(-rackW / 2 + 0.022, RACK_BASE_HEIGHT + innerH / 2, rackD / 2 + 0.002);
    rackGroup.add(rulerPlane);

    {
      const edgeGeo = trackGeo(
        new THREE.EdgesGeometry(trackGeo(new THREE.BoxGeometry(rackW + 0.03, totalH + 0.03, rackD + 0.03))),
      );
      const edgeMat = trackMat(new THREE.LineBasicMaterial({ color: '#0284c7' }));
      const wire = new THREE.LineSegments(edgeGeo, edgeMat);
      wire.position.set(0, totalH / 2, 0);
      wire.visible = isRackSelected;
      rackGroup.add(wire);
      rackWires.set(rack.id, wire);
    }

    const equipW = Math.min(0.482, rackW - 0.085);
    const equipD = Math.min(0.72, rackD - 0.14);
    const occupiedU = new Set<number>();

    // 1. 渲染机柜内的网络设备
    const mountedDevs = devicesByRack.get(rack.id) || [];
    for (const dev of mountedDevs) {
      const uStart = Math.max(1, dev.rackUStart || 1);
      const uSpan = Math.max(1, dev.rackUHeight || 1);
      const devH = uSpan * U_HEIGHT - 0.004;
      const devY = RACK_BASE_HEIGHT + (uStart - 1 + uSpan / 2) * U_HEIGHT;
      const isRear = dev.rackSide === 'rear';
      if (!isRear) {
        for (let u = uStart; u < uStart + uSpan; u++) occupiedU.add(u);
      }
      const devZ = isRear ? -(rackD / 2 - equipD / 2 - 0.03) : rackD / 2 - equipD / 2 - 0.03;

      const { texture: faceTex, portUVs } = createDeviceFaceplateTexture(
        dev,
        uSpan,
        interfacesByDevice.get(dev.id) || [],
      );
      trackTex(faceTex);
      const faceMat = trackMat(new THREE.MeshStandardMaterial({ map: faceTex, metalness: 0.35, roughness: 0.45 }));

      const boxMats = isRear
        ? [chassisSideMat, chassisSideMat, chassisSideMat, chassisSideMat, chassisSideMat, faceMat]
        : [chassisSideMat, chassisSideMat, chassisSideMat, chassisSideMat, faceMat, chassisSideMat];

      const devGeo = trackGeo(new THREE.BoxGeometry(equipW, devH, equipD));
      const devMesh = new THREE.Mesh(devGeo, boxMats);
      devMesh.position.set(0.01, devY, devZ);
      devMesh.castShadow = true;
      devMesh.receiveShadow = true;
      devMesh.userData = { kind: 'device', device: dev, rack } as PickMeta;
      rackGroup.add(devMesh);
      pickables.push(devMesh);

      deviceCenters.set(dev.id, new THREE.Vector3(rx + 0.01, devY, rz + devZ));

      // 记录精确到每个端口的 3D 世界坐标
      const faceZ = isRear ? rz + devZ - equipD / 2 - 0.003 : rz + devZ + equipD / 2 + 0.003;
      for (const [pKey, uv] of portUVs.entries()) {
        const localX = isRear ? (0.5 - uv.u) * equipW : (uv.u - 0.5) * equipW;
        const localY = (uv.v - 0.5) * devH;
        portWorldAnchors.set(`dev:${dev.id}:${pKey}`, {
          pos: new THREE.Vector3(rx + 0.01 + localX, devY + localY, faceZ),
          rackId: rack.id,
          isRear,
        });
      }
      portWorldAnchors.set(`dev:${dev.id}:__default__`, {
        pos: new THREE.Vector3(rx + 0.01 + equipW * 0.25, devY, faceZ),
        rackId: rack.id,
        isRear,
      });

      {
        const selEdge = trackGeo(
          new THREE.EdgesGeometry(trackGeo(new THREE.BoxGeometry(equipW + 0.014, devH + 0.012, equipD + 0.014))),
        );
        const selMat = trackMat(new THREE.LineBasicMaterial({ color: '#0284c7' }));
        const selWire = new THREE.LineSegments(selEdge, selMat);
        selWire.position.copy(devMesh.position);
        selWire.visible = opts.selectedDeviceId === dev.id;
        rackGroup.add(selWire);
        deviceWires.set(dev.id, selWire);
      }
    }

    // 2. 渲染机柜内的已上架服务器 / 终端
    const mountedEps = endpointsByRack.get(rack.id) || [];
    for (const ep of mountedEps) {
      const uStart = Math.max(1, ep.rackUStart || 1);
      const uSpan = Math.max(1, ep.rackUHeight || 1);
      if (ep.rackSide !== 'rear') {
        for (let u = uStart; u < uStart + uSpan; u++) occupiedU.add(u);
      }

      const epH = uSpan * U_HEIGHT - 0.004;
      const epY = RACK_BASE_HEIGHT + (uStart - 1 + uSpan / 2) * U_HEIGHT;
      const isRear = ep.rackSide === 'rear';
      const epZ = isRear ? -(rackD / 2 - equipD / 2 - 0.03) : rackD / 2 - equipD / 2 - 0.03;

      const { texture: srvTex, portUVs } = createServerFaceplateTexture(ep, uSpan);
      trackTex(srvTex);
      const srvFaceMat = trackMat(new THREE.MeshStandardMaterial({ map: srvTex, metalness: 0.35, roughness: 0.45 }));

      const boxMats = isRear
        ? [serverSideMat, serverSideMat, serverSideMat, serverSideMat, serverSideMat, srvFaceMat]
        : [serverSideMat, serverSideMat, serverSideMat, serverSideMat, srvFaceMat, serverSideMat];

      const epGeo = trackGeo(new THREE.BoxGeometry(equipW, epH, equipD));
      const epMesh = new THREE.Mesh(epGeo, boxMats);
      epMesh.position.set(0.01, epY, epZ);
      epMesh.castShadow = true;
      epMesh.receiveShadow = true;
      epMesh.userData = { kind: 'endpoint', endpoint: ep, rack } as PickMeta;
      rackGroup.add(epMesh);
      pickables.push(epMesh);

      endpointCenters.set(ep.id, new THREE.Vector3(rx + 0.01, epY, rz + epZ));

      const faceZ = isRear ? rz + epZ - equipD / 2 - 0.003 : rz + epZ + equipD / 2 + 0.003;
      for (const [pKey, uv] of portUVs.entries()) {
        const localX = isRear ? (0.5 - uv.u) * equipW : (uv.u - 0.5) * equipW;
        const localY = (uv.v - 0.5) * epH;
        portWorldAnchors.set(`ep:${ep.id}:${pKey}`, {
          pos: new THREE.Vector3(rx + 0.01 + localX, epY + localY, faceZ),
          rackId: rack.id,
          isRear,
        });
      }
      portWorldAnchors.set(`ep:${ep.id}:__default__`, {
        pos: new THREE.Vector3(rx + 0.01 + equipW * 0.38, epY, faceZ),
        rackId: rack.id,
        isRear,
      });

      {
        const selEdge = trackGeo(
          new THREE.EdgesGeometry(trackGeo(new THREE.BoxGeometry(equipW + 0.014, epH + 0.012, equipD + 0.014))),
        );
        const selMat = trackMat(new THREE.LineBasicMaterial({ color: '#9333ea' }));
        const selWire = new THREE.LineSegments(selEdge, selMat);
        selWire.position.copy(epMesh.position);
        selWire.visible = opts.selectedEndpointId === ep.id;
        rackGroup.add(selWire);
        endpointWires.set(ep.id, selWire);
      }
    }

    // 3. 单个机柜只使用 1 个正面热区平面进行空闲 U 位拾取（替代 42 个独立 Mesh，大幅减少 DrawCall）
    const slotPlaneGeo = trackGeo(new THREE.PlaneGeometry(equipW, innerH));
    const slotPlaneMesh = new THREE.Mesh(slotPlaneGeo, slotPlaneMat);
    slotPlaneMesh.position.set(0.01, RACK_BASE_HEIGHT + innerH / 2, rackD / 2 - 0.018);
    slotPlaneMesh.userData = {
      kind: 'slotPlane',
      rack,
      slotPlane: {
        rack,
        rx,
        rz,
        uTotal,
        equipW,
        frontSlotZ: rz + rackD / 2 - 0.012,
        occupiedU,
      },
    } as PickMeta;
    rackGroup.add(slotPlaneMesh);
    pickables.push(slotPlaneMesh);
  }

  // 解析链路两端对应的精确端口 3D 锚点
  const resolveAnchor = (id: string, ifName: string, isEndpoint?: boolean) => {
    const prefix = isEndpoint ? 'ep' : 'dev';
    const canon = canonicalPortKey(ifName);
    if (canon) {
      const exact = portWorldAnchors.get(`${prefix}:${id}:${canon}`);
      if (exact) return exact;
    }
    const raw = (ifName || '').trim().toLowerCase();
    if (raw) {
      const byRaw = portWorldAnchors.get(`${prefix}:${id}:${raw}`);
      if (byRaw) return byRaw;
    }
    return portWorldAnchors.get(`${prefix}:${id}:__default__`) || null;
  };

  // 渲染结构化有序 3D 线缆（放入 linkGroup，showLinks 切换仅翻转 visible）
  linkGroup.visible = opts.showLinks !== false;
  if (links.length > 0) {
    interface ResolvedLink {
      link: RackLink;
      media: CableMediaInfo;
      a: { pos: THREE.Vector3; rackId: string; isRear: boolean } | null;
      b: { pos: THREE.Vector3; rackId: string; isRear: boolean } | null;
    }

    const intraByRack = new Map<string, ResolvedLink[]>();
    const crossLinks: ResolvedLink[] = [];
    const externalLinks: ResolvedLink[] = [];

    for (const link of links) {
      const a = resolveAnchor(link.aDeviceId, link.aIfName, link.aIsEndpoint);
      const b = resolveAnchor(link.bDeviceId, link.bIfName, link.bIsEndpoint);
      if (!a && !b) continue;
      const item: ResolvedLink = { link, media: classifyCableMedia(link), a, b };
      if (a && b) {
        if (a.rackId === b.rackId) {
          const arr = intraByRack.get(a.rackId) || [];
          arr.push(item);
          intraByRack.set(a.rackId, arr);
        } else {
          crossLinks.push(item);
        }
      } else {
        externalLinks.push(item);
      }
    }

    const anyFocusSelected = !!(opts.selectedDeviceId || opts.selectedEndpointId || opts.selectedLinkId);

    const isLinkHighlighted = (link: RackLink) => {
      if (opts.selectedLinkId === link.id) return true;
      if (
        opts.selectedDeviceId &&
        ((!link.aIsEndpoint && link.aDeviceId === opts.selectedDeviceId) ||
          (!link.bIsEndpoint && link.bDeviceId === opts.selectedDeviceId))
      ) {
        return true;
      }
      if (
        opts.selectedEndpointId &&
        ((link.aIsEndpoint && link.aDeviceId === opts.selectedEndpointId) ||
          (link.bIsEndpoint && link.bDeviceId === opts.selectedEndpointId))
      ) {
        return true;
      }
      return false;
    };

    const plugGeoFiber = trackGeo(new THREE.BoxGeometry(0.012, 0.01, 0.022));
    const plugGeoCopper = trackGeo(new THREE.BoxGeometry(0.014, 0.012, 0.018));
    const sharedFiberPlugMat = trackMat(
      new THREE.MeshStandardMaterial({ color: '#cbd5e1', metalness: 0.75, roughness: 0.25 }),
    );

    // 同一端口/同一水平高度防重叠分配器（彻底消除线缆重叠产生的 Z-fighting 模糊闪烁）
    const portUseCount = new Map<string, number>();
    const staggerPortPos = (raw: THREE.Vector3, rackId: string): THREE.Vector3 => {
      const key = `${rackId}:${Math.round(raw.x * 100)}:${Math.round(raw.y * 100)}`;
      const n = portUseCount.get(key) || 0;
      portUseCount.set(key, n + 1);
      if (n === 0) return raw.clone();
      const sign = n % 2 === 1 ? 1 : -1;
      const step = Math.ceil(n / 2);
      return new THREE.Vector3(raw.x + sign * step * 0.016, raw.y, raw.z);
    };

    // 按 (rackId, yBand) 分配互不重叠的水平出线深度，保证同一高度多条横线前后分明
    const horizontalCombCounter = new Map<string, number>();
    const allocCombZ = (rackId: string, y: number, baseZ: number, zSign: number) => {
      const yBand = Math.round(y / 0.025);
      const key = `${rackId}:${yBand}:${zSign}`;
      const idx = horizontalCombCounter.get(key) || 0;
      horizontalCombCounter.set(key, idx + 1);
      // 每条并行横线间隔 17mm（大于最大线径 14mm），彻底杜绝共面 Z-fighting
      return baseZ + zSign * (0.032 + idx * 0.017);
    };

    // 按机柜分配严格唯一的 2D 竖向理线槽坐标 (ductX, ductZ)，永不取模回绕重叠
    const rackDuctCounter = new Map<string, number>();
    const allocRackDuct = (rk: RackLayoutMeta) => {
      const idx = rackDuctCounter.get(rk.rack.id) || 0;
      rackDuctCounter.set(rk.rack.id, idx + 1);
      const col = idx % 4;
      const depthLayer = Math.floor(idx / 4);
      return {
        ductX: rk.rightDuctX + 0.016 + col * 0.018,
        ductZ: rk.frontZ + 0.038 + depthLayer * 0.018,
      };
    };

    const emitCable = (item: ResolvedLink, waypoints: THREE.Vector3[], drawStartPlug: boolean, drawEndPlug: boolean) => {
      const { link, media } = item;
      const highlighted = isLinkHighlighted(link);
      const dimmed = !highlighted && anyFocusSelected;
      const colorHex =
        link.status === 'down' ? '#ef4444' : link.status === 'stale' ? '#f59e0b' : media.color;

      const mat = getCableMat(colorHex, media.isFiber, highlighted, dimmed);

      const path = buildRoundedOrthogonalPath(waypoints, 0.022);
      if (path.curves.length === 0) return;
      const radius = highlighted ? media.radius * 1.4 : media.radius;
      // 优化分段数：radialSegments=6、tubularSegments<=56，保持平滑的同时减少 ~50% 三角面
      const tubularSegments = Math.min(56, Math.max(16, waypoints.length * 8));
      const tubeGeo = trackGeo(new THREE.TubeGeometry(path, tubularSegments, radius, 6, false));
      const tubeMesh = new THREE.Mesh(tubeGeo, mat);
      tubeMesh.userData = { kind: 'link', link, mediaInfo: media } as PickMeta;
      linkGroup.add(tubeMesh);
      linkMeshRecords.push({ mesh: tubeMesh, link, colorHex, isFiber: media.isFiber });
      pickables.push(tubeMesh);

      const plugGeo = media.isFiber ? plugGeoFiber : plugGeoCopper;
      const plugMat = media.isFiber ? sharedFiberPlugMat : mat;

      if (drawStartPlug && waypoints.length >= 1) {
        const p = new THREE.Mesh(plugGeo, plugMat);
        p.position.copy(waypoints[0]);
        linkGroup.add(p);
      }
      if (drawEndPlug && waypoints.length >= 2) {
        const p = new THREE.Mesh(plugGeo, plugMat);
        p.position.copy(waypoints[waypoints.length - 1]);
        linkGroup.add(p);
      }
    };

    // 1) 同机柜内部有序布线：按垂直跨度升序排列，短跨度靠内侧、长跨度靠外侧，严格独立槽位无重叠
    for (const [rackId, list] of intraByRack.entries()) {
      const rkMeta = rackMetaById.get(rackId);
      if (!rkMeta) continue;
      list.sort((x, y) => {
        const spanX = Math.abs(x.a!.pos.y - x.b!.pos.y);
        const spanY = Math.abs(y.a!.pos.y - y.b!.pos.y);
        if (Math.abs(spanX - spanY) > 0.01) return spanX - spanY;
        return Math.min(x.a!.pos.y, x.b!.pos.y) - Math.min(y.a!.pos.y, y.b!.pos.y);
      });

      for (const item of list) {
        const a = item.a!;
        const b = item.b!;
        const posA = staggerPortPos(a.pos, rackId);
        const posB = staggerPortPos(b.pos, rackId);
        const zSignA = a.isRear ? -1 : 1;
        const zSignB = b.isRear ? -1 : 1;
        const { ductX, ductZ } = allocRackDuct(rkMeta);
        const combZA = allocCombZ(rackId, posA.y, posA.z, zSignA);
        const combZB = allocCombZ(rackId, posB.y, posB.z, zSignB);

        const waypoints = [
          posA,
          new THREE.Vector3(posA.x, posA.y, combZA),
          new THREE.Vector3(ductX, posA.y, combZA),
          new THREE.Vector3(ductX, posA.y, ductZ),
          new THREE.Vector3(ductX, posB.y, ductZ),
          new THREE.Vector3(ductX, posB.y, combZB),
          new THREE.Vector3(posB.x, posB.y, combZB),
          posB,
        ];
        emitCable(item, waypoints, true, true);
      }
    }

    // 2) 跨机柜顶部桥架有序布线（区间图贪心轨道分配 + 独立槽位，彻底消除 Z-fighting）
    const trayBaseY = maxRackHeight + 0.22;
    if (crossLinks.length > 0 && rawPositions.length > 1) {
      const traySpanX = Math.max(0.8, maxX - minX + 0.7);
      const trayGeo = trackGeo(new THREE.BoxGeometry(traySpanX, 0.014, 0.18));
      const trayMat = trackMat(
        new THREE.MeshStandardMaterial({
          color: '#94a3b8',
          metalness: 0.55,
          roughness: 0.4,
          transparent: true,
          opacity: 0.65,
        }),
      );
      const trayMesh = new THREE.Mesh(trayGeo, trayMat);
      trayMesh.position.set(0, trayBaseY - 0.012, 0);
      root.add(trayMesh);

      crossLinks.sort((x, y) => {
        const spanX = Math.abs(x.a!.pos.x - x.b!.pos.x);
        const spanY = Math.abs(y.a!.pos.x - y.b!.pos.x);
        if (Math.abs(spanX - spanY) > 0.05) return spanX - spanY;
        return Math.min(x.a!.pos.x, x.b!.pos.x) - Math.min(y.a!.pos.x, y.b!.pos.x);
      });

      const trackIntervals: [number, number][][] = [];

      for (const item of crossLinks) {
        const a = item.a!;
        const b = item.b!;
        const rkA = rackMetaById.get(a.rackId);
        const rkB = rackMetaById.get(b.rackId);
        if (!rkA || !rkB) continue;

        const xMin = Math.min(rkA.rx, rkB.rx) - 0.04;
        const xMax = Math.max(rkA.rx, rkB.rx) + 0.04;

        let assignedTrack = -1;
        for (let t = 0; t < trackIntervals.length; t++) {
          const overlaps = trackIntervals[t].some(([s, e]) => xMin <= e && s <= xMax);
          if (!overlaps) {
            assignedTrack = t;
            trackIntervals[t].push([xMin, xMax]);
            break;
          }
        }
        if (assignedTrack === -1) {
          assignedTrack = trackIntervals.length;
          trackIntervals.push([[xMin, xMax]]);
        }

        const posA = staggerPortPos(a.pos, a.rackId);
        const posB = staggerPortPos(b.pos, b.rackId);
        const ductA = allocRackDuct(rkA);
        const ductB = allocRackDuct(rkB);
        const zSignA = a.isRear ? -1 : 1;
        const zSignB = b.isRear ? -1 : 1;
        const combZA = allocCombZ(a.rackId, posA.y, posA.z, zSignA);
        const combZB = allocCombZ(b.rackId, posB.y, posB.z, zSignB);

        // 桥架内按 5 列 × 多层网格整齐排布（间距 26mm / 22mm，无重叠）
        const trayZ = ((assignedTrack % 5) - 2) * 0.026;
        const trayY = trayBaseY + Math.floor(assignedTrack / 5) * 0.022;

        const waypoints = [
          posA,
          new THREE.Vector3(posA.x, posA.y, combZA),
          new THREE.Vector3(ductA.ductX, posA.y, combZA),
          new THREE.Vector3(ductA.ductX, posA.y, ductA.ductZ),
          new THREE.Vector3(ductA.ductX, trayY, ductA.ductZ),
          new THREE.Vector3(ductA.ductX, trayY, trayZ),
          new THREE.Vector3(ductB.ductX, trayY, trayZ),
          new THREE.Vector3(ductB.ductX, trayY, ductB.ductZ),
          new THREE.Vector3(ductB.ductX, posB.y, ductB.ductZ),
          new THREE.Vector3(ductB.ductX, posB.y, combZB),
          new THREE.Vector3(posB.x, posB.y, combZB),
          posB,
        ];
        emitCable(item, waypoints, true, true);
      }
    }

    // 3) 外部上联：沿独立槽道规整上升至顶部桥架并带终端节点
    const orbGeo = trackGeo(new THREE.SphereGeometry(0.018, 10, 10));
    externalLinks.forEach((item) => {
      const anchor = (item.a || item.b)!;
      const rk = rackMetaById.get(anchor.rackId);
      if (!rk) return;
      const posA = staggerPortPos(anchor.pos, anchor.rackId);
      const zSign = anchor.isRear ? -1 : 1;
      const duct = allocRackDuct(rk);
      const combZ = allocCombZ(anchor.rackId, posA.y, posA.z, zSign);
      const topEnd = new THREE.Vector3(duct.ductX, trayBaseY + 0.05, rk.rz);

      emitCable(
        item,
        [
          posA,
          new THREE.Vector3(posA.x, posA.y, combZ),
          new THREE.Vector3(duct.ductX, posA.y, combZ),
          new THREE.Vector3(duct.ductX, posA.y, duct.ductZ),
          new THREE.Vector3(duct.ductX, topEnd.y, duct.ductZ),
          topEnd,
        ],
        true,
        false,
      );

      const orbColor =
        item.link.status === 'down' ? '#ef4444' : item.link.status === 'stale' ? '#f59e0b' : item.media.color;
      const orbMat = getCableMat(orbColor, item.media.isFiber, false, false);
      const orb = new THREE.Mesh(orbGeo, orbMat);
      orb.position.copy(topEnd);
      orb.userData = { kind: 'link', link: item.link, mediaInfo: item.media } as PickMeta;
      linkGroup.add(orb);
      pickables.push(orb);
    });
  }

  const box = new THREE.Box3().setFromObject(root);
  const sphere = new THREE.Sphere();
  if (box.isEmpty()) {
    sphere.center.set(0, 1, 0);
    sphere.radius = 2;
  } else {
    box.getBoundingSphere(sphere);
  }

  const applySelection: BuiltSceneResult['applySelection'] = (next) => {
    linkGroup.visible = next.showLinks !== false;
    const showLbl = next.showLabels !== false;
    for (const lbl of labelObjects) {
      lbl.visible = showLbl;
    }
    for (const [rid, w] of rackWires.entries()) {
      w.visible = next.selectedRackId === rid;
    }
    for (const [did, w] of deviceWires.entries()) {
      w.visible = next.selectedDeviceId === did;
    }
    for (const [eid, w] of endpointWires.entries()) {
      w.visible = next.selectedEndpointId === eid;
    }
    const hasFocus = !!(next.selectedDeviceId || next.selectedEndpointId || next.selectedLinkId);
    for (const rec of linkMeshRecords) {
      const hl = Boolean(
        next.selectedLinkId === rec.link.id ||
          (!!next.selectedDeviceId &&
            ((!rec.link.aIsEndpoint && rec.link.aDeviceId === next.selectedDeviceId) ||
              (!rec.link.bIsEndpoint && rec.link.bDeviceId === next.selectedDeviceId))) ||
          (!!next.selectedEndpointId &&
            ((rec.link.aIsEndpoint && rec.link.aDeviceId === next.selectedEndpointId) ||
              (rec.link.bIsEndpoint && rec.link.bDeviceId === next.selectedEndpointId))),
      );
      const dimmed = !hl && hasFocus;
      rec.mesh.material = getCableMat(rec.colorHex, rec.isFiber, hl, dimmed);
    }
  };

  return {
    root,
    pickables,
    rackCenters,
    deviceCenters,
    endpointCenters,
    boundsCenter: sphere.center,
    boundsRadius: Math.max(1.2, sphere.radius),
    pulsingMaterials,
    applySelection,
    dispose: () => {
      for (const g of geometries) g.dispose();
      for (const m of materials) m.dispose();
      for (const t of textures) t.dispose();
    },
  };
}
