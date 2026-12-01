import { Segmented, Tag } from 'antd';
import React, { useEffect, useRef, useState } from 'react';
import * as THREE from 'three';
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js';
import type { Device, Endpoint, Rack, RackLink, RackScene } from '@/services/hoptrace';
import {
  buildRackSceneGraph,
  type BuiltSceneResult,
  type PickMeta,
  RACK_BASE_HEIGHT,
  U_HEIGHT,
} from './sceneBuilder';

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
  const [dragMode, setDragMode] = useState<'rotate' | 'pan'>('rotate');
  const [spacePressed, setSpacePressed] = useState(false);

  const rendererRef = useRef<THREE.WebGLRenderer | null>(null);
  const sceneRef = useRef<THREE.Scene | null>(null);
  const cameraRef = useRef<THREE.PerspectiveCamera | null>(null);
  const controlsRef = useRef<OrbitControls | null>(null);
  const builtRef = useRef<BuiltSceneResult | null>(null);
  const targetCameraPosRef = useRef<THREE.Vector3 | null>(null);
  const targetLookAtRef = useRef<THREE.Vector3 | null>(null);
  const requestRenderRef = useRef<() => void>(() => {});
  const dragModeRef = useRef<'rotate' | 'pan'>('rotate');
  dragModeRef.current = dragMode;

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
    // 限制 DPR 上限为 1.5，兼顾 Retina 清晰度与 GPU 填充率
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 1.5));
    renderer.setSize(width, h);
    renderer.shadowMap.enabled = false;
    renderer.toneMapping = THREE.ACESFilmicToneMapping;
    renderer.toneMappingExposure = 1.15;
    el.appendChild(renderer.domElement);
    rendererRef.current = renderer;

    const controls = new OrbitControls(camera, renderer.domElement);
    controls.enableDamping = true;
    controls.dampingFactor = 0.08;
    controls.enablePan = true;
    controls.screenSpacePanning = true;
    controls.zoomToCursor = true;
    controls.rotateSpeed = 0.85;
    controls.panSpeed = 1.0;
    controls.zoomSpeed = 0.95;
    controls.maxPolarAngle = Math.PI * 0.49;
    controls.minDistance = 0.55;
    controls.maxDistance = 28;
    controls.target.set(0, 1.0, 0);
    controlsRef.current = controls;

    // 灯光系统（无阴影贴图开销，使用柔和三点布光保持金属质感）
    const ambient = new THREE.AmbientLight('#ffffff', 1.2);
    scene.add(ambient);

    const hemi = new THREE.HemisphereLight('#ffffff', '#cbd5e1', 0.95);
    scene.add(hemi);

    const keyLight = new THREE.DirectionalLight('#ffffff', 1.25);
    keyLight.position.set(5, 8, 7);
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
    scene.add(floor);

    const grid = new THREE.GridHelper(32, 32, '#94a3b8', '#cbd5e1');
    grid.position.y = 0.002;
    scene.add(grid);

    // 全局复用的单个空槽位悬停高亮框（替代 42*N 个独立槽位 Mesh）
    const slotHighlightGeo = new THREE.PlaneGeometry(1, U_HEIGHT - 0.004);
    const slotHighlightMat = new THREE.MeshBasicMaterial({
      color: '#0284c7',
      transparent: true,
      opacity: 0.42,
      side: THREE.DoubleSide,
      depthWrite: false,
    });
    const slotHighlightMesh = new THREE.Mesh(slotHighlightGeo, slotHighlightMat);
    slotHighlightMesh.visible = false;
    scene.add(slotHighlightMesh);

    // 按需渲染调度器：单路 rAF 防重入，拖拽/滚轮/阻尼/键盘/聚焦全程 60fps，静止时 0 帧零开销
    let rafId = 0;
    let inRenderLoop = false;
    let needsRender = true;
    let isOrbiting = false;
    let dampingGraceUntil = 0;
    const pressedKeys = new Set<string>();
    const moveRight = new THREE.Vector3();
    const moveUp = new THREE.Vector3();
    const moveForward = new THREE.Vector3();
    const moveDelta = new THREE.Vector3();
    const clock = new THREE.Clock();

    const applyControlsMouseMode = (panActive: boolean) => {
      controls.mouseButtons = panActive
        ? {
            LEFT: THREE.MOUSE.PAN,
            MIDDLE: THREE.MOUSE.DOLLY,
            RIGHT: THREE.MOUSE.ROTATE,
          }
        : {
            LEFT: THREE.MOUSE.ROTATE,
            MIDDLE: THREE.MOUSE.DOLLY,
            RIGHT: THREE.MOUSE.PAN,
          };
    };
    applyControlsMouseMode(dragModeRef.current === 'pan');

    const scheduleNextFrame = () => {
      if (!rafId && !document.hidden) {
        rafId = requestAnimationFrame(renderLoop);
      }
    };

    const renderLoop = () => {
      rafId = 0;
      if (document.hidden) return;
      inRenderLoop = true;

      let keepRunning = false;
      const built = builtRef.current;

      // 告警机柜呼吸灯（仅存在告警机柜时运行）
      if (built && built.pulsingMaterials.length > 0) {
        const t = clock.getElapsedTime();
        const intensity = 0.6 + Math.sin(t * 4) * 0.45;
        for (const mat of built.pulsingMaterials) {
          mat.emissiveIntensity = intensity;
        }
        needsRender = true;
        keepRunning = true;
      }

      // 键盘平滑平移 / 升降 / 缩放（同时移动相机与焦点，方便放大后自由浏览任意机柜与 U 位）
      if (pressedKeys.size > 0) {
        targetCameraPosRef.current = null;
        targetLookAtRef.current = null;
        const dist = camera.position.distanceTo(controls.target);
        const step = Math.max(0.025, dist * 0.018);

        moveForward.subVectors(controls.target, camera.position).normalize();
        moveRight.crossVectors(moveForward, camera.up).normalize();
        moveUp.crossVectors(moveRight, moveForward).normalize();
        moveDelta.set(0, 0, 0);

        // 左右平移: A/D 或 左/右方向键
        if (pressedKeys.has('KeyA') || pressedKeys.has('ArrowLeft')) {
          moveDelta.addScaledVector(moveRight, -step);
        }
        if (pressedKeys.has('KeyD') || pressedKeys.has('ArrowRight')) {
          moveDelta.addScaledVector(moveRight, step);
        }
        // 上下平移: 上/下方向键 或 Q/E
        if (pressedKeys.has('ArrowUp') || pressedKeys.has('KeyE')) {
          moveDelta.addScaledVector(moveUp, step);
        }
        if (pressedKeys.has('ArrowDown') || pressedKeys.has('KeyQ')) {
          moveDelta.addScaledVector(moveUp, -step);
        }
        // 前后推拉缩放: W/S 或 +/-
        if (pressedKeys.has('KeyW') || pressedKeys.has('Equal') || pressedKeys.has('NumpadAdd')) {
          if (dist > controls.minDistance + step) {
            camera.position.addScaledVector(moveForward, step * 1.4);
          }
        }
        if (pressedKeys.has('KeyS') || pressedKeys.has('Minus') || pressedKeys.has('NumpadSubtract')) {
          if (dist < controls.maxDistance - step) {
            camera.position.addScaledVector(moveForward, -step * 1.4);
          }
        }

        if (moveDelta.lengthSq() > 0) {
          camera.position.add(moveDelta);
          controls.target.add(moveDelta);
          // 防止焦点跌破地板
          if (controls.target.y < 0.05) {
            const fix = 0.05 - controls.target.y;
            controls.target.y += fix;
            camera.position.y += fix;
          }
        }
        needsRender = true;
        keepRunning = true;
      }

      // 平滑相机聚焦过渡
      if (targetCameraPosRef.current && targetLookAtRef.current) {
        camera.position.lerp(targetCameraPosRef.current, 0.14);
        controls.target.lerp(targetLookAtRef.current, 0.14);
        needsRender = true;
        if (
          camera.position.distanceTo(targetCameraPosRef.current) < 0.015 &&
          controls.target.distanceTo(targetLookAtRef.current) < 0.015
        ) {
          camera.position.copy(targetCameraPosRef.current);
          controls.target.copy(targetLookAtRef.current);
          targetCameraPosRef.current = null;
          targetLookAtRef.current = null;
        } else {
          keepRunning = true;
        }
      }

      // OrbitControls.update() 在阻尼/旋转/缩放生效时返回 true；inRenderLoop 阻止 'change' 重复注册 rAF
      const didOrbitChange = controls.update();
      if (isOrbiting || didOrbitChange || performance.now() < dampingGraceUntil) {
        needsRender = true;
        keepRunning = true;
      }

      if (needsRender) {
        needsRender = false;
        renderer.render(scene, camera);
      }

      inRenderLoop = false;
      if (keepRunning) {
        scheduleNextFrame();
      }
    };

    const requestRender = () => {
      needsRender = true;
      if (!inRenderLoop) {
        scheduleNextFrame();
      }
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

    const isEditableTarget = (target: EventTarget | null): boolean => {
      if (!(target instanceof HTMLElement)) return false;
      const tag = target.tagName;
      return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable;
    };

    const navKeys = new Set([
      'KeyW',
      'KeyA',
      'KeyS',
      'KeyD',
      'KeyQ',
      'KeyE',
      'ArrowUp',
      'ArrowDown',
      'ArrowLeft',
      'ArrowRight',
      'Equal',
      'Minus',
      'NumpadAdd',
      'NumpadSubtract',
    ]);

    const onKeyDown = (e: KeyboardEvent) => {
      if (isEditableTarget(e.target)) return;
      if (e.code === 'Space') {
        e.preventDefault();
        setSpacePressed(true);
        applyControlsMouseMode(true);
        renderer.domElement.style.cursor = 'grab';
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
        applyControlsMouseMode(dragModeRef.current === 'pan');
        return;
      }
      pressedKeys.delete(e.code);
    };

    const onWindowBlur = () => {
      pressedKeys.clear();
      setSpacePressed(false);
      applyControlsMouseMode(dragModeRef.current === 'pan');
    };

    window.addEventListener('keydown', onKeyDown);
    window.addEventListener('keyup', onKeyUp);
    window.addEventListener('blur', onWindowBlur);

    const onVisibilityChange = () => {
      if (!document.hidden) requestRender();
    };
    document.addEventListener('visibilitychange', onVisibilityChange);

    // Raycaster 交互（rAF 节流 + 拖拽时跳过拾取）
    const raycaster = new THREE.Raycaster();
    const pointer = new THREE.Vector2();
    let pointerDownPos = { x: 0, y: 0 };
    let isPointerDown = false;
    let hasHover = false;
    let moveRafId = 0;
    let lastMoveEvent: PointerEvent | null = null;

    const resolveMetaFromHit = (hit: THREE.Intersection | null): PickMeta | null => {
      if (!hit) return null;
      const raw = hit.object.userData as PickMeta | undefined;
      if (!raw) return null;
      if (raw.kind === 'slotPlane' && raw.slotPlane) {
        const sp = raw.slotPlane;
        const u = Math.floor((hit.point.y - RACK_BASE_HEIGHT) / U_HEIGHT) + 1;
        if (u < 1 || u > sp.uTotal || sp.occupiedU.has(u)) {
          return { kind: 'rack', rack: sp.rack };
        }
        let maxAvail = 0;
        for (let k = u; k <= sp.uTotal && !sp.occupiedU.has(k); k++) maxAvail++;
        return {
          kind: 'slot',
          rack: sp.rack,
          uStart: u,
          maxAvailableU: maxAvail,
          slotPlane: sp,
        };
      }
      return raw;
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
      return (
        hits.find((hit) => hit.object.userData?.kind === 'device') ||
        hits.find((hit) => hit.object.userData?.kind === 'endpoint') ||
        hits.find((hit) => hit.object.userData?.kind === 'link') ||
        hits.find((hit) => hit.object.userData?.kind === 'slotPlane') ||
        hits[0]
      );
    };

    const hideSlotHighlight = () => {
      if (slotHighlightMesh.visible) {
        slotHighlightMesh.visible = false;
        requestRender();
      }
    };

    const processPointerMove = () => {
      moveRafId = 0;
      const e = lastMoveEvent;
      if (!e || isPointerDown) return;
      const rect = el.getBoundingClientRect();
      const hit = pickHit(e.clientX, e.clientY);
      const meta = resolveMetaFromHit(hit);

      if (meta?.kind === 'slot' && meta.slotPlane && meta.uStart) {
        const sp = meta.slotPlane;
        slotHighlightMesh.scale.set(sp.equipW, 1, 1);
        slotHighlightMesh.position.set(
          sp.rx + 0.01,
          RACK_BASE_HEIGHT + (meta.uStart - 0.5) * U_HEIGHT,
          sp.frontSlotZ,
        );
        if (!slotHighlightMesh.visible) {
          slotHighlightMesh.visible = true;
        }
        requestRender();
      } else {
        hideSlotHighlight();
      }

      if (meta) {
        renderer.domElement.style.cursor = 'pointer';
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
      if (isPointerDown) return;
      lastMoveEvent = e;
      if (!moveRafId) {
        moveRafId = requestAnimationFrame(processPointerMove);
      }
    };

    const onPointerDown = (e: PointerEvent) => {
      isPointerDown = true;
      pointerDownPos = { x: e.clientX, y: e.clientY };
      targetCameraPosRef.current = null;
      targetLookAtRef.current = null;
      hideSlotHighlight();
      if (hasHover) {
        hasHover = false;
        setHover(null);
      }
    };

    const onPointerUp = (e: PointerEvent) => {
      isPointerDown = false;
      const dx = e.clientX - pointerDownPos.x;
      const dy = e.clientY - pointerDownPos.y;
      if (Math.hypot(dx, dy) > 5) return;
      const hit = pickHit(e.clientX, e.clientY);
      const meta = resolveMetaFromHit(hit);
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
      isPointerDown = false;
      hideSlotHighlight();
      if (hasHover) {
        hasHover = false;
        setHover(null);
      }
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
      requestRender();
    });
    resizeObserver.observe(el);

    requestRender();

    return () => {
      if (rafId) cancelAnimationFrame(rafId);
      if (moveRafId) cancelAnimationFrame(moveRafId);
      document.removeEventListener('visibilitychange', onVisibilityChange);
      window.removeEventListener('keydown', onKeyDown);
      window.removeEventListener('keyup', onKeyUp);
      window.removeEventListener('blur', onWindowBlur);
      resizeObserver.disconnect();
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
      slotHighlightGeo.dispose();
      slotHighlightMat.dispose();
      floorGeo.dispose();
      floorMat.dispose();
      controls.dispose();
      renderer.dispose();
      if (renderer.domElement.parentNode === el) {
        el.removeChild(renderer.domElement);
      }
    };
  }, []);

  // 切换左键拖拽模式（旋转 / 拖动平移）
  useEffect(() => {
    const controls = controlsRef.current;
    if (!controls) return;
    const panActive = dragMode === 'pan' || spacePressed;
    controls.mouseButtons = panActive
      ? {
          LEFT: THREE.MOUSE.PAN,
          MIDDLE: THREE.MOUSE.DOLLY,
          RIGHT: THREE.MOUSE.ROTATE,
        }
      : {
          LEFT: THREE.MOUSE.ROTATE,
          MIDDLE: THREE.MOUSE.DOLLY,
          RIGHT: THREE.MOUSE.PAN,
        };
  }, [dragMode, spacePressed]);

  // 仅在 sceneData 变化时重建 3D 场景图，选中与显隐改为就地更新，彻底消除点击卡顿
  useEffect(() => {
    const scene = sceneRef.current;
    if (!scene) return;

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
    requestRenderRef.current();
  }, [sceneData]);

  useEffect(() => {
    if (!builtRef.current) return;
    builtRef.current.applySelection({
      selectedRackId,
      selectedDeviceId,
      selectedEndpointId,
      selectedLinkId,
      showLinks,
      showLabels,
    });
    requestRenderRef.current();
  }, [selectedRackId, selectedDeviceId, selectedEndpointId, selectedLinkId, showLinks, showLabels]);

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
    requestRenderRef.current();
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
      {/* 右上角快捷切换：左键旋转 / 左键拖动平移 */}
      <div
        style={{
          position: 'absolute',
          right: 12,
          top: 12,
          zIndex: 8,
          background: 'rgba(255, 255, 255, 0.92)',
          border: '1px solid #cbd5e1',
          borderRadius: 6,
          padding: 3,
          boxShadow: '0 2px 8px rgba(15, 23, 42, 0.08)',
        }}
      >
        <Segmented
          size="small"
          value={spacePressed ? 'pan' : dragMode}
          onChange={(v) => setDragMode(v as 'rotate' | 'pan')}
          options={[
            { label: '左键旋转', value: 'rotate' },
            { label: '左键平移', value: 'pan' },
          ]}
        />
      </div>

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
        <span style={{ color: '#64748b' }}>
          Space+左键/右键平移 · 方向键/WASD/QE移动 · 滚轮指向缩放 · 点击空U位上架
        </span>
      </div>
    </div>
  );
};

export default Rack3DViewer;
