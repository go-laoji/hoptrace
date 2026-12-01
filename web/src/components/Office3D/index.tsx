import { RotateLeftOutlined, RotateRightOutlined } from '@ant-design/icons';
import { Button, Segmented, Space, Tag } from 'antd';
import React, { useEffect, useRef, useState } from 'react';
import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import type { Endpoint, OfficeScene, OfficeSeat, OfficeZone } from '@/services/hoptrace';
import type { CameraPreset } from '@/components/Rack3D';
import { buildOfficeSceneGraph, type BuiltOfficeScene, type OfficePickMeta, type ZoneGroupHandle } from './sceneBuilder';

export interface Office3DViewerProps {
  sceneData: OfficeScene;
  height?: number | string;
  selectedZoneId?: string | null;
  selectedSeatKey?: string | null;
  showLinks?: boolean;
  showLabels?: boolean;
  cameraPreset?: CameraPreset;
  presetVersion?: number;
  onSelectZone?: (zone: OfficeZone | null) => void;
  onSelectSeat?: (zone: OfficeZone, row: number, col: number, seat?: OfficeSeat, endpoint?: Endpoint) => void;
  onZoneTransform?: (zone: OfficeZone, posX: number, posZ: number, rotationDeg: number) => void;
}

interface HoverState {
  x: number;
  y: number;
  meta: OfficePickMeta;
}

