import * as THREE from 'three';
import type { Device, Endpoint, OfficeScene, OfficeSeat, OfficeZone } from '@/services/hoptrace';

const DESK_W = 1.15;
const DESK_D = 0.62;
const DESK_H = 0.74;
const COL_STEP = 1.38;
const ROW_STEP = 1.52;
const ZONE_PAD_X = 0.65;
const ZONE_PAD_Z = 0.72;
const ROOM_WALL_H = 2.35;

export interface OfficeCableMeta {
  seatLabel: string;
  endpointName: string;
  endpointIp: string;
  deviceName: string;
  ifName: string;
  status: string;
  isWireless: boolean;
}

export interface OfficePickMeta {
  kind: 'zone' | 'seat' | 'cable' | 'hub' | 'rotateHandle';
  zone?: OfficeZone;
  row?: number;
  col?: number;
  seat?: OfficeSeat;
  endpoint?: Endpoint;
  device?: Device;
  cable?: OfficeCableMeta;
}

export interface ZoneGroupHandle {
  group: THREE.Group;
  zone: OfficeZone;
  offX: number;
  offZ: number;
}

export interface BuiltOfficeScene {
  root: THREE.Group;
  pickables: THREE.Object3D[];
  zoneCenters: Map<string, THREE.Vector3>;
  zoneGroups: Map<string, ZoneGroupHandle>;
  boundsCenter: THREE.Vector3;
  boundsRadius: number;
  applySelection: (opts: {
    selectedZoneId?: string | null;
    selectedSeatKey?: string | null;
    showLinks?: boolean;
    showLabels?: boolean;
  }) => void;
  dispose: () => void;
}

function createPlaqueTexture(title: string, subtitle: string, accent: string): THREE.CanvasTexture {
  const canvas = document.createElement('canvas');
  canvas.width = 512;
  canvas.height = 112;
  const ctx = canvas.getContext('2d')!;

  ctx.fillStyle = '#ffffff';
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.strokeStyle = '#cbd5e1';
  ctx.lineWidth = 4;
  ctx.strokeRect(2, 2, canvas.width - 4, canvas.height - 4);

  ctx.fillStyle = accent || '#3b82f6';
  ctx.fillRect(0, 0, 14, canvas.height);

  ctx.fillStyle = '#0f172a';
  ctx.font = 'bold 30px -apple-system, BlinkMacSystemFont, sans-serif';
  ctx.textBaseline = 'top';
  ctx.fillText(title.slice(0, 22), 26, 18);

  ctx.fillStyle = '#475569';
  ctx.font = '20px ui-monospace, SFMono-Regular, Menlo, monospace';
  ctx.fillText(subtitle.slice(0, 34), 26, 64);

  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.anisotropy = 4;
  return tex;
}

