import * as THREE from 'three';
import { buildDeviceBoardViews } from '@/components/DevicePortPanel/boardUtils';
import type { Device, DeviceInterface, Rack, RackLink, RackScene } from '@/services/hoptrace';

// 标准 EIA-310 1U 高度（米）
export const U_HEIGHT = 0.0445;
export const RACK_BASE_HEIGHT = 0.06;
export const RACK_TOP_HEIGHT = 0.07;
export const RACK_COL_GAP = 0.85;
export const RACK_ROW_GAP = 2.0;

export interface PickMeta {
  kind: 'rack' | 'device' | 'link' | 'slot';
  rack?: Rack;
  device?: Device;
  link?: RackLink;
  uStart?: number;
  maxAvailableU?: number;
}

export interface BuiltSceneResult {
  root: THREE.Group;
  pickables: THREE.Object3D[];
  rackCenters: Map<string, THREE.Vector3>;
  deviceCenters: Map<string, THREE.Vector3>;
  boundsCenter: THREE.Vector3;
  boundsRadius: number;
  pulsingMaterials: THREE.MeshStandardMaterial[];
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

const LINK_STATUS_COLOR: Record<string, string> = {
  up: '#38bdf8',
  down: '#ef4444',
  stale: '#f59e0b',
};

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
    // 1U 在最底部，对应 canvas 底部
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

  // U位使用率进度条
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

function createDeviceFaceplateTexture(
  device: Device,
  uHeight: number,
  deviceInterfaces: DeviceInterface[] = [],
): THREE.CanvasTexture {
  const boards = buildDeviceBoardViews(device, deviceInterfaces);
  const width = 768;
  const height = Math.max(88, Math.min(480, Math.max(uHeight, boards.length) * 80));
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d')!;

  // 金属机身底色（浅色背景下的高对比度深灰拉丝金属）
  const grad = ctx.createLinearGradient(0, 0, 0, height);
  grad.addColorStop(0, '#475569');
  grad.addColorStop(0.5, '#334155');
  grad.addColorStop(1, '#1e293b');
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, width, height);

  // 机身微亮边框，让相邻设备边界清晰可辨
  ctx.strokeStyle = '#94a3b8';
  ctx.lineWidth = 2;
  ctx.strokeRect(1, 1, width - 2, height - 2);

  // 顶部家族色条
  const accent = FAMILY_ACCENT[device.family] || FAMILY_ACCENT.unknown;
  ctx.fillStyle = accent;
  ctx.fillRect(0, 0, width, 7);

  // 左右挂耳螺丝孔
  ctx.fillStyle = '#94a3b8';
  for (const x of [12, width - 12]) {
    ctx.beginPath();
    ctx.arc(x, height * 0.25, 4, 0, Math.PI * 2);
    ctx.arc(x, height * 0.75, 4, 0, Math.PI * 2);
    ctx.fill();
  }

  // 左侧状态指示灯与设备标识区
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

  // 右侧端口面板区（优先按真实/配置的背板板卡逐块绘制）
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
      // 单块业务板槽框
      ctx.fillStyle = 'rgba(15, 23, 42, 0.55)';
      ctx.fillRect(portStartX, by, portAreaW, boardH);
      ctx.strokeStyle = '#64748b';
      ctx.lineWidth = 1;
      ctx.strokeRect(portStartX, by, portAreaW, boardH);

      // 槽位编号标签
      ctx.fillStyle = '#38bdf8';
      ctx.font = 'bold 12px ui-monospace, SFMono-Regular, Menlo, monospace';
      ctx.textBaseline = 'middle';
      ctx.fillText(`S${b.slot}/${b.subslot}`, portStartX + 6, by + boardH / 2);

      const innerX = portStartX + 46;
      const innerW = portAreaW - 52;
      const hasUplink = b.uplinkPorts.length > 0;
      const uplinkW = hasUplink ? Math.min(110, b.uplinkPorts.length * 22 + 10) : 0;
      const primaryW = innerW - uplinkW - (hasUplink ? 8 : 0);