export const Office3DViewer: React.FC<Office3DViewerProps> = ({
  sceneData,
  height = '100%',
  selectedZoneId,
  selectedSeatKey,
  showLinks = true,
  showLabels = true,
  cameraPreset = 'iso',
  presetVersion = 0,
  onSelectZone,
  onSelectSeat,
  onZoneTransform,
}) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [hover, setHover] = useState<HoverState | null>(null);
  const [dragMode, setDragMode] = useState<'rotate' | 'pan' | 'layout'>('rotate');
  const [spacePressed, setSpacePressed] = useState(false);
  const [rotatingHint, setRotatingHint] = useState<{ x: number; y: number; deg: number } | null>(null);

  const sceneRef = useRef<THREE.Scene | null>(null);
  const controlsRef = useRef<OrbitControls | null>(null);
  const builtRef = useRef<BuiltOfficeScene | null>(null);
  const targetCamRef = useRef<THREE.Vector3 | null>(null);
  const targetLookRef = useRef<THREE.Vector3 | null>(null);
  const requestRenderRef = useRef<() => void>(() => {});
  const dragModeRef = useRef<'rotate' | 'pan' | 'layout'>('rotate');
  dragModeRef.current = dragMode;

  const callbacksRef = useRef({ onSelectZone, onSelectSeat, onZoneTransform });
  callbacksRef.current = { onSelectZone, onSelectSeat, onZoneTransform };

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const scene = new THREE.Scene();
    scene.background = new THREE.Color('#f1f5f9');
    scene.fog = new THREE.Fog('#f1f5f9', 30, 72);
    sceneRef.current = scene;

    const width = Math.max(1, el.clientWidth);
    const h = Math.max(1, el.clientHeight);
    const camera = new THREE.PerspectiveCamera(42, width / h, 0.1, 160);
    camera.position.set(7, 7.5, 9);

    const renderer = new THREE.WebGLRenderer({ antialias: true, powerPreference: 'high-performance' });
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 1.5));
    renderer.setSize(width, h);
    renderer.shadowMap.enabled = false;
    renderer.toneMapping = THREE.ACESFilmicToneMapping;
    renderer.toneMappingExposure = 1.1;
    el.appendChild(renderer.domElement);

    const controls = new OrbitControls(camera, renderer.domElement);
    controls.enableDamping = true;
    controls.dampingFactor = 0.08;
    controls.enablePan = true;
    controls.screenSpacePanning = true;
    controls.zoomToCursor = true;
    controls.rotateSpeed = 0.85;
    controls.maxPolarAngle = Math.PI * 0.48;
    controls.minDistance = 1.2;
    controls.maxDistance = 48;
    controls.target.set(0, 0.6, 0);
    controlsRef.current = controls;

    scene.add(new THREE.AmbientLight('#ffffff', 1.25));
    scene.add(new THREE.HemisphereLight('#ffffff', '#cbd5e1', 0.9));
    const key = new THREE.DirectionalLight('#ffffff', 1.15);
    key.position.set(10, 16, 12);
    scene.add(key);

    const floorGeo = new THREE.PlaneGeometry(80, 80);
    const floorMat = new THREE.MeshStandardMaterial({ color: '#e2e8f0', roughness: 0.92 });
    const floor = new THREE.Mesh(floorGeo, floorMat);
    floor.rotation.x = -Math.PI / 2;
    scene.add(floor);

    const grid = new THREE.GridHelper(60, 60, '#94a3b8', '#cbd5e1');
    grid.position.y = 0.002;
    scene.add(grid);

    let rafId = 0;
    let inLoop = false;
    let needsRender = true;
    let isOrbiting = false;
    let dampingGraceUntil = 0;
    const pressedKeys = new Set<string>();
    const moveFwd = new THREE.Vector3();
    const moveRight = new THREE.Vector3();
    const moveUp = new THREE.Vector3();
    const moveDelta = new THREE.Vector3();

    const applyMouseMode = (panActive: boolean) => {
      controls.mouseButtons = panActive
        ? { LEFT: THREE.MOUSE.PAN, MIDDLE: THREE.MOUSE.DOLLY, RIGHT: THREE.MOUSE.ROTATE }
        : { LEFT: THREE.MOUSE.ROTATE, MIDDLE: THREE.MOUSE.DOLLY, RIGHT: THREE.MOUSE.PAN };
    };
    applyMouseMode(dragModeRef.current === 'pan');

    const schedule = () => {
      if (!rafId && !document.hidden) rafId = requestAnimationFrame(renderLoop);
    };

    const renderLoop = () => {
      rafId = 0;
      if (document.hidden) return;
      inLoop = true;
      let keepRunning = false;

      if (pressedKeys.size > 0) {
        targetCamRef.current = null;
        targetLookRef.current = null;
        const dist = camera.position.distanceTo(controls.target);
        const step = Math.max(0.05, dist * 0.018);
        moveFwd.subVectors(controls.target, camera.position).normalize();
        moveRight.crossVectors(moveFwd, camera.up).normalize();
        moveUp.crossVectors(moveRight, moveFwd).normalize();
        moveDelta.set(0, 0, 0);

        if (pressedKeys.has('KeyA') || pressedKeys.has('ArrowLeft')) moveDelta.addScaledVector(moveRight, -step);
        if (pressedKeys.has('KeyD') || pressedKeys.has('ArrowRight')) moveDelta.addScaledVector(moveRight, step);
        if (pressedKeys.has('ArrowUp') || pressedKeys.has('KeyE')) moveDelta.addScaledVector(moveUp, step);
        if (pressedKeys.has('ArrowDown') || pressedKeys.has('KeyQ')) moveDelta.addScaledVector(moveUp, -step);
        if (pressedKeys.has('KeyW') || pressedKeys.has('Equal')) {
          if (dist > controls.minDistance + step) camera.position.addScaledVector(moveFwd, step * 1.4);
        }
        if (pressedKeys.has('KeyS') || pressedKeys.has('Minus')) {
          if (dist < controls.maxDistance - step) camera.position.addScaledVector(moveFwd, -step * 1.4);
        }
        if (moveDelta.lengthSq() > 0) {
          camera.position.add(moveDelta);
          controls.target.add(moveDelta);
          if (controls.target.y < 0.05) {
            const fix = 0.05 - controls.target.y;
            controls.target.y += fix;
            camera.position.y += fix;
          }
        }
        needsRender = true;
        keepRunning = true;
      }

      if (targetCamRef.current && targetLookRef.current) {
        camera.position.lerp(targetCamRef.current, 0.14);
        controls.target.lerp(targetLookRef.current, 0.14);
        needsRender = true;
        if (
          camera.position.distanceTo(targetCamRef.current) < 0.03 &&
          controls.target.distanceTo(targetLookRef.current) < 0.03
        ) {
          camera.position.copy(targetCamRef.current);
          controls.target.copy(targetLookRef.current);
          targetCamRef.current = null;
          targetLookRef.current = null;
        } else {
          keepRunning = true;
        }
      }

      const changed = controls.update();
      if (isOrbiting || changed || performance.now() < dampingGraceUntil) {
        needsRender = true;
        keepRunning = true;
      }
      if (needsRender) {
        needsRender = false;
        renderer.render(scene, camera);
      }
      inLoop = false;
      if (keepRunning) schedule();
    };

    const requestRender = () => {
      needsRender = true;
      if (!inLoop) schedule();
    };
    requestRenderRef.current = requestRender;

    controls.addEventListener('start', () => {
      isOrbiting = true;
      requestRender();
    });
    controls.addEventListener('end', () => {
      isOrbiting = false;
      dampingGraceUntil = performance.now() + 450;
      requestRender();
    });
    controls.addEventListener('change', requestRender);

    const onWheel = () => {
      dampingGraceUntil = performance.now() + 450;
      requestRender();
    };
    renderer.domElement.addEventListener('wheel', onWheel, { passive: true });

    const navKeys = new Set([
      'KeyW', 'KeyA', 'KeyS', 'KeyD', 'KeyQ', 'KeyE',
      'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Equal', 'Minus',
    ]);
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.target instanceof HTMLElement && ['INPUT', 'TEXTAREA', 'SELECT'].includes(e.target.tagName)) return;
      if (e.code === 'Space') {
        e.preventDefault();
        setSpacePressed(true);
        applyMouseMode(true);
        return;
      }
      if (navKeys.has(e.code)) {
        if (e.code.startsWith('Arrow')) e.preventDefault();
        pressedKeys.add(e.code);
        requestRender();
      }
    };
    const onKeyUp = (e: KeyboardEvent) => {
      if (e.code === 'Space') {
        setSpacePressed(false);
        applyMouseMode(dragModeRef.current === 'pan');
        return;
      }
      pressedKeys.delete(e.code);
    };
    const onBlur = () => {
      pressedKeys.clear();
      setSpacePressed(false);
      applyMouseMode(dragModeRef.current === 'pan');
    };
    window.addEventListener('keydown', onKeyDown);
    window.addEventListener('keyup', onKeyUp);
    window.addEventListener('blur', onBlur);

    const raycaster = new THREE.Raycaster();
    const pointer = new THREE.Vector2();
    const groundPlane = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0);
    const hitFloorPoint = new THREE.Vector3();
    let downPos = { x: 0, y: 0 };
    let isDown = false;
    let hasHover = false;
    let moveRaf = 0;
    let lastEvt: PointerEvent | null = null;
    let draggingZone: {
      handle: ZoneGroupHandle;
      offsetX: number;
      offsetZ: number;
      moved: boolean;
    } | null = null;
    let rotatingZone: {
      handle: ZoneGroupHandle;
      currentDeg: number;
      changed: boolean;
    } | null = null;

    const getFloorHit = (clientX: number, clientY: number): THREE.Vector3 | null => {
      const rect = renderer.domElement.getBoundingClientRect();
      pointer.x = ((clientX - rect.left) / rect.width) * 2 - 1;
      pointer.y = -((clientY - rect.top) / rect.height) * 2 + 1;
      raycaster.setFromCamera(pointer, camera);
      return raycaster.ray.intersectPlane(groundPlane, hitFloorPoint) ? hitFloorPoint.clone() : null;
    };

    const pickMeta = (clientX: number, clientY: number): OfficePickMeta | null => {
      const built = builtRef.current;
      if (!built || built.pickables.length === 0) return null;
      const rect = renderer.domElement.getBoundingClientRect();
      pointer.x = ((clientX - rect.left) / rect.width) * 2 - 1;
      pointer.y = -((clientY - rect.top) / rect.height) * 2 + 1;
      raycaster.setFromCamera(pointer, camera);
      const hits = raycaster.intersectObjects(built.pickables, false);
      if (hits.length === 0) return null;
      const best =
        hits.find((hit) => hit.object.userData?.kind === 'rotateHandle') ||
        hits.find((hit) => hit.object.userData?.kind === 'seat') ||
        hits.find((hit) => hit.object.userData?.kind === 'cable') ||
        hits.find((hit) => hit.object.userData?.kind === 'zone') ||
        hits[0];
      return (best.object.userData as OfficePickMeta) || null;
    };

    const handleMove = () => {
      moveRaf = 0;
      const e = lastEvt;
      if (!e || isDown) return;
      const rect = el.getBoundingClientRect();
      const meta = pickMeta(e.clientX, e.clientY);
      if (meta) {
        renderer.domElement.style.cursor =
          meta.kind === 'rotateHandle'
            ? 'grab'
            : dragModeRef.current === 'layout' && meta.zone
              ? 'move'
              : 'pointer';
        hasHover = true;
        setHover({ x: e.clientX - rect.left, y: e.clientY - rect.top, meta });
      } else {
        renderer.domElement.style.cursor = 'grab';
        if (hasHover) {
          hasHover = false;
          setHover(null);
        }
      }
    };

    const onPointerMove = (e: PointerEvent) => {
      if (rotatingZone) {
        const pt = getFloorHit(e.clientX, e.clientY);
        if (pt) {
          const cx = rotatingZone.handle.group.position.x;
          const cz = rotatingZone.handle.group.position.z;
          // 旋转柄位于局部 +Z，计算鼠标相对中心的新朝向角（顺时针角度 0..359）
          const rad = Math.atan2(pt.x - cx, pt.z - cz);
          let deg = ((-rad * 180) / Math.PI + 360) % 360;
          deg = e.shiftKey ? Math.round(deg / 15) * 15 % 360 : Math.round(deg) % 360;
          rotatingZone.handle.group.rotation.y = (-deg * Math.PI) / 180;
          rotatingZone.currentDeg = deg;
          rotatingZone.changed = true;
          const rect = el.getBoundingClientRect();
          setRotatingHint({ x: e.clientX - rect.left, y: e.clientY - rect.top, deg });
          requestRender();
        }
        return;
      }
      if (draggingZone) {
        const pt = getFloorHit(e.clientX, e.clientY);
        if (pt) {
          // 0.25 米网格吸附，拖拽对齐更整齐
          const nx = Math.round((pt.x + draggingZone.offsetX) * 4) / 4;
          const nz = Math.round((pt.z + draggingZone.offsetZ) * 4) / 4;
          draggingZone.handle.group.position.set(nx, 0, nz);
          draggingZone.moved = true;
          requestRender();
        }
        return;
      }
      if (isDown) return;
      lastEvt = e;
      if (!moveRaf) moveRaf = requestAnimationFrame(handleMove);
    };
    const onPointerDown = (e: PointerEvent) => {
      isDown = true;
      downPos = { x: e.clientX, y: e.clientY };
      targetCamRef.current = null;
      targetLookRef.current = null;
      if (hasHover) {
        hasHover = false;
        setHover(null);
      }

      if (e.button === 0) {
        const meta = pickMeta(e.clientX, e.clientY);
        // 任何模式下按住选中区域的蓝色旋转手柄，均可自由拖动任意角度旋转
        if (meta?.kind === 'rotateHandle' && meta.zone) {
          const handle = builtRef.current?.zoneGroups.get(meta.zone.id);
          if (handle) {
            rotatingZone = {
              handle,
              currentDeg: Math.round(meta.zone.rotationDeg || 0),
              changed: false,
            };
            controls.enabled = false;
            renderer.domElement.style.cursor = 'grabbing';
            const rect = el.getBoundingClientRect();
            setRotatingHint({
              x: e.clientX - rect.left,
              y: e.clientY - rect.top,
              deg: rotatingZone.currentDeg,
            });
            return;
          }
        }

        // 布局调整模式下：左键按住任意区域/房间即可直接在地面拖动位置
        if (dragModeRef.current === 'layout' && meta?.zone) {
          const handle = builtRef.current?.zoneGroups.get(meta.zone.id);
          if (handle) {
            const pt = getFloorHit(e.clientX, e.clientY);
            if (pt) {
              draggingZone = {
                handle,
                offsetX: handle.group.position.x - pt.x,
                offsetZ: handle.group.position.z - pt.z,
                moved: false,
              };
              controls.enabled = false;
              renderer.domElement.style.cursor = 'grabbing';
              callbacksRef.current.onSelectZone?.(meta.zone);
            }
          }
        }
      }
    };
    const onPointerUp = (e: PointerEvent) => {
      isDown = false;
      if (rotatingZone) {
        const { handle, currentDeg, changed } = rotatingZone;
        rotatingZone = null;
        controls.enabled = true;
        setRotatingHint(null);
        renderer.domElement.style.cursor = 'grab';
        if (changed) {
          const persistedX = Math.round((handle.group.position.x + handle.offX) * 4) / 4;
          const persistedZ = Math.round((handle.group.position.z + handle.offZ) * 4) / 4;
          callbacksRef.current.onZoneTransform?.(handle.zone, persistedX, persistedZ, currentDeg);
        }
        return;
      }
      if (draggingZone) {
        const { handle, moved } = draggingZone;
        draggingZone = null;
        controls.enabled = true;
        renderer.domElement.style.cursor = 'move';
        if (moved) {
          const persistedX = Math.round((handle.group.position.x + handle.offX) * 4) / 4;
          const persistedZ = Math.round((handle.group.position.z + handle.offZ) * 4) / 4;
          callbacksRef.current.onZoneTransform?.(
            handle.zone,
            persistedX,
            persistedZ,
            handle.zone.rotationDeg || 0,
          );
          return;
        }
      }
      if (Math.hypot(e.clientX - downPos.x, e.clientY - downPos.y) > 5) return;
      const meta = pickMeta(e.clientX, e.clientY);
      if (!meta) return;
      if (meta.kind === 'seat' && meta.zone && meta.row && meta.col) {
        callbacksRef.current.onSelectZone?.(meta.zone);
        if (dragModeRef.current !== 'layout') {
          callbacksRef.current.onSelectSeat?.(meta.zone, meta.row, meta.col, meta.seat, meta.endpoint);
        }
      } else if (meta.kind === 'zone' && meta.zone) {
        callbacksRef.current.onSelectZone?.(meta.zone);
      }
    };
    const onPointerLeave = () => {
      isDown = false;
      if (rotatingZone) {
        rotatingZone = null;
        controls.enabled = true;
        setRotatingHint(null);
      }
      if (draggingZone) {
        draggingZone = null;
        controls.enabled = true;
      }
      if (hasHover) {
        hasHover = false;
        setHover(null);
      }
    };

    renderer.domElement.addEventListener('pointermove', onPointerMove);
    renderer.domElement.addEventListener('pointerdown', onPointerDown);
    renderer.domElement.addEventListener('pointerup', onPointerUp);
    renderer.domElement.addEventListener('pointerleave', onPointerLeave);

    const ro = new ResizeObserver(() => {
      const w = Math.max(1, el.clientWidth);
      const nh = Math.max(1, el.clientHeight);
      camera.aspect = w / nh;
      camera.updateProjectionMatrix();
      renderer.setSize(w, nh);
      requestRender();
    });
    ro.observe(el);
    requestRender();

    return () => {
      if (rafId) cancelAnimationFrame(rafId);
      if (moveRaf) cancelAnimationFrame(moveRaf);
      ro.disconnect();
      window.removeEventListener('keydown', onKeyDown);
      window.removeEventListener('keyup', onKeyUp);
      window.removeEventListener('blur', onBlur);
      renderer.domElement.removeEventListener('wheel', onWheel);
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
      if (renderer.domElement.parentNode === el) el.removeChild(renderer.domElement);
    };
  }, []);

  useEffect(() => {
    const controls = controlsRef.current;
    if (!controls) return;
    const panActive = dragMode === 'pan' || spacePressed;
    controls.mouseButtons = panActive
      ? { LEFT: THREE.MOUSE.PAN, MIDDLE: THREE.MOUSE.DOLLY, RIGHT: THREE.MOUSE.ROTATE }
      : { LEFT: THREE.MOUSE.ROTATE, MIDDLE: THREE.MOUSE.DOLLY, RIGHT: THREE.MOUSE.PAN };
  }, [dragMode, spacePressed]);

  // 仅在 sceneData 变化时重建 3D 场景图，选中与显隐改为就地更新
  useEffect(() => {
    const scene = sceneRef.current;
    if (!scene) return;
    if (builtRef.current) {
      scene.remove(builtRef.current.root);
      builtRef.current.dispose();
      builtRef.current = null;
    }
    const built = buildOfficeSceneGraph(sceneData, {
      selectedZoneId,
      selectedSeatKey,
      showLinks,
      showLabels,
    });
    scene.add(built.root);
    builtRef.current = built;
    requestRenderRef.current();
  }, [sceneData]);

  useEffect(() => {
    if (!builtRef.current) return;
    builtRef.current.applySelection({
      selectedZoneId,
      selectedSeatKey,
      showLinks,
      showLabels,
    });
    requestRenderRef.current();
  }, [selectedZoneId, selectedSeatKey, showLinks, showLabels]);

  useEffect(() => {
    const built = builtRef.current;
    if (!built) return;
    const center = (selectedZoneId && built.zoneCenters.get(selectedZoneId)) || built.boundsCenter;
    const dist = selectedZoneId ? 6.5 : Math.max(7.5, built.boundsRadius * 1.9);
    const next = new THREE.Vector3();
    switch (cameraPreset) {
      case 'front':
        next.set(center.x, center.y + dist * 0.35, center.z + dist);
        break;
      case 'rear':
        next.set(center.x, center.y + dist * 0.35, center.z - dist);
        break;
      case 'top':
        next.set(center.x, center.y + dist * 1.35, center.z + 0.4);
        break;
      default:
        next.set(center.x + dist * 0.65, center.y + dist * 0.72, center.z + dist * 0.78);
        break;
    }
    targetCamRef.current = next;
    targetLookRef.current = center.clone();
    requestRenderRef.current();
  }, [cameraPreset, presetVersion, selectedZoneId, sceneData.zones.length]);

  return (
    <div
      ref={containerRef}
      style={{
        position: 'relative',
        width: '100%',
        height,
        overflow: 'hidden',
        background: '#f1f5f9',
      }}
    >
      <div
        style={{
          position: 'absolute',
          right: 12,
          top: 12,
          zIndex: 8,
          background: 'rgba(255, 255, 255, 0.94)',
          border: '1px solid #cbd5e1',
          borderRadius: 6,
          padding: 4,
          boxShadow: '0 2px 8px rgba(15, 23, 42, 0.08)',
          display: 'flex',
          alignItems: 'center',
          gap: 6,
        }}
      >
        <Segmented
          size="small"
          value={spacePressed ? 'pan' : dragMode}
          onChange={(v) => setDragMode(v as 'rotate' | 'pan' | 'layout')}
          options={[
            { label: '左键旋转', value: 'rotate' },
            { label: '左键平移', value: 'pan' },
            { label: '拖动区域布局', value: 'layout' },
          ]}
        />
        {selectedZoneId && (() => {
          const selZone = (sceneData.zones || []).find((z) => z.id === selectedZoneId);
          if (!selZone) return null;
          const rotateBy = (delta: number) => {
            const nextDeg = (((selZone.rotationDeg || 0) + delta) % 360 + 360) % 360;
            onZoneTransform?.(selZone, selZone.posX || 0, selZone.posZ || 0, nextDeg);
          };
          return (
            <Space size={4}>
              <Tag color="blue" style={{ marginRight: 0 }}>
                {Math.round(selZone.rotationDeg || 0)}°
              </Tag>
              <Button
                size="small"
                icon={<RotateLeftOutlined />}
                title="逆时针旋转 90°"
                onClick={() => rotateBy(-90)}
              />
              <Button
                size="small"
                icon={<RotateRightOutlined />}
                title="顺时针旋转 90°"
                onClick={() => rotateBy(90)}
              />
            </Space>
          );
        })()}
      </div>

      {/* 拖动旋转手柄时的实时角度指示浮窗 */}
      {rotatingHint && (
        <div
          style={{
            position: 'absolute',
            left: Math.min(rotatingHint.x + 14, (containerRef.current?.clientWidth || 600) - 210),
            top: Math.max(12, rotatingHint.y - 16),
            pointerEvents: 'none',
            background: '#0284c7',
            color: '#ffffff',
            borderRadius: 6,
            padding: '5px 10px',
            fontSize: 12,
            fontWeight: 600,
            boxShadow: '0 6px 18px rgba(2, 132, 199, 0.35)',
            zIndex: 12,
          }}
        >
          旋转角度: {rotatingHint.deg}°（按住 Shift 15° 吸附）
        </div>
      )}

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
          {hover.meta.kind === 'rotateHandle' && hover.meta.zone && (
            <div>
              <div style={{ fontWeight: 600, color: '#0284c7', marginBottom: 2 }}>
                旋转手柄 · {hover.meta.zone.name}
              </div>
              <div style={{ color: '#475569' }}>
                按住左键任意角度旋转（按住 Shift 15° 吸附）
              </div>
            </div>
          )}
          {hover.meta.kind === 'seat' && hover.meta.zone && (
            <div>
              <div style={{ fontWeight: 600, marginBottom: 4 }}>
                {hover.meta.seat?.label || `${hover.meta.zone.code || hover.meta.zone.name} 第${hover.meta.row}排${hover.meta.col}列`}
              </div>
              {hover.meta.endpoint ? (
                <>
                  <div style={{ color: '#0284c7', fontWeight: 500 }}>
                    {hover.meta.endpoint.name || hover.meta.endpoint.ip || hover.meta.endpoint.mac}
                  </div>
                  <div style={{ color: '#475569' }}>IP: {hover.meta.endpoint.ip || '-'}</div>
                  <div style={{ color: '#475569' }}>
                    接入: {hover.meta.endpoint.deviceName || '-'} / {hover.meta.endpoint.ifName || '-'}
                  </div>
                  <div style={{ marginTop: 4 }}>
                    <Tag color={hover.meta.endpoint.status === 'online' ? 'green' : 'red'}>
                      {hover.meta.endpoint.status}
                    </Tag>
                  </div>
                </>
              ) : (
                <div style={{ color: '#0284c7' }}>空闲工位 · 点击直接绑定办公终端</div>
              )}
            </div>
          )}
          {hover.meta.kind === 'zone' && hover.meta.zone && (
            <div>
              <div style={{ fontWeight: 600, marginBottom: 4 }}>{hover.meta.zone.name}</div>
              <div style={{ color: '#475569' }}>
                类型: {hover.meta.zone.kind === 'room' ? '独立小房间' : hover.meta.zone.kind === 'closet' ? '弱电间' : '开放工位区'}
              </div>
              {hover.meta.zone.kind !== 'closet' && (
                <div style={{ color: '#475569' }}>
                  工位: {hover.meta.zone.rows} 排 × {hover.meta.zone.cols} 列（已绑 {hover.meta.zone.assignedCount}/{hover.meta.zone.seatCount}）
                </div>
              )}
            </div>
          )}
          {hover.meta.kind === 'cable' && hover.meta.cable && (
            <div>
              <div style={{ fontWeight: 600, marginBottom: 4 }}>
                {hover.meta.cable.isWireless ? '无线接入' : '办公区模拟布线'}
              </div>
              <div style={{ color: '#0284c7' }}>
                {hover.meta.cable.seatLabel} · {hover.meta.cable.endpointName}
              </div>
              <div style={{ color: '#64748b', textAlign: 'center' }}>↕</div>
              <div style={{ color: '#0f172a' }}>
                {hover.meta.cable.deviceName} ({hover.meta.cable.ifName})
              </div>
            </div>
          )}
        </div>
      )}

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
        }}
      >
        <span>
          <i style={{ display: 'inline-block', width: 10, height: 3, borderRadius: 2, background: '#16a34a', marginRight: 4, verticalAlign: 'middle' }} />
          有线工位布线
        </span>
        <span>
          <i style={{ display: 'inline-block', width: 10, height: 3, borderRadius: 2, background: '#06b6d4', marginRight: 4, verticalAlign: 'middle' }} />
          无线接入
        </span>
        <span>
          <i style={{ display: 'inline-block', width: 10, height: 3, borderRadius: 2, background: '#ef4444', marginRight: 4, verticalAlign: 'middle' }} />
          离线终端
        </span>
        <span style={{ color: '#64748b' }}>
          点击任意工位绑定终端 · Space+左键平移 · 方向键/WASD移动
        </span>
      </div>
    </div>
  );
};

export default Office3DViewer;
