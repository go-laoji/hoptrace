import { Tag } from 'antd';
import React, { useEffect, useRef, useState } from 'react';
import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import type { Device, Endpoint, Rack, RackLink, RackScene } from '@/services/hoptrace';
import { buildRackSceneGraph, type BuiltSceneResult, type PickMeta } from './sceneBuilder';

export type CameraPreset = 'iso' | 'front' | 'rear' | 'top';

export interface Rack3DViewerProps {
  sceneData: RackScene;
  height?: number | string;
  selectedRackId?: string | null;
  selectedDeviceId?: string | null;
  selectedEndpointId?: string | null;
  selectedLinkId?: string | null;
  showLinks?: boolean;
  showLabels?: boolean;
  cameraPreset?: CameraPreset;
  presetVersion?: number;
  onSelectRack?: (rack: Rack | null) => void;
  onSelectDevice?: (device: Device | null) => void;
  onSelectEndpoint?: (endpoint: Endpoint | null) => void;
  onSelectLink?: (link: RackLink | null) => void;
  onSelectEmptySlot?: (rack: Rack, uStart: number, maxAvailableU: number) => void;
}

interface HoverState {
  x: number;
  y: number;
  meta: PickMeta;
}

export const Rack3DViewer: React.FC<Rack3DViewerProps> = ({
  sceneData,
  height = 620,
  selectedRackId,
  selectedDeviceId,
  selectedEndpointId,
  selectedLinkId,
  showLinks = true,
  showLabels = true,
  cameraPreset = 'iso',
  presetVersion = 0,
  onSelectRack,
  onSelectDevice,
  onSelectEndpoint,
  onSelectLink,
  onSelectEmptySlot,
}) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [hover, setHover] = useState<HoverState | null>(null);

  const rendererRef = useRef<THREE.WebGLRenderer | null>(null);
  const sceneRef = useRef<THREE.Scene | null>(null);
  const cameraRef = useRef<THREE.PerspectiveCamera | null>(null);
  const controlsRef = useRef<OrbitControls | null>(null);
  const builtRef = useRef<BuiltSceneResult | null>(null);
  const targetCameraPosRef = useRef<THREE.Vector3 | null>(null);
  const targetLookAtRef = useRef<THREE.Vector3 | null>(null);
  const hoveredSlotMeshRef = useRef<THREE.Mesh | null>(null);

  const callbacksRef = useRef({
    onSelectRack,
    onSelectDevice,
    onSelectEndpoint,
    onSelectLink,
    onSelectEmptySlot,
  });
  callbacksRef.current = {
    onSelectRack,
    onSelectDevice,
    onSelectEndpoint,
    onSelectLink,
    onSelectEmptySlot,
  };

  // 初始化 Three.js 场景与渲染循环
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const scene = new THREE.Scene();
    scene.background = new THREE.Color('#f1f5f9');
    scene.fog = new THREE.Fog('#f1f5f9', 22, 48);
    sceneRef.current = scene;

    const width = Math.max(1, el.clientWidth);
    const h = Math.max(1, el.clientHeight);
    const camera = new THREE.PerspectiveCamera(42, width / h, 0.05, 100);
    camera.position.set(2.4, 2.2, 3.6);
    cameraRef.current = camera;

    const renderer = new THREE.WebGLRenderer({ antialias: true, powerPreference: 'high-performance' });
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setSize(width, h);
    renderer.shadowMap.enabled = true;
    renderer.shadowMap.type = THREE.PCFSoftShadowMap;
    renderer.toneMapping = THREE.ACESFilmicToneMapping;
    renderer.toneMappingExposure = 1.15;
    el.appendChild(renderer.domElement);
    rendererRef.current = renderer;

    const controls = new OrbitControls(camera, renderer.domElement);
    controls.enableDamping = true;
    controls.dampingFactor = 0.08;
    controls.maxPolarAngle = Math.PI * 0.49;
    controls.minDistance = 0.7;
    controls.maxDistance = 24;
    controls.target.set(0, 1.0, 0);
    controlsRef.current = controls;

    // 灯光系统（明亮柔和的日间机房照明，确保深色设备面板细节清晰可见）
    const ambient = new THREE.AmbientLight('#ffffff', 1.15);
    scene.add(ambient);

    const hemi = new THREE.HemisphereLight('#ffffff', '#cbd5e1', 0.95);
    scene.add(hemi);

    const keyLight = new THREE.DirectionalLight('#ffffff', 1.35);
    keyLight.position.set(5, 8, 7);
    keyLight.castShadow = true;
    keyLight.shadow.mapSize.set(1024, 1024);
    keyLight.shadow.camera.near = 0.5;
    keyLight.shadow.camera.far = 25;
    scene.add(keyLight);

    const fillLight = new THREE.DirectionalLight('#e0f2fe', 0.65);
    fillLight.position.set(-5, 5, 4);
    scene.add(fillLight);

    // 机房地板与网格
    const floorGeo = new THREE.PlaneGeometry(44, 44);
    const floorMat = new THREE.MeshStandardMaterial({
      color: '#e2e8f0',
      roughness: 0.9,
      metalness: 0.05,
    });
    const floor = new THREE.Mesh(floorGeo, floorMat);
    floor.rotation.x = -Math.PI / 2;
    floor.receiveShadow = true;
    scene.add(floor);

    const grid = new THREE.GridHelper(32, 32, '#94a3b8', '#cbd5e1');
    grid.position.y = 0.002;
    scene.add(grid);

    // Raycaster 交互
    const raycaster = new THREE.Raycaster();
    const pointer = new THREE.Vector2();
    let pointerDownPos = { x: 0, y: 0 };

    const resetHoveredSlot = () => {
      if (hoveredSlotMeshRef.current) {
        const mat = hoveredSlotMeshRef.current.material as THREE.MeshBasicMaterial;
        mat.color.set('#94a3b8');
        mat.opacity = 0.12;
        hoveredSlotMeshRef.current = null;
      }
    };

    const pickHit = (clientX: number, clientY: number): THREE.Intersection | null => {
      const built = builtRef.current;
      if (!built || built.pickables.length === 0) return null;
      const rect = renderer.domElement.getBoundingClientRect();
      pointer.x = ((clientX - rect.left) / rect.width) * 2 - 1;
      pointer.y = -((clientY - rect.top) / rect.height) * 2 + 1;
      raycaster.setFromCamera(pointer, camera);
      const hits = raycaster.intersectObjects(built.pickables, false);
      if (hits.length === 0) return null;
      // 优先命中设备、服务器、线缆、空闲 U 槽位，其次才是机柜框架
      return (
        hits.find((hit) => hit.object.userData?.kind === 'device') ||
        hits.find((hit) => hit.object.userData?.kind === 'endpoint') ||
        hits.find((hit) => hit.object.userData?.kind === 'link') ||
        hits.find((hit) => hit.object.userData?.kind === 'slot') ||
        hits[0]
      );
    };

    const onPointerMove = (e: PointerEvent) => {
      const rect = el.getBoundingClientRect();
      const hit = pickHit(e.clientX, e.clientY);
      const meta = (hit?.object.userData as PickMeta) || null;

      resetHoveredSlot();
      if (hit && meta?.kind === 'slot' && hit.object instanceof THREE.Mesh) {
        const mat = hit.object.material as THREE.MeshBasicMaterial;
        mat.color.set('#0284c7');
        mat.opacity = 0.45;
        hoveredSlotMeshRef.current = hit.object;
      }

      if (meta) {
        renderer.domElement.style.cursor = 'pointer';
        setHover({ x: e.clientX - rect.left, y: e.clientY - rect.top, meta });
      } else {
        renderer.domElement.style.cursor = 'grab';
        setHover(null);
      }
    };

    const onPointerDown = (e: PointerEvent) => {
      pointerDownPos = { x: e.clientX, y: e.clientY };
      // 用户手动操作时取消自动平滑跳转
      targetCameraPosRef.current = null;
      targetLookAtRef.current = null;
    };

    const onPointerUp = (e: PointerEvent) => {
      const dx = e.clientX - pointerDownPos.x;
      const dy = e.clientY - pointerDownPos.y;
      if (Math.hypot(dx, dy) > 5) return; // 拖拽旋转不触发点击
      const hit = pickHit(e.clientX, e.clientY);
      const meta = (hit?.object.userData as PickMeta) || null;
      if (!meta) {
        callbacksRef.current.onSelectDevice?.(null);
        callbacksRef.current.onSelectEndpoint?.(null);
        callbacksRef.current.onSelectLink?.(null);
        return;
      }
      if (meta.kind === 'device' && meta.device) {
        callbacksRef.current.onSelectDevice?.(meta.device);
        if (meta.rack) callbacksRef.current.onSelectRack?.(meta.rack);
      } else if (meta.kind === 'endpoint' && meta.endpoint) {
        callbacksRef.current.onSelectEndpoint?.(meta.endpoint);
        if (meta.rack) callbacksRef.current.onSelectRack?.(meta.rack);
      } else if (meta.kind === 'slot' && meta.rack && meta.uStart) {
        callbacksRef.current.onSelectRack?.(meta.rack);
        callbacksRef.current.onSelectEmptySlot?.(meta.rack, meta.uStart, meta.maxAvailableU || 1);
      } else if (meta.kind === 'link' && meta.link) {
        callbacksRef.current.onSelectLink?.(meta.link);
      } else if (meta.kind === 'rack' && meta.rack) {
        callbacksRef.current.onSelectRack?.(meta.rack);
      }
    };

    const onPointerLeave = () => {
      resetHoveredSlot();
      setHover(null);
    };

    renderer.domElement.addEventListener('pointermove', onPointerMove);
    renderer.domElement.addEventListener('pointerdown', onPointerDown);
    renderer.domElement.addEventListener('pointerup', onPointerUp);
    renderer.domElement.addEventListener('pointerleave', onPointerLeave);

    const resizeObserver = new ResizeObserver(() => {
      const w = Math.max(1, el.clientWidth);
      const nh = Math.max(1, el.clientHeight);
      camera.aspect = w / nh;
      camera.updateProjectionMatrix();
      renderer.setSize(w, nh);
    });
    resizeObserver.observe(el);

    let rafId = 0;
    const clock = new THREE.Clock();
    const animate = () => {
      rafId = requestAnimationFrame(animate);
      const t = clock.getElapsedTime();

      // 告警机柜状态灯脉冲动画
      const built = builtRef.current;
      if (built && built.pulsingMaterials.length > 0) {
        const intensity = 0.6 + Math.sin(t * 4) * 0.45;
        for (const mat of built.pulsingMaterials) {
          mat.emissiveIntensity = intensity;
        }
      }

      // 平滑相机聚焦过渡
      if (targetCameraPosRef.current && targetLookAtRef.current) {
        camera.position.lerp(targetCameraPosRef.current, 0.1);
        controls.target.lerp(targetLookAtRef.current, 0.1);
        if (
          camera.position.distanceTo(targetCameraPosRef.current) < 0.02 &&
          controls.target.distanceTo(targetLookAtRef.current) < 0.02
        ) {
          targetCameraPosRef.current = null;
          targetLookAtRef.current = null;
        }
      }

      controls.update();
      renderer.render(scene, camera);
    };
    animate();

    return () => {
      cancelAnimationFrame(rafId);
      resizeObserver.disconnect();
      renderer.domElement.removeEventListener('pointermove', onPointerMove);
      renderer.domElement.removeEventListener('pointerdown', onPointerDown);
      renderer.domElement.removeEventListener('pointerup', onPointerUp);
      renderer.domElement.removeEventListener('pointerleave', onPointerLeave);
      if (builtRef.current) {
        scene.remove(builtRef.current.root);
        builtRef.current.dispose();
        builtRef.current = null;
      }
      floorGeo.dispose();
      floorMat.dispose();
      controls.dispose();
      renderer.dispose();
      if (renderer.domElement.parentNode === el) {
        el.removeChild(renderer.domElement);
      }
    };
  }, []);

  // 数据或选中状态变更时重建机柜/设备/线缆图元
  useEffect(() => {
    const scene = sceneRef.current;
    if (!scene) return;
    hoveredSlotMeshRef.current = null;

    if (builtRef.current) {
      scene.remove(builtRef.current.root);
      builtRef.current.dispose();
      builtRef.current = null;
    }

    const built = buildRackSceneGraph(sceneData, {
      selectedRackId,
      selectedDeviceId,
      selectedEndpointId,
      selectedLinkId,
      showLinks,
      showLabels,
    });
    scene.add(built.root);
    builtRef.current = built;
  }, [sceneData, selectedRackId, selectedDeviceId, selectedEndpointId, selectedLinkId, showLinks, showLabels]);

  // 视角预设或选中机柜变更时平滑定位相机
  useEffect(() => {
    const built = builtRef.current;
    if (!built) return;

    const focusCenter =
      (selectedDeviceId && built.deviceCenters.get(selectedDeviceId)) ||
      (selectedEndpointId && built.endpointCenters.get(selectedEndpointId)) ||
      (selectedRackId && built.rackCenters.get(selectedRackId)) ||
      built.boundsCenter;

    const dist =
      selectedDeviceId || selectedEndpointId
        ? 1.55
        : selectedRackId
          ? 2.85
          : Math.max(3.4, built.boundsRadius * 2.15);

    const nextPos = new THREE.Vector3();
    switch (cameraPreset) {
      case 'front':
        nextPos.set(focusCenter.x, focusCenter.y + 0.12, focusCenter.z + dist);
        break;
      case 'rear':
        nextPos.set(focusCenter.x, focusCenter.y + 0.12, focusCenter.z - dist);
        break;
      case 'top':
        nextPos.set(focusCenter.x, focusCenter.y + dist * 1.15, focusCenter.z + 0.35);
        break;
      case 'iso':
      default:
        nextPos.set(focusCenter.x + dist * 0.58, focusCenter.y + dist * 0.42, focusCenter.z + dist * 0.85);
        break;
    }

    targetCameraPosRef.current = nextPos;
    targetLookAtRef.current = focusCenter.clone();
  }, [cameraPreset, presetVersion, selectedRackId, selectedDeviceId, selectedEndpointId, sceneData.racks.length]);

  return (
    <div
      ref={containerRef}
      style={{
        position: 'relative',
        width: '100%',
        height,
        borderRadius: 8,
        overflow: 'hidden',
        background: '#f1f5f9',
        border: '1px solid #cbd5e1',
      }}
    >
      {/* 悬停浮窗 */}
      {hover && (
        <div
          style={{
            position: 'absolute',
            left: Math.min(hover.x + 14, (containerRef.current?.clientWidth || 600) - 260),
            top: Math.max(12, hover.y - 10),
            pointerEvents: 'none',
            background: 'rgba(255, 255, 255, 0.96)',
            border: '1px solid #cbd5e1',
            borderRadius: 6,
            padding: '8px 12px',
            color: '#0f172a',
            fontSize: 12,
            minWidth: 200,
            maxWidth: 260,
            boxShadow: '0 8px 24px rgba(15, 23, 42, 0.14)',
            zIndex: 10,
          }}
        >
          {hover.meta.kind === 'device' && hover.meta.device && (
            <div>
              <div style={{ fontWeight: 600, marginBottom: 4 }}>{hover.meta.device.name}</div>
              <div style={{ color: '#475569' }}>IP: {hover.meta.device.mgmtIp || '-'}</div>
              <div style={{ color: '#475569' }}>
                U 位: U{hover.meta.device.rackUStart}
                {(hover.meta.device.rackUHeight || 1) > 1
                  ? `-U${(hover.meta.device.rackUStart || 1) + (hover.meta.device.rackUHeight || 1) - 1}`
                  : ''}{' '}
                ({hover.meta.device.rackUHeight || 1}U · {hover.meta.device.rackSide === 'rear' ? '后置' : '前置'})
              </div>
              <div style={{ color: '#475569' }}>
                型号: {hover.meta.device.vendor || ''} {hover.meta.device.model || hover.meta.device.family}
              </div>
              <div style={{ marginTop: 4 }}>
                <Tag color={hover.meta.device.status === 'online' ? 'green' : 'red'}>
                  {hover.meta.device.status}
                </Tag>
                <span style={{ color: '#475569' }}>接口 {hover.meta.device.interfaceCount}</span>
              </div>
            </div>
          )}
          {hover.meta.kind === 'endpoint' && hover.meta.endpoint && (
            <div>
              <div style={{ fontWeight: 600, marginBottom: 4, color: '#7e22ce' }}>
                {hover.meta.endpoint.name || hover.meta.endpoint.ip || hover.meta.endpoint.mac}
              </div>
              <div style={{ color: '#475569' }}>IP: {hover.meta.endpoint.ip || '-'}</div>
              <div style={{ color: '#475569' }}>MAC: {hover.meta.endpoint.mac}</div>
              <div style={{ color: '#475569' }}>
                U 位: U{hover.meta.endpoint.rackUStart} ({hover.meta.endpoint.rackUHeight || 1}U)
              </div>
              <div style={{ color: '#475569' }}>
                接入: {hover.meta.endpoint.deviceName || '-'} / {hover.meta.endpoint.ifName || '-'}
              </div>
            </div>
          )}
          {hover.meta.kind === 'slot' && hover.meta.rack && (
            <div>
              <div style={{ fontWeight: 600, marginBottom: 4, color: '#0284c7' }}>
                空闲槽位 U{hover.meta.uStart}
              </div>
              <div style={{ color: '#475569' }}>机柜: {hover.meta.rack.name}</div>
              <div style={{ color: '#475569' }}>
                向上连续可用: <strong>{hover.meta.maxAvailableU || 1}U</strong>
              </div>
              <div style={{ marginTop: 4, color: '#0284c7', fontSize: 11 }}>
                点击此槽位直接选择设备上架
              </div>
            </div>
          )}
          {hover.meta.kind === 'rack' && hover.meta.rack && (
            <div>
              <div style={{ fontWeight: 600, marginBottom: 4 }}>
                {hover.meta.rack.code ? `${hover.meta.rack.code} · ` : ''}
                {hover.meta.rack.name}
              </div>
              <div style={{ color: '#475569' }}>所属机房: {hover.meta.rack.siteName || '未分配'}</div>
              <div style={{ color: '#475569' }}>
                U 位占用: {hover.meta.rack.usedU} / {hover.meta.rack.uHeight}U (剩余 {hover.meta.rack.freeU}U)
              </div>
              <div style={{ color: '#475569' }}>
                设备: {hover.meta.rack.onlineDeviceCount}/{hover.meta.rack.deviceCount} 在线
              </div>
            </div>
          )}
          {hover.meta.kind === 'link' && hover.meta.link && (
            <div>
              <div style={{ fontWeight: 600, marginBottom: 4 }}>
                {hover.meta.mediaInfo?.label || '物理链路'} ({hover.meta.link.status})
              </div>
              <div style={{ color: '#0284c7' }}>
                {hover.meta.link.aDeviceName} ({hover.meta.link.aIfName})
              </div>
              <div style={{ color: '#64748b', textAlign: 'center' }}>↕</div>
              <div style={{ color: '#0284c7' }}>
                {hover.meta.link.bDeviceName} ({hover.meta.link.bIfName})
              </div>
            </div>
          )}
        </div>
      )}

      {/* 左下角图例与交互提示 */}
      <div
        style={{
          position: 'absolute',
          left: 12,
          bottom: 12,
          background: 'rgba(255, 255, 255, 0.92)',
          border: '1px solid #cbd5e1',
          borderRadius: 6,
          padding: '6px 10px',
          color: '#334155',
          fontSize: 11,
          display: 'flex',
          flexWrap: 'wrap',
          gap: 10,
          alignItems: 'center',
          pointerEvents: 'none',
          boxShadow: '0 2px 8px rgba(15, 23, 42, 0.08)',
        }}
      >
        <span>
          <i style={{ display: 'inline-block', width: 10, height: 3, borderRadius: 2, background: '#06b6d4', marginRight: 4, verticalAlign: 'middle' }} />
          10G/SFP+ 光纤
        </span>
        <span>
          <i style={{ display: 'inline-block', width: 10, height: 3, borderRadius: 2, background: '#eab308', marginRight: 4, verticalAlign: 'middle' }} />
          40G/100G 光纤
        </span>
        <span>
          <i style={{ display: 'inline-block', width: 10, height: 3, borderRadius: 2, background: '#2563eb', marginRight: 4, verticalAlign: 'middle' }} />
          GE 电口网线
        </span>
        <span>
          <i style={{ display: 'inline-block', width: 10, height: 3, borderRadius: 2, background: '#16a34a', marginRight: 4, verticalAlign: 'middle' }} />
          服务器接入网线
        </span>
        <span>
          <i style={{ display: 'inline-block', width: 10, height: 3, borderRadius: 2, background: '#ef4444', marginRight: 4, verticalAlign: 'middle' }} />
          中断
        </span>
        <span style={{ color: '#64748b' }}>点击空U位上架 · 滚轮缩放</span>
      </div>
    </div>
  );
};

export default Rack3DViewer;