      // 主端口（超过 12 口双排交错）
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
          ctx.strokeStyle = p.isOptical ? '#38bdf8' : '#64748b';
          ctx.lineWidth = 1;
          ctx.strokeRect(px, py, pw, ph);
          if (p.iface?.operStatus === 'up') {
            ctx.fillStyle = p.iface.kind === 'uplink' || p.iface.kind === 'lag' ? '#38bdf8' : '#22c55e';
            ctx.fillRect(px + 1, py + 1, Math.max(3, pw - 4), 3);
          }
        });
      }

      // 上联光口区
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
          ctx.strokeStyle = '#38bdf8';
          ctx.lineWidth = 1;
          ctx.strokeRect(px, sy, pw, ph);
          if (p.iface?.operStatus === 'up') {
            ctx.fillStyle = '#38bdf8';
            ctx.fillRect(px + 2, sy + 2, Math.max(3, pw - 4), 3);
          }
        });
      }
    });
  } else {
    // 兜底：无背板且无 x/x/x 接口时的通用端口阵列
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
        ctx.strokeStyle = c >= cols - 4 && device.family === 'switch' ? '#38bdf8' : '#64748b';
        ctx.lineWidth = 1;
        ctx.strokeRect(px, py, pw, ph);

        if (device.status === 'online' && idx % 3 !== 2) {
          ctx.fillStyle = idx % 5 === 0 ? '#38bdf8' : '#22c55e';
          ctx.fillRect(px + 2, py + 2, 4, 3);
        }
      }
    }
  }

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.anisotropy = 4;
  return tex;
}