function buildRoundedPath(waypoints: THREE.Vector3[], cornerRadius = 0.08): THREE.CurvePath<THREE.Vector3> {
  const pts: THREE.Vector3[] = [];
  for (const p of waypoints) {
    if (pts.length === 0 || pts[pts.length - 1].distanceTo(p) > 0.005) {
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
    const r = Math.min(cornerRadius, d1 * 0.4, d2 * 0.4);
    if (r < 0.005) {
      path.add(new THREE.LineCurve3(cursor, curr));
      cursor = curr.clone();
      continue;
    }
    const dirIn = new THREE.Vector3().subVectors(curr, prev).normalize();
    const dirOut = new THREE.Vector3().subVectors(next, curr).normalize();
    const pBefore = curr.clone().addScaledVector(dirIn, -r);
    const pAfter = curr.clone().addScaledVector(dirOut, r);
    if (cursor.distanceTo(pBefore) > 0.002) {
      path.add(new THREE.LineCurve3(cursor, pBefore));
    }
    path.add(new THREE.QuadraticBezierCurve3(pBefore, curr, pAfter));
    cursor = pAfter;
  }
  const last = pts[pts.length - 1];
  if (cursor.distanceTo(last) > 0.002) {
    path.add(new THREE.LineCurve3(cursor, last));
  }
  return path;
}

export function buildOfficeSceneGraph(
  sceneData: OfficeScene,
  opts: {
    selectedZoneId?: string | null;
    selectedSeatKey?: string | null; // `${zoneId}:${row}:${col}`
    showLinks?: boolean;
    showLabels?: boolean;
  },
): BuiltOfficeScene {
  const root = new THREE.Group();
  const pickables: THREE.Object3D[] = [];
  const zoneCenters = new Map<string, THREE.Vector3>();
  const zoneGroups = new Map<string, ZoneGroupHandle>();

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

  const zones = sceneData.zones || [];
  const seats = sceneData.seats || [];
  const endpoints = sceneData.endpoints || [];
  const devices = sceneData.devices || [];

  const epById = new Map<string, Endpoint>();
  for (const e of endpoints) epById.set(e.id, e);

  const devById = new Map<string, Device>();
  for (const d of devices) devById.set(d.id, d);

  const seatByKey = new Map<string, OfficeSeat>();
  for (const s of seats) seatByKey.set(`${s.zoneId}:${s.row}:${s.col}`, s);

  const labelObjects: THREE.Object3D[] = [];
  const linkGroup = new THREE.Group();
  root.add(linkGroup);
  const zoneBorders = new Map<string, { mat: THREE.LineBasicMaterial; accent: string }>();
  const zoneRotateGroups = new Map<string, THREE.Group>();
  const seatDeskMeshes = new Map<string, { mesh: THREE.Mesh; occupied: boolean }>();

  // 计算每个区域的尺寸与世界坐标（多个未设定坐标的 (0,0) 区域自动水平排开，避免拖动单个区域后其余 (0,0) 区域坍缩重叠）
  interface ZoneBox {
    zone: OfficeZone;
    cx: number;
    cz: number;
    w: number;
    d: number;
  }
  const boxes: ZoneBox[] = [];
  const zeroZonesCount = zones.filter((z) => !z.posX && !z.posZ).length;
  const spreadZeroZones = zeroZonesCount > 1;
  let autoCursorX = 0;
  if (spreadZeroZones) {
    let maxPlacedRight = -Infinity;
    for (const z of zones) {
      if (z.posX || z.posZ) {
        const zw = z.kind === 'closet' ? 1.5 : z.widthM > 0 ? z.widthM : Math.max(2.4, Math.max(1, z.cols) * COL_STEP + ZONE_PAD_X * 2);
        maxPlacedRight = Math.max(maxPlacedRight, (z.posX || 0) + zw / 2);
      }
    }
    if (Number.isFinite(maxPlacedRight)) {
      autoCursorX = maxPlacedRight + 1.4;
    }
  }

  for (const z of zones) {
    const isCloset = z.kind === 'closet';
    const w = isCloset
      ? 1.5
      : z.widthM > 0
        ? z.widthM
        : Math.max(2.4, Math.max(1, z.cols) * COL_STEP + ZONE_PAD_X * 2);
    const d = isCloset
      ? 1.5
      : z.depthM > 0
        ? z.depthM
        : Math.max(2.4, Math.max(1, z.rows) * ROW_STEP + ZONE_PAD_Z * 2);

    const isZero = !z.posX && !z.posZ;
    let cx = z.posX || 0;
    let cz = z.posZ || 0;
    if (spreadZeroZones && isZero) {
      cx = autoCursorX + w / 2;
      cz = 0;
      autoCursorX += w + 1.4;
    }
    boxes.push({ zone: z, cx, cz, w, d });
  }

  // 整体居中偏移
  let minX = Infinity;
  let maxX = -Infinity;
  let minZ = Infinity;
  let maxZ = -Infinity;
  for (const b of boxes) {
    minX = Math.min(minX, b.cx - b.w / 2);
    maxX = Math.max(maxX, b.cx + b.w / 2);
    minZ = Math.min(minZ, b.cz - b.d / 2);
    maxZ = Math.max(maxZ, b.cz + b.d / 2);
  }
  const offX = boxes.length > 0 ? (minX + maxX) / 2 : 0;
  const offZ = boxes.length > 0 ? (minZ + maxZ) / 2 : 0;

  // 共享几何体与材质
  const deskTopGeo = trackGeo(new THREE.BoxGeometry(DESK_W, 0.04, DESK_D));
  const deskLegGeo = trackGeo(new THREE.BoxGeometry(0.05, DESK_H - 0.04, DESK_D - 0.08));
  const dividerGeo = trackGeo(new THREE.BoxGeometry(DESK_W - 0.04, 0.34, 0.025));
  const chairSeatGeo = trackGeo(new THREE.BoxGeometry(0.46, 0.06, 0.44));
  const chairBackGeo = trackGeo(new THREE.BoxGeometry(0.44, 0.44, 0.05));
  const monitorGeo = trackGeo(new THREE.BoxGeometry(0.52, 0.32, 0.03));
  const standGeo = trackGeo(new THREE.BoxGeometry(0.08, 0.14, 0.06));
  const ledGeo = trackGeo(new THREE.SphereGeometry(0.032, 8, 8));

  const deskTopMat = trackMat(new THREE.MeshStandardMaterial({ color: '#f8fafc', roughness: 0.55, metalness: 0.05 }));
  const deskTopOccupiedMat = trackMat(new THREE.MeshStandardMaterial({ color: '#eef6ff', roughness: 0.5, metalness: 0.05 }));
  const deskTopSelectedMat = trackMat(new THREE.MeshStandardMaterial({ color: '#bae6fd', roughness: 0.4, metalness: 0.08 }));
  const deskLegMat = trackMat(new THREE.MeshStandardMaterial({ color: '#64748b', roughness: 0.5, metalness: 0.35 }));
  const dividerMat = trackMat(new THREE.MeshStandardMaterial({ color: '#cbd5e1', roughness: 0.7 }));
  const chairMat = trackMat(new THREE.MeshStandardMaterial({ color: '#475569', roughness: 0.75 }));
  const monitorFrameMat = trackMat(new THREE.MeshStandardMaterial({ color: '#1e293b', roughness: 0.4, metalness: 0.3 }));
  const screenOnlineMat = trackMat(new THREE.MeshStandardMaterial({ color: '#38bdf8', emissive: '#0284c7', emissiveIntensity: 0.35 }));
  const screenOfflineMat = trackMat(new THREE.MeshStandardMaterial({ color: '#334155', roughness: 0.6 }));
  const ledOnlineMat = trackMat(new THREE.MeshBasicMaterial({ color: '#22c55e' }));
  const ledOfflineMat = trackMat(new THREE.MeshBasicMaterial({ color: '#ef4444' }));

  const wallBaseMat = trackMat(new THREE.MeshStandardMaterial({ color: '#e2e8f0', roughness: 0.75 }));
  const wallGlassMat = trackMat(
    new THREE.MeshStandardMaterial({
      color: '#bae6fd',
      transparent: true,
      opacity: 0.28,
      roughness: 0.15,
      metalness: 0.1,
      depthWrite: false,
    }),
  );
  const frameMat = trackMat(new THREE.MeshStandardMaterial({ color: '#475569', metalness: 0.45, roughness: 0.35 }));

  // 记录布线所需的工位出线口与弱电间汇聚点
  interface CableEndpointAnchor {
    deskPos: THREE.Vector3;
    rowZ: number;
    zoneEdgeZ: number;
    seatLabel: string;
    endpoint: Endpoint;
  }
  const cableAnchors: CableEndpointAnchor[] = [];
  const closetHubs: { zone: OfficeZone; pos: THREE.Vector3; deviceId?: string }[] = [];

  for (const b of boxes) {
    const z = b.zone;
    const cx = b.cx - offX;
    const cz = b.cz - offZ;
    const accent = z.color || (z.kind === 'room' ? '#8b5cf6' : z.kind === 'closet' ? '#0284c7' : '#3b82f6');
    const isZoneSelected = opts.selectedZoneId === z.id;

    zoneCenters.set(z.id, new THREE.Vector3(cx, 0.8, cz));

    const zGroup = new THREE.Group();
    const rotRad = -((z.rotationDeg || 0) * Math.PI) / 180;
    zGroup.position.set(cx, 0, cz);
    zGroup.rotation.y = rotRad;
    root.add(zGroup);
    zoneGroups.set(z.id, { group: zGroup, zone: z, offX, offZ });

    const toWorldXZ = (lx: number, lz: number): [number, number] => {
      const cos = Math.cos(rotRad);
      const sin = Math.sin(rotRad);
      return [cx + lx * cos + lz * sin, cz - lx * sin + lz * cos];
    };

    // 区域地毯/地面
    const matColor = new THREE.Color(accent).lerp(new THREE.Color('#ffffff'), 0.84);
    const floorMat = trackMat(
      new THREE.MeshStandardMaterial({
        color: matColor,
        roughness: 0.85,
        metalness: 0.05,
      }),
    );
    const floorMesh = new THREE.Mesh(trackGeo(new THREE.BoxGeometry(b.w, 0.02, b.d)), floorMat);
    floorMesh.position.set(0, 0.01, 0);
    floorMesh.userData = { kind: 'zone', zone: z } as OfficePickMeta;
    zGroup.add(floorMesh);
    pickables.push(floorMesh);

    // 区域外边框线
    const borderGeo = trackGeo(new THREE.EdgesGeometry(trackGeo(new THREE.BoxGeometry(b.w + 0.02, 0.03, b.d + 0.02))));
    const borderMat = trackMat(new THREE.LineBasicMaterial({ color: isZoneSelected ? '#0284c7' : accent }));
    const borderWire = new THREE.LineSegments(borderGeo, borderMat);
    borderWire.position.set(0, 0.02, 0);
    zGroup.add(borderWire);
    zoneBorders.set(z.id, { mat: borderMat, accent });

    // 预建 3D 任意角度旋转拖拽手柄，选中时就地切换 visible，避免点击重建整个场景
    {
      const rotateGroup = new THREE.Group();
      rotateGroup.visible = isZoneSelected;
      const handleDist = b.d / 2 + 0.58;
      const ringRadius = Math.hypot(b.w / 2, b.d / 2) + 0.22;
      const ringGeo = trackGeo(new THREE.RingGeometry(ringRadius - 0.025, ringRadius + 0.025, 48));
      const ringMat = trackMat(
        new THREE.MeshBasicMaterial({
          color: '#0284c7',
          transparent: true,
          opacity: 0.35,
          side: THREE.DoubleSide,
        }),
      );
      const ringMesh = new THREE.Mesh(ringGeo, ringMat);
      ringMesh.rotation.x = -Math.PI / 2;
      ringMesh.position.set(0, 0.025, 0);
      rotateGroup.add(ringMesh);

      const stemGeo = trackGeo(new THREE.BoxGeometry(0.05, 0.04, 0.56));
      const stemMat = trackMat(new THREE.MeshBasicMaterial({ color: '#0284c7' }));
      const stemMesh = new THREE.Mesh(stemGeo, stemMat);
      stemMesh.position.set(0, 0.05, b.d / 2 + 0.28);
      rotateGroup.add(stemMesh);

      const knobGeo = trackGeo(new THREE.CylinderGeometry(0.18, 0.18, 0.1, 24));
      const knobMat = trackMat(
        new THREE.MeshStandardMaterial({
          color: '#0284c7',
          emissive: '#38bdf8',
          emissiveIntensity: 0.35,
          roughness: 0.25,
          metalness: 0.2,
        }),
      );
      const knobMesh = new THREE.Mesh(knobGeo, knobMat);
      knobMesh.position.set(0, 0.08, handleDist);
      knobMesh.userData = { kind: 'rotateHandle', zone: z } as OfficePickMeta;
      rotateGroup.add(knobMesh);
      zGroup.add(rotateGroup);
      zoneRotateGroups.set(z.id, rotateGroup);
      pickables.push(knobMesh);
    }

    // 区域铭牌（始终构建，通过 visible 就地切换显隐）
    {
      const kindLabel = z.kind === 'room' ? '独立房间' : z.kind === 'closet' ? '弱电间' : '开放工位区';
      const title = z.code ? `${z.code} · ${z.name}` : z.name;
      const sub =
        z.kind === 'closet'
          ? kindLabel
          : `${kindLabel} · ${z.rows}排×${z.cols}列 · 已绑 ${z.assignedCount}/${z.seatCount}`;
      const pTex = trackTex(createPlaqueTexture(title, sub, accent));
      const pMat = trackMat(new THREE.MeshBasicMaterial({ map: pTex, side: THREE.DoubleSide }));
      const plaque = new THREE.Mesh(trackGeo(new THREE.PlaneGeometry(Math.min(b.w - 0.2, 2.2), 0.44)), pMat);
      if (z.kind === 'room') {
        plaque.position.set(0, ROOM_WALL_H + 0.26, b.d / 2);
      } else if (z.kind === 'closet') {
        plaque.position.set(0, 1.95, b.d / 2);
      } else {
        plaque.rotation.x = -Math.PI / 2;
        plaque.position.set(0, 0.026, b.d / 2 - 0.28);
      }
      plaque.userData = { kind: 'zone', zone: z } as OfficePickMeta;
      plaque.visible = opts.showLabels !== false;
      zGroup.add(plaque);
      labelObjects.push(plaque);
      pickables.push(plaque);
    }

    // 独立小房间：绘制半透明玻璃隔墙 + 前墙门洞 + 铝合金门框
    if (z.kind === 'room') {
      const wallT = 0.06;
      const baseH = 0.85;
      const glassH = ROOM_WALL_H - baseH;
      const addWall = (wx: number, wz: number, ww: number, wd: number) => {
        const lower = new THREE.Mesh(trackGeo(new THREE.BoxGeometry(ww, baseH, wd)), wallBaseMat);
        lower.position.set(wx, baseH / 2, wz);
        zGroup.add(lower);
        const upper = new THREE.Mesh(trackGeo(new THREE.BoxGeometry(ww, glassH, wd * 0.5)), wallGlassMat);
        upper.position.set(wx, baseH + glassH / 2, wz);
        zGroup.add(upper);
        const topBar = new THREE.Mesh(trackGeo(new THREE.BoxGeometry(ww, 0.06, wd)), frameMat);
        topBar.position.set(wx, ROOM_WALL_H, wz);
        zGroup.add(topBar);
      };
      // 后墙、左墙、右墙
      addWall(0, -b.d / 2 + wallT / 2, b.w, wallT);
      addWall(-b.w / 2 + wallT / 2, 0, wallT, b.d);
      addWall(b.w / 2 - wallT / 2, 0, wallT, b.d);
      // 前墙（中间留 1.05m 门洞）
      const doorW = Math.min(1.05, b.w * 0.42);
      const sideW = (b.w - doorW) / 2;
      if (sideW > 0.15) {
        addWall(-b.w / 2 + sideW / 2, b.d / 2 - wallT / 2, sideW, wallT);
        addWall(b.w / 2 - sideW / 2, b.d / 2 - wallT / 2, sideW, wallT);
      }
      // 门洞过梁
      const lintel = new THREE.Mesh(trackGeo(new THREE.BoxGeometry(doorW, 0.25, wallT)), frameMat);
      lintel.position.set(0, ROOM_WALL_H - 0.125, b.d / 2 - wallT / 2);
      zGroup.add(lintel);
    }

    // 弱电间 / 配线箱：绘制小型配线柜作为布线汇聚中心
    if (z.kind === 'closet') {
      const cab = new THREE.Mesh(
        trackGeo(new THREE.BoxGeometry(0.68, 1.55, 0.68)),
        trackMat(new THREE.MeshStandardMaterial({ color: '#1e293b', metalness: 0.45, roughness: 0.4 })),
      );
      cab.position.set(0, 0.8, 0);
      cab.userData = { kind: 'zone', zone: z } as OfficePickMeta;
      zGroup.add(cab);
      pickables.push(cab);

      const led = new THREE.Mesh(
        trackGeo(new THREE.BoxGeometry(0.56, 0.03, 0.02)),
        trackMat(new THREE.MeshBasicMaterial({ color: '#38bdf8' })),
      );
      led.position.set(0, 1.48, 0.35);
      zGroup.add(led);

      const closetSeat = seatByKey.get(`${z.id}:1:1`);
      closetHubs.push({
        zone: z,
        pos: new THREE.Vector3(cx, 0.3, cz),
        deviceId: closetSeat?.deviceId && closetSeat.deviceId !== '0' ? closetSeat.deviceId : undefined,
      });
      continue;
    }

    // 按排/列渲染工位（Rows × Cols）
    const startX = -((z.cols - 1) * COL_STEP) / 2;
    const startZ = -((z.rows - 1) * ROW_STEP) / 2;

    for (let r = 1; r <= z.rows; r++) {
      for (let c = 1; c <= z.cols; c++) {
        const dx = startX + (c - 1) * COL_STEP;
        const dz = startZ + (r - 1) * ROW_STEP;
        const seatKey = `${z.id}:${r}:${c}`;
        const seat = seatByKey.get(seatKey);
        const ep = seat?.endpointId && seat.endpointId !== '0' ? epById.get(seat.endpointId) : undefined;
        const isSeatSelected = opts.selectedSeatKey === seatKey;

        const deskGroup = new THREE.Group();
        deskGroup.position.set(dx, 0, dz);
        zGroup.add(deskGroup);

        const topMat = isSeatSelected
          ? deskTopSelectedMat
          : ep
            ? deskTopOccupiedMat
            : deskTopMat;

        const topMesh = new THREE.Mesh(deskTopGeo, topMat);
        topMesh.position.set(0, DESK_H, 0);
        topMesh.userData = {
          kind: 'seat',
          zone: z,
          row: r,
          col: c,
          seat,
          endpoint: ep,
        } as OfficePickMeta;
        deskGroup.add(topMesh);
        seatDeskMeshes.set(seatKey, { mesh: topMesh, occupied: !!ep });
        pickables.push(topMesh);

        // 桌腿（左右侧板）
        for (const lx of [-DESK_W / 2 + 0.04, DESK_W / 2 - 0.04]) {
          const leg = new THREE.Mesh(deskLegGeo, deskLegMat);
          leg.position.set(lx, (DESK_H - 0.04) / 2, 0);
          deskGroup.add(leg);
        }

        // 桌面背板小隔断
        const div = new THREE.Mesh(dividerGeo, dividerMat);
        div.position.set(0, DESK_H + 0.18, -DESK_D / 2 + 0.02);
        deskGroup.add(div);

        // 办公椅剪影
        const cSeat = new THREE.Mesh(chairSeatGeo, chairMat);
        cSeat.position.set(0, 0.44, DESK_D / 2 + 0.24);
        deskGroup.add(cSeat);
        const cBack = new THREE.Mesh(chairBackGeo, chairMat);
        cBack.position.set(0, 0.68, DESK_D / 2 + 0.44);
        deskGroup.add(cBack);

        // 已绑定终端时：绘制显示器 + 状态指示灯
        if (ep) {
          const stand = new THREE.Mesh(standGeo, monitorFrameMat);
          stand.position.set(0, DESK_H + 0.09, -0.14);
          deskGroup.add(stand);

          const mon = new THREE.Mesh(monitorGeo, [
            monitorFrameMat,
            monitorFrameMat,
            monitorFrameMat,
            monitorFrameMat,
            ep.status === 'online' ? screenOnlineMat : screenOfflineMat,
            monitorFrameMat,
          ]);
          mon.position.set(0, DESK_H + 0.3, -0.14);
          mon.userData = topMesh.userData;
          deskGroup.add(mon);
          pickables.push(mon);

          const led = new THREE.Mesh(ledGeo, ep.status === 'online' ? ledOnlineMat : ledOfflineMat);
          led.position.set(DESK_W / 2 - 0.12, DESK_H + 0.05, -0.16);
          deskGroup.add(led);

          const label = seat?.label || `${z.code || 'Z'}-${r}-${String(c).padStart(2, '0')}`;
          const [wx, wz] = toWorldXZ(dx, dz - DESK_D / 2 + 0.06);
          const [, rowWz] = toWorldXZ(dx, dz - DESK_D / 2 - 0.12);
          cableAnchors.push({
            deskPos: new THREE.Vector3(wx, DESK_H - 0.04, wz),
            rowZ: rowWz,
            zoneEdgeZ: cz - b.d / 2 - 0.22,
            seatLabel: label,
            endpoint: ep,
          });
        }
      }
    }
  }

  // 办公区模拟布线（放入独立 linkGroup，切换 showLinks 时仅翻转 visible）
  linkGroup.visible = opts.showLinks !== false;
  if (cableAnchors.length > 0) {
    // 若用户未单独建弱电间，在区域北侧自动绘制一个楼层配线汇集点
    let defaultHubPos: THREE.Vector3;
    if (closetHubs.length > 0) {
      defaultHubPos = closetHubs[0].pos;
    } else {
      const hubZ = (boxes.length > 0 ? minZ - offZ : 0) - 1.35;
      defaultHubPos = new THREE.Vector3(0, 0.3, hubZ);
      const hubMesh = new THREE.Mesh(
        trackGeo(new THREE.BoxGeometry(0.8, 1.35, 0.5)),
        trackMat(new THREE.MeshStandardMaterial({ color: '#1e293b', metalness: 0.45, roughness: 0.4 })),
      );
      hubMesh.position.set(0, 0.68, hubZ);
      hubMesh.userData = { kind: 'hub' } as OfficePickMeta;
      root.add(hubMesh);
      pickables.push(hubMesh);

      const hTex = trackTex(createPlaqueTexture('楼层配线汇集点', '办公区网线统一汇聚至机房接入交换机', '#0284c7'));
      const hMat = trackMat(new THREE.MeshBasicMaterial({ map: hTex, side: THREE.DoubleSide }));
      const hPlane = new THREE.Mesh(trackGeo(new THREE.PlaneGeometry(1.8, 0.4)), hMat);
      hPlane.position.set(0, 1.62, hubZ + 0.26);
      hPlane.visible = opts.showLabels !== false;
      labelObjects.push(hPlane);
      root.add(hPlane);
    }

    const cableMatPool = new Map<string, THREE.MeshStandardMaterial>();
    const getCableMat = (hex: string) => {
      let m = cableMatPool.get(hex);
      if (!m) {
        m = trackMat(new THREE.MeshStandardMaterial({ color: hex, roughness: 0.4, metalness: 0.1 }));
        cableMatPool.set(hex, m);
      }
      return m;
    };

    const trunkZ = (boxes.length > 0 ? minZ - offZ : 0) - 0.65;

    cableAnchors.forEach((a, idx) => {
      const ep = a.endpoint;
      const sw = ep.deviceId ? devById.get(ep.deviceId) : undefined;
      const hub = closetHubs.find((h) => h.deviceId && h.deviceId === ep.deviceId)?.pos || defaultHubPos;
      const isWireless = ep.accessType === 'wireless';
      const color =
        ep.status !== 'online' ? '#ef4444' : isWireless ? '#06b6d4' : '#16a34a';

      // 每条线缆分配独立的低高度/Z 槽道避免重叠 Z-fighting
      const laneY = 0.035 + (idx % 4) * 0.016;
      const laneZ = trunkZ - Math.floor(idx / 4) * 0.025;
      const hubX = hub.x + ((idx % 5) - 2) * 0.045;

      const waypoints = isWireless
        ? [
            new THREE.Vector3(a.deskPos.x, DESK_H + 0.35, a.deskPos.z),
            new THREE.Vector3(a.deskPos.x, 2.2, a.deskPos.z),
            new THREE.Vector3(hubX, 2.2, hub.z),
            new THREE.Vector3(hubX, 1.25, hub.z),
          ]
        : [
            a.deskPos,
            new THREE.Vector3(a.deskPos.x, laneY, a.deskPos.z),
            new THREE.Vector3(a.deskPos.x, laneY, a.rowZ),
            new THREE.Vector3(a.deskPos.x, laneY, laneZ),
            new THREE.Vector3(hubX, laneY, laneZ),
            new THREE.Vector3(hubX, laneY, hub.z),
            new THREE.Vector3(hubX, hub.y + 0.55, hub.z),
          ];

      const path = buildRoundedPath(waypoints, 0.07);
      if (path.curves.length === 0) return;
      const tubeGeo = trackGeo(new THREE.TubeGeometry(path, Math.min(48, waypoints.length * 8), 0.011, 6, false));
      const mesh = new THREE.Mesh(tubeGeo, getCableMat(color));
      mesh.userData = {
        kind: 'cable',
        cable: {
          seatLabel: a.seatLabel,
          endpointName: ep.name || ep.ip || ep.mac,
          endpointIp: ep.ip || '',
          deviceName: sw?.name || ep.deviceName || '接入交换机',
          ifName: ep.ifName || (isWireless ? `Wi-Fi (${ep.ssid || 'AP'})` : '-'),
          status: ep.status,
          isWireless,
        },
      } as OfficePickMeta;
      linkGroup.add(mesh);
      pickables.push(mesh);
    });
  }

  const box = new THREE.Box3().setFromObject(root);
  const sphere = new THREE.Sphere();
  if (box.isEmpty()) {
    sphere.center.set(0, 0.8, 0);
    sphere.radius = 4;
  } else {
    box.getBoundingSphere(sphere);
  }

  const applySelection: BuiltOfficeScene['applySelection'] = (next) => {
    linkGroup.visible = next.showLinks !== false;
    const showLbl = next.showLabels !== false;
    for (const lbl of labelObjects) {
      lbl.visible = showLbl;
    }
    for (const [zid, info] of zoneBorders.entries()) {
      const sel = next.selectedZoneId === zid;
      info.mat.color.set(sel ? '#0284c7' : info.accent);
      const rg = zoneRotateGroups.get(zid);
      if (rg) rg.visible = sel;
    }
    for (const [skey, rec] of seatDeskMeshes.entries()) {
      rec.mesh.material =
        next.selectedSeatKey === skey
          ? deskTopSelectedMat
          : rec.occupied
            ? deskTopOccupiedMat
            : deskTopMat;
    }
  };

  return {
    root,
    pickables,
    zoneCenters,
    zoneGroups,
    boundsCenter: sphere.center,
    boundsRadius: Math.max(2.5, sphere.radius),
    applySelection,
    dispose: () => {
      for (const g of geometries) g.dispose();
      for (const m of materials) m.dispose();
      for (const t of textures) t.dispose();
    },
  };
}