export function buildRackSceneGraph(
  sceneData: RackScene,
  opts: {
    selectedRackId?: string | null;
    selectedDeviceId?: string | null;
    selectedLinkId?: string | null;
    showLinks?: boolean;
    showLabels?: boolean;
  },
): BuiltSceneResult {
  const root = new THREE.Group();
  const pickables: THREE.Object3D[] = [];
  const rackCenters = new Map<string, THREE.Vector3>();
  const deviceCenters = new Map<string, THREE.Vector3>();
  const devicePortAnchors = new Map<string, { front: THREE.Vector3; rackTop: THREE.Vector3; sideX: number }>();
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
  const links = sceneData.links || [];
  const allInterfaces = sceneData.interfaces || [];

  const interfacesByDevice = new Map<string, DeviceInterface[]>();
  for (const it of allInterfaces) {
    const list = interfacesByDevice.get(it.deviceId) || [];
    list.push(it);
    interfacesByDevice.set(it.deviceId, list);
  }

  // 按机柜分组设备
  const devicesByRack = new Map<string, Device[]>();
  for (const d of devices) {
    if (!d.rackId || d.rackId === '0') continue;
    const list = devicesByRack.get(d.rackId) || [];
    list.push(d);
    devicesByRack.set(d.rackId, list);
  }

  // 计算每个机柜在 3D 空间中的坐标 (按 row/col 排布并居中)
  const sortedRacks = [...racks].sort((a, b) => (a.row - b.row) || (a.col - b.col) || Number(a.id) - Number(b.id));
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

  // 共享基础材质（浅色明亮风格：银灰立柱 + 浅透玻璃侧板）
  const postMat = trackMat(new THREE.MeshStandardMaterial({ color: '#475569', metalness: 0.45, roughness: 0.4 }));
  const plateMat = trackMat(new THREE.MeshStandardMaterial({ color: '#334155', metalness: 0.4, roughness: 0.45 }));
  const glassSideMat = trackMat(
    new THREE.MeshStandardMaterial({
      color: '#cbd5e1',
      metalness: 0.1,
      roughness: 0.35,
      transparent: true,
      opacity: 0.22,
      depthWrite: false,
    }),
  );
  const chassisSideMat = trackMat(new THREE.MeshStandardMaterial({ color: '#334155', metalness: 0.35, roughness: 0.5 }));

  // 渲染每个机柜及其内部设备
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

    const rackGroup = new THREE.Group();
    rackGroup.position.set(rx, 0, rz);
    root.add(rackGroup);

    const isRackSelected = opts.selectedRackId === rack.id;
    rackCenters.set(rack.id, new THREE.Vector3(rx, totalH / 2, rz));

    // 底部底座
    const baseMesh = new THREE.Mesh(trackGeo(new THREE.BoxGeometry(rackW, RACK_BASE_HEIGHT, rackD)), plateMat);
    baseMesh.position.set(0, RACK_BASE_HEIGHT / 2, 0);
    baseMesh.castShadow = true;
    baseMesh.receiveShadow = true;
    baseMesh.userData = { kind: 'rack', rack } as PickMeta;
    rackGroup.add(baseMesh);
    pickables.push(baseMesh);

    // 顶部顶盖
    const topMesh = new THREE.Mesh(trackGeo(new THREE.BoxGeometry(rackW, RACK_TOP_HEIGHT, rackD)), plateMat);
    topMesh.position.set(0, RACK_BASE_HEIGHT + innerH + RACK_TOP_HEIGHT / 2, 0);
    topMesh.castShadow = true;
    topMesh.userData = { kind: 'rack', rack } as PickMeta;
    rackGroup.add(topMesh);
    pickables.push(topMesh);

    // 顶部状态灯条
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

    // 机柜顶部铭牌
    if (opts.showLabels !== false) {
      const headerTex = trackTex(createRackHeaderTexture(rack));
      const headerMat = trackMat(new THREE.MeshBasicMaterial({ map: headerTex }));
      const headerPlane = new THREE.Mesh(trackGeo(new THREE.PlaneGeometry(rackW - 0.02, 0.13)), headerMat);
      headerPlane.position.set(0, totalH + 0.085, rackD / 2);
      headerPlane.userData = { kind: 'rack', rack } as PickMeta;
      rackGroup.add(headerPlane);
      pickables.push(headerPlane);
    }

    // 四根立柱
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

    // 左右半透明侧板与背板（方便透视查看内部设备）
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

    // 左侧 U 位标尺贴图
    const rulerTex = trackTex(createURulerTexture(uTotal));
    const rulerMat = trackMat(new THREE.MeshBasicMaterial({ map: rulerTex }));
    const rulerPlane = new THREE.Mesh(trackGeo(new THREE.PlaneGeometry(0.036, innerH)), rulerMat);
    rulerPlane.position.set(-rackW / 2 + 0.022, RACK_BASE_HEIGHT + innerH / 2, rackD / 2 + 0.002);
    rackGroup.add(rulerPlane);

    // 机柜选中边框高亮
    if (isRackSelected) {
      const edgeGeo = trackGeo(new THREE.EdgesGeometry(trackGeo(new THREE.BoxGeometry(rackW + 0.03, totalH + 0.03, rackD + 0.03))));
      const edgeMat = trackMat(new THREE.LineBasicMaterial({ color: '#38bdf8' }));
      const wire = new THREE.LineSegments(edgeGeo, edgeMat);
      wire.position.set(0, totalH / 2, 0);
      rackGroup.add(wire);
    }

    // 渲染机柜内的已上架设备
    const mounted = devicesByRack.get(rack.id) || [];
    const equipW = Math.min(0.482, rackW - 0.085);
    const equipD = Math.min(0.72, rackD - 0.14);

    for (const dev of mounted) {
      const uStart = Math.max(1, dev.rackUStart || 1);
      const uSpan = Math.max(1, dev.rackUHeight || 1);
      const devH = uSpan * U_HEIGHT - 0.004;
      const devY = RACK_BASE_HEIGHT + (uStart - 1 + uSpan / 2) * U_HEIGHT;
      const isRear = dev.rackSide === 'rear';
      const devZ = isRear ? -(rackD / 2 - equipD / 2 - 0.03) : rackD / 2 - equipD / 2 - 0.03;

      const faceTex = trackTex(
        createDeviceFaceplateTexture(dev, uSpan, interfacesByDevice.get(dev.id) || []),
      );
      const faceMat = trackMat(new THREE.MeshStandardMaterial({ map: faceTex, metalness: 0.35, roughness: 0.45 }));

      // BoxGeometry 6 个面材质顺序: +x, -x, +y, -y, +z (front), -z (back)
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

      const worldCenter = new THREE.Vector3(rx + 0.01, devY, rz + devZ);
      deviceCenters.set(dev.id, worldCenter);

      // 记录线缆端口锚点（面板偏右的端口区）
      const frontZ = isRear ? rz - rackD / 2 - 0.01 : rz + rackD / 2 + 0.01;
      devicePortAnchors.set(dev.id, {
        front: new THREE.Vector3(rx + equipW * 0.25, devY, frontZ),
        rackTop: new THREE.Vector3(rx, totalH + 0.16, rz),
        sideX: rx + rackW / 2 + 0.04,
      });

      // 设备选中发光外框
      if (opts.selectedDeviceId === dev.id) {
        const selEdge = trackGeo(
          new THREE.EdgesGeometry(trackGeo(new THREE.BoxGeometry(equipW + 0.014, devH + 0.012, equipD + 0.014))),
        );
        const selMat = trackMat(new THREE.LineBasicMaterial({ color: '#0284c7' }));
        const selWire = new THREE.LineSegments(selEdge, selMat);
        selWire.position.copy(devMesh.position);
        rackGroup.add(selWire);
      }
    }

    // 渲染空闲 U 位可点击槽位（支持直接点击空槽位完成设备上架）
    const occupiedU = new Set<number>();
    for (const dev of mounted) {
      const start = Math.max(1, dev.rackUStart || 1);
      const span = Math.max(1, dev.rackUHeight || 1);
      for (let u = start; u < start + span; u++) {
        occupiedU.add(u);
      }
    }
    const emptySlotGeo = trackGeo(new THREE.PlaneGeometry(equipW, U_HEIGHT - 0.004));
    for (let u = 1; u <= uTotal; u++) {
      if (occupiedU.has(u)) continue;
      let maxAvail = 0;
      for (let k = u; k <= uTotal && !occupiedU.has(k); k++) {
        maxAvail++;
      }
      const slotMat = trackMat(
        new THREE.MeshBasicMaterial({
          color: '#94a3b8',
          transparent: true,
          opacity: 0.12,
          side: THREE.DoubleSide,
          depthWrite: false,
        }),
      );
      const slotMesh = new THREE.Mesh(emptySlotGeo, slotMat);
      slotMesh.position.set(0.01, RACK_BASE_HEIGHT + (u - 0.5) * U_HEIGHT, rackD / 2 - 0.015);
      slotMesh.userData = {
        kind: 'slot',
        rack,
        uStart: u,
        maxAvailableU: maxAvail,
      } as PickMeta;
      rackGroup.add(slotMesh);
      pickables.push(slotMesh);
    }
  }

  // 渲染设备间 3D 连接线缆（机柜内弧形跳线 + 跨机柜顶部桥架连线）
  if (opts.showLinks !== false && links.length > 0) {
    let intraIdx = 0;
    let crossIdx = 0;

    for (const link of links) {
      const aAnchor = devicePortAnchors.get(link.aDeviceId);
      const bAnchor = devicePortAnchors.get(link.bDeviceId);
      if (!aAnchor && !bAnchor) continue;

      const isSelected =
        opts.selectedLinkId === link.id ||
        opts.selectedDeviceId === link.aDeviceId ||
        opts.selectedDeviceId === link.bDeviceId;

      const baseColor =
        link.status === 'down'
          ? LINK_STATUS_COLOR.down
          : link.status === 'stale'
            ? LINK_STATUS_COLOR.stale
            : link.aRackId === link.bRackId
              ? '#22c55e'
              : '#38bdf8';

      const cableMat = trackMat(
        new THREE.MeshStandardMaterial({
          color: baseColor,
          emissive: baseColor,
          emissiveIntensity: isSelected ? 0.85 : 0.25,
          roughness: 0.35,
          metalness: 0.2,
          transparent: !isSelected && !!opts.selectedDeviceId,
          opacity: !isSelected && !!opts.selectedDeviceId ? 0.28 : 0.95,
        }),
      );

      let points: THREE.Vector3[];

      if (aAnchor && bAnchor) {
        if (link.aRackId === link.bRackId) {
          // 同机柜内部跳线：从设备 A 面板 -> 右侧理线槽 -> 设备 B 面板
          const lane = (intraIdx++ % 6) * 0.016;
          const outZ = aAnchor.front.z + 0.055 + lane;
          const railX = aAnchor.sideX + lane;
          const midY = (aAnchor.front.y + bAnchor.front.y) / 2;
          points = [
            aAnchor.front.clone(),
            new THREE.Vector3(aAnchor.front.x + 0.04, aAnchor.front.y, outZ),
            new THREE.Vector3(railX, aAnchor.front.y, outZ),
            new THREE.Vector3(railX, midY, outZ + 0.015),
            new THREE.Vector3(railX, bAnchor.front.y, outZ),
            new THREE.Vector3(bAnchor.front.x + 0.04, bAnchor.front.y, outZ),
            bAnchor.front.clone(),
          ];
        } else {
          // 跨机柜连线：出面板 -> 沿立柱上升 -> 机柜顶部桥架 -> 下降至目标机柜设备面板
          const lane = (crossIdx++ % 8) * 0.022;
          const trayY = maxRackHeight + 0.22 + lane;
          points = [
            aAnchor.front.clone(),
            new THREE.Vector3(aAnchor.sideX + 0.02, aAnchor.front.y, aAnchor.front.z + 0.06),
            new THREE.Vector3(aAnchor.sideX + 0.02, trayY, aAnchor.rackTop.z),
            new THREE.Vector3((aAnchor.sideX + bAnchor.sideX) / 2, trayY + 0.05, (aAnchor.rackTop.z + bAnchor.rackTop.z) / 2),
            new THREE.Vector3(bAnchor.sideX + 0.02, trayY, bAnchor.rackTop.z),
            new THREE.Vector3(bAnchor.sideX + 0.02, bAnchor.front.y, bAnchor.front.z + 0.06),
            bAnchor.front.clone(),
          ];
        }
      } else {
        // 单端在本场景中的外部上联：绘制上升至顶部桥架的上联指示线与端口节点
        const anchor = (aAnchor || bAnchor)!;
        const lane = (crossIdx++ % 6) * 0.025;
        const topEnd = new THREE.Vector3(anchor.sideX + 0.04 + lane, maxRackHeight + 0.26, anchor.rackTop.z);
        points = [
          anchor.front.clone(),
          new THREE.Vector3(anchor.sideX + 0.03, anchor.front.y, anchor.front.z + 0.06),
          topEnd,
        ];
        const orb = new THREE.Mesh(trackGeo(new THREE.SphereGeometry(0.024, 12, 12)), cableMat);
        orb.position.copy(topEnd);
        orb.userData = { kind: 'link', link } as PickMeta;
        root.add(orb);
        pickables.push(orb);
      }

      const curve = new THREE.CatmullRomCurve3(points);
      const radius = isSelected ? 0.011 : 0.007;
      const tubeGeo = trackGeo(new THREE.TubeGeometry(curve, 32, radius, 8, false));
      const tubeMesh = new THREE.Mesh(tubeGeo, cableMat);
      tubeMesh.userData = { kind: 'link', link } as PickMeta;
      root.add(tubeMesh);
      pickables.push(tubeMesh);
    }
  }

  // 计算场景包围球以便自动适配相机
  const box = new THREE.Box3().setFromObject(root);
  const sphere = new THREE.Sphere();
  if (box.isEmpty()) {
    sphere.center.set(0, 1, 0);
    sphere.radius = 2;
  } else {
    box.getBoundingSphere(sphere);
  }

  return {
    root,
    pickables,
    rackCenters,
    deviceCenters,
    boundsCenter: sphere.center,
    boundsRadius: Math.max(1.2, sphere.radius),
    pulsingMaterials,
    dispose: () => {
      for (const g of geometries) g.dispose();
      for (const m of materials) m.dispose();
      for (const t of textures) t.dispose();
    },
  };
}
