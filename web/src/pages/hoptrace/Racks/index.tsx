import {
  ApartmentOutlined,
  DatabaseOutlined,
  DeleteOutlined,
  EditOutlined,
  EyeOutlined,
  FullscreenExitOutlined,
  FullscreenOutlined,
  LinkOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  PlusOutlined,
  ReloadOutlined,
  UploadOutlined,
} from '@ant-design/icons';
import {
  ModalForm,
  ProFormDigit,
  ProFormSelect,
  ProFormText,
  ProFormTextArea,
} from '@ant-design/pro-components';
import { history, useLocation } from '@umijs/max';
import {
  Badge,
  Button,
  Card,
  Col,
  Descriptions,
  Empty,
  List,
  message,
  Popconfirm,
  Progress,
  Row,
  Segmented,
  Select,
  Space,
  Spin,
  Switch,
  Tabs,
  Tag,
  Typography,
} from 'antd';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import DevicePortPanel from '@/components/DevicePortPanel';
import { type CameraPreset, Rack3DViewer } from '@/components/Rack3D';
import OfficeWorkspace from './OfficeWorkspace';
import {
  createRack,
  deleteRack,
  type Device,
  type Endpoint,
  fetchAllPages,
  getRackScene,
  listDevices,
  listEndpoints,
  listSites,
  mountRackDevice,
  mountRackEndpoint,
  type Rack,
  type RackLink,
  type RackScene,
  type Site,
  unmountRackDevice,
  unmountRackEndpoint,
  updateRack,
} from '@/services/hoptrace';
import {
  ENDPOINT_TYPE_META,
  fmtBps,
  IF_KIND_META,
  RACK_STATUS_META,
  ROLE_META,
  SITE_TYPE_META,
  STATUS_META,
} from '../constants';

const RacksPage: React.FC = () => {
  const location = useLocation();
  const initialSiteId = useMemo(() => {
    const sp = new URLSearchParams(location.search);
    return sp.get('siteId') || undefined;
  }, [location.search]);

  const [sites, setSites] = useState<Site[]>([]);
  const [allDevices, setAllDevices] = useState<Device[]>([]);
  const [allEndpoints, setAllEndpoints] = useState<Endpoint[]>([]);
  const [siteId, setSiteId] = useState<string | undefined>(initialSiteId);
  const [scene, setScene] = useState<RackScene>({ racks: [], devices: [], links: [], interfaces: [], endpoints: [] });
  const [loading, setLoading] = useState(false);

  const [selectedRackId, setSelectedRackId] = useState<string | null>(null);
  const [selectedDeviceId, setSelectedDeviceId] = useState<string | null>(null);
  const [selectedEndpointId, setSelectedEndpointId] = useState<string | null>(null);
  const [selectedLinkId, setSelectedLinkId] = useState<string | null>(null);
  const [rightTab, setRightTab] = useState<string>('racks');
  const [ifFilter, setIfFilter] = useState<'all' | 'up' | 'down' | 'uplink' | 'error'>('all');

  const [showLinks, setShowLinks] = useState(true);
  const [showLabels, setShowLabels] = useState(true);
  const [cameraPreset, setCameraPreset] = useState<CameraPreset>('iso');
  const [presetVersion, setPresetVersion] = useState(0);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [panelCollapsed, setPanelCollapsed] = useState(false);

  const [rackModalOpen, setRackModalOpen] = useState(false);
  const [editingRack, setEditingRack] = useState<Rack | null>(null);
  const [mountModalOpen, setMountModalOpen] = useState(false);
  const [mountKind, setMountKind] = useState<'device' | 'endpoint'>('device');
  const [showAllEndpoints, setShowAllEndpoints] = useState(false);
  const [mountTargetRackId, setMountTargetRackId] = useState<string | undefined>(undefined);
  const [mountInitialU, setMountInitialU] = useState<number>(1);
  const [mountMaxAvailU, setMountMaxAvailU] = useState<number | undefined>(undefined);

  const handleChangeSite = useCallback((nextSiteId?: string) => {
    setSiteId(nextSiteId);
    setSelectedRackId(null);
    setSelectedDeviceId(null);
    setSelectedEndpointId(null);
    setSelectedLinkId(null);
  }, []);

  useEffect(() => {
    handleChangeSite(initialSiteId);
  }, [initialSiteId, handleChangeSite]);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      if (!siteId) {
        const sRes = await listSites();
        setSites(sRes.items || []);
        setScene({ racks: [], devices: [], links: [], interfaces: [], endpoints: [] });
        return;
      }
      const [sRes, devs, eps, scRes] = await Promise.all([
        listSites(),
        fetchAllPages((page, pageSize) => listDevices({ page, pageSize })),
        fetchAllPages((page, pageSize) => listEndpoints({ page, pageSize })),
        getRackScene({ siteId }),
      ]);
      setSites(sRes.items || []);
      setAllDevices(devs);
      setAllEndpoints(eps);
      setScene({
        racks: scRes.racks || [],
        devices: scRes.devices || [],
        links: scRes.links || [],
        interfaces: scRes.interfaces || [],
        endpoints: scRes.endpoints || [],
      });
    } catch {
      // requestErrorConfig handles toast
    } finally {
      setLoading(false);
    }
  }, [siteId]);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const selectedRack = useMemo(
    () => scene.racks.find((r) => r.id === selectedRackId) || null,
    [scene.racks, selectedRackId],
  );

  const selectedDevice = useMemo(
    () => scene.devices.find((d) => d.id === selectedDeviceId) || null,
    [scene.devices, selectedDeviceId],
  );

  const selectedEndpoint = useMemo(
    () => (scene.endpoints || []).find((e) => e.id === selectedEndpointId) || null,
    [scene.endpoints, selectedEndpointId],
  );

  const selectedRackDevices = useMemo(
    () =>
      selectedRackId
        ? scene.devices
            .filter((d) => d.rackId === selectedRackId)
            .sort((a, b) => (b.rackUStart || 0) - (a.rackUStart || 0))
        : [],
    [scene.devices, selectedRackId],
  );

  const selectedRackEndpoints = useMemo(
    () =>
      selectedRackId
        ? (scene.endpoints || [])
            .filter((e) => e.rackId === selectedRackId)
            .sort((a, b) => (b.rackUStart || 0) - (a.rackUStart || 0))
        : [],
    [scene.endpoints, selectedRackId],
  );

  const selectedDeviceLinks = useMemo(() => {
    if (!selectedDeviceId) return [];
    return scene.links.filter(
      (l) => l.aDeviceId === selectedDeviceId || l.bDeviceId === selectedDeviceId,
    );
  }, [scene.links, selectedDeviceId]);

  const selectedDeviceInterfaces = useMemo(() => {
    if (!selectedDeviceId) return [];
    return (scene.interfaces || []).filter((it) => it.deviceId === selectedDeviceId);
  }, [scene.interfaces, selectedDeviceId]);

  const interfaceUsageStats = useMemo(() => {
    const list = selectedDeviceInterfaces;
    let up = 0;
    let uplink = 0;
    let errCnt = 0;
    let totalIn = 0;
    let totalOut = 0;
    for (const it of list) {
      if (it.operStatus === 'up') up++;
      if (it.kind === 'uplink' || it.kind === 'lag') uplink++;
      if (Number(it.inErrors || 0) > 0 || Number(it.outErrors || 0) > 0) errCnt++;
      totalIn += Number(it.inBps || 0);
      totalOut += Number(it.outBps || 0);
    }
    const total = list.length;
    const down = total - up;
    const upPct = total > 0 ? Math.round((up / total) * 100) : 0;
    return { total, up, down, uplink, errCnt, totalIn, totalOut, upPct };
  }, [selectedDeviceInterfaces]);

  const filteredDeviceInterfaces = useMemo(() => {
    return selectedDeviceInterfaces.filter((it) => {
      switch (ifFilter) {
        case 'up':
          return it.operStatus === 'up';
        case 'down':
          return it.operStatus !== 'up';
        case 'uplink':
          return it.kind === 'uplink' || it.kind === 'lag';
        case 'error':
          return Number(it.inErrors || 0) > 0 || Number(it.outErrors || 0) > 0;
        default:
          return true;
      }
    });
  }, [selectedDeviceInterfaces, ifFilter]);

  const totalU = scene.racks.reduce((acc, r) => acc + (r.uHeight || 0), 0);
  const totalUsedU = scene.racks.reduce((acc, r) => acc + (r.usedU || 0), 0);
  const avgUsage = totalU > 0 ? Math.round((totalUsedU / totalU) * 100) : 0;

  const handleSelectRack = useCallback((rack: Rack | null) => {
    setSelectedRackId(rack?.id || null);
    if (!rack) {
      setSelectedDeviceId(null);
      setSelectedEndpointId(null);
    }
  }, []);

  const handleSelectDevice = useCallback((device: Device | null) => {
    setSelectedDeviceId(device?.id || null);
    setSelectedEndpointId(null);
    setSelectedLinkId(null);
    if (device) {
      if (device.rackId) setSelectedRackId(device.rackId);
      setRightTab('device');
    }
  }, []);

  const handleSelectEndpoint = useCallback((ep: Endpoint | null) => {
    setSelectedEndpointId(ep?.id || null);
    setSelectedDeviceId(null);
    setSelectedLinkId(null);
    if (ep) {
      if (ep.rackId) setSelectedRackId(ep.rackId);
      setRightTab('device');
    }
  }, []);

  const handleSelectLink = useCallback((link: RackLink | null) => {
    setSelectedLinkId(link?.id || null);
    if (link) setRightTab('links');
  }, []);

  const openMountAtSlot = useCallback((rackId: string, uStart: number, maxAvailU?: number) => {
    setMountTargetRackId(rackId);
    setMountInitialU(uStart);
    setMountMaxAvailU(maxAvailU);
    setMountModalOpen(true);
  }, []);

  const handleSelectEmptySlot = useCallback(
    (rack: Rack, uStart: number, maxAvailableU: number) => {
      setSelectedRackId(rack.id);
      openMountAtSlot(rack.id, uStart, maxAvailableU);
    },
    [openMountAtSlot],
  );

  const handleResetView = () => {
    setSelectedRackId(null);
    setSelectedDeviceId(null);
    setSelectedEndpointId(null);
    setSelectedLinkId(null);
    setCameraPreset('iso');
    setPresetVersion((v) => v + 1);
  };

  const handleDeleteRack = async (id: string) => {
    await deleteRack(id);
    message.success('机柜已删除');
    if (selectedRackId === id) setSelectedRackId(null);
    await loadData();
  };

  const handleUnmount = async (rackId: string, deviceId: string) => {
    await unmountRackDevice(rackId, deviceId);
    message.success('设备已下架');
    if (selectedDeviceId === deviceId) setSelectedDeviceId(null);
    await loadData();
  };

  const handleUnmountEndpoint = async (rackId: string, endpointId: string) => {
    await unmountRackEndpoint(rackId, endpointId);
    message.success('终端已下架');
    if (selectedEndpointId === endpointId) setSelectedEndpointId(null);
    await loadData();
  };

  // 计算当前选中机柜已占用的 U 位集合（包含网络设备 + 已上架终端）
  const rackSlotMap = useMemo(() => {
    const map = new Map<number, { kind: 'device'; device: Device } | { kind: 'endpoint'; endpoint: Endpoint }>();
    for (const d of selectedRackDevices) {
      const start = d.rackUStart || 1;
      const span = d.rackUHeight || 1;
      for (let u = start; u < start + span; u++) {
        map.set(u, { kind: 'device', device: d });
      }
    }
    for (const e of selectedRackEndpoints) {
      const start = e.rackUStart || 1;
      const span = e.rackUHeight || 1;
      for (let u = start; u < start + span; u++) {
        map.set(u, { kind: 'endpoint', endpoint: e });
      }
    }
    return map;
  }, [selectedRackDevices, selectedRackEndpoints]);

  const rackableEndpoints = useMemo(() => {
    if (showAllEndpoints) return allEndpoints;
    return allEndpoints.filter((e) => e.rackable || e.type === 'server');
  }, [allEndpoints, showAllEndpoints]);

  const currentSite = useMemo(
    () => sites.find((s) => s.id === siteId) || null,
    [sites, siteId],
  );

  const rackSites = useMemo(() => sites.filter((s) => s.type !== 'office'), [sites]);
  const officeSites = useMemo(() => sites.filter((s) => s.type === 'office'), [sites]);

  // 当选中区域类型为“办公区”时，自动切换为 3D 工位与小房间布局视图（不允许再建机柜）
  if (currentSite?.type === 'office') {
    return (
      <OfficeWorkspace
        site={currentSite}
        sites={sites}
        onChangeSite={handleChangeSite}
        allEndpoints={allEndpoints}
        allDevices={allDevices}
      />
    );
  }

  return (
    <div
      className="racks-fullpage"
      style={
        isFullscreen
          ? {
              position: 'fixed',
              inset: 0,
              zIndex: 1000,
              width: '100vw',
              height: '100vh',
              display: 'flex',
              flexDirection: 'column',
              background: '#f1f5f9',
              overflow: 'hidden',
            }
          : {
              width: '100%',
              height: 'calc(100vh - 56px)',
              display: 'flex',
              flexDirection: 'column',
              background: '#f1f5f9',
              overflow: 'hidden',
            }
      }
    >
      <style>{`
        .ant-pro-layout-content:has(.racks-fullpage) { padding: 0 !important; }
        .ant-pro-layout-container:has(.racks-fullpage) .ant-layout-footer { display: none !important; }
      `}</style>

      {/* 顶部紧凑工具栏 */}
      <div
        style={{
          flexShrink: 0,
          background: '#ffffff',
          borderBottom: '1px solid #e2e8f0',
          padding: '8px 14px',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          flexWrap: 'wrap',
          gap: 8,
        }}
      >
        <Space wrap size={8}>
          <Select
            allowClear
            size="small"
            placeholder="请选择机房 / 办公区"
            style={{ width: 200 }}
            value={siteId}
            onChange={handleChangeSite}
            options={sites.map((s) => ({
              label: `${s.name} (${s.type === 'office' ? '办公区·工位' : '机房·机柜'})`,
              value: s.id,
            }))}
          />
          {siteId && (
            <>
              <Select
                allowClear
                size="small"
                placeholder="全景视图（全部机柜）"
                style={{ width: 185 }}
                value={selectedRackId || undefined}
                onChange={(v) => {
                  setSelectedRackId(v || null);
                  setSelectedDeviceId(null);
                  setPresetVersion((n) => n + 1);
                }}
                options={scene.racks.map((r) => ({
                  label: r.code ? `${r.code} · ${r.name}` : r.name,
                  value: r.id,
                }))}
              />
              <Segmented
                size="small"
                value={cameraPreset}
                onChange={(v) => {
                  setCameraPreset(v as CameraPreset);
                  setPresetVersion((n) => n + 1);
                }}
                options={[
                  { label: '等轴测', value: 'iso' },
                  { label: '正视图', value: 'front' },
                  { label: '背视图', value: 'rear' },
                  { label: '俯视图', value: 'top' },
                ]}
              />
              <Button size="small" icon={<EyeOutlined />} onClick={handleResetView}>
                重置全景
              </Button>
              <Space size={4}>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>连线</Typography.Text>
                <Switch size="small" checked={showLinks} onChange={setShowLinks} />
              </Space>
              <Space size={4}>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>标签</Typography.Text>
                <Switch size="small" checked={showLabels} onChange={setShowLabels} />
              </Space>
            </>
          )}
        </Space>

        <Space wrap size={6}>
          {siteId && (
            <>
              <Tag color="blue" style={{ marginRight: 0 }}>机柜 {scene.racks.length}</Tag>
              <Tag color="green" style={{ marginRight: 0 }}>
                上架 {scene.devices.length + (scene.endpoints?.length || 0)}
              </Tag>
              <Tag color="cyan" style={{ marginRight: 0 }}>链路 {scene.links.length}</Tag>
              <Tag color={avgUsage > 80 ? 'red' : 'geekblue'} style={{ marginRight: 0 }}>U位 {avgUsage}%</Tag>
              <Button
                size="small"
                icon={<UploadOutlined />}
                disabled={scene.racks.length === 0}
                onClick={() => {
                  openMountAtSlot(selectedRackId || scene.racks[0]?.id, 1, undefined);
                }}
              >
                设备上架
              </Button>
              <Button
                size="small"
                type="primary"
                icon={<PlusOutlined />}
                onClick={() => {
                  setEditingRack(null);
                  setRackModalOpen(true);
                }}
              >
                新建机柜
              </Button>
            </>
          )}
          <Button size="small" icon={<ReloadOutlined />} loading={loading} onClick={loadData} />
          {siteId && (
            <Button
              size="small"
              icon={panelCollapsed ? <MenuFoldOutlined /> : <MenuUnfoldOutlined />}
              title={panelCollapsed ? '展开右侧详情面板' : '收起右侧详情面板'}
              onClick={() => setPanelCollapsed((v) => !v)}
            />
          )}
          <Button
            size="small"
            icon={isFullscreen ? <FullscreenExitOutlined /> : <FullscreenOutlined />}
            title={isFullscreen ? '退出全屏' : '全屏显示'}
            onClick={() => setIsFullscreen((v) => !v)}
          />
        </Space>
      </div>

      {/* 主体区域：占满剩余 100% 高度与宽度 */}
      <div style={{ flex: 1, minHeight: 0, display: 'flex', overflow: 'hidden' }}>
        {!siteId ? (
          <div
            style={{
              flex: 1,
              height: '100%',
              overflowY: 'auto',
              padding: '32px 24px',
              display: 'flex',
              flexDirection: 'column',
              alignItems: 'center',
              justifyContent: sites.length === 0 ? 'center' : 'flex-start',
              background: '#f1f5f9',
            }}
          >
            <div style={{ width: '100%', maxWidth: 960 }}>
              <div style={{ textAlign: 'center', marginBottom: 24 }}>
                <Typography.Title level={4} style={{ marginBottom: 6 }}>
                  请先选择一个机房或办公区
                </Typography.Title>
                <Typography.Text type="secondary">
                  为避免不同区域的机柜与工位混在一起展示，请选择目标机房查看 3D 机柜视图，或选择办公区查看 3D 工位视图
                </Typography.Text>
              </div>

              {loading && sites.length === 0 ? (
                <div style={{ textAlign: 'center', padding: '64px 0' }}>
                  <Spin tip="正在加载机房与办公区列表..." />
                </div>
              ) : sites.length === 0 ? (
                <Empty
                  description={
                    <span style={{ color: '#475569' }}>
                      当前尚未配置机房或办公区，请先前往站点管理创建
                    </span>
                  }
                >
                  <Button type="primary" onClick={() => history.push('/network-view/sites')}>
                    前往站点管理
                  </Button>
                </Empty>
              ) : (
                <Space direction="vertical" size={24} style={{ width: '100%' }}>
                  {rackSites.length > 0 && (
                    <div>
                      <div style={{ marginBottom: 12, display: 'flex', alignItems: 'center', gap: 6 }}>
                        <DatabaseOutlined style={{ color: '#722ed1' }} />
                        <Typography.Text strong>机房 / 机柜区域 ({rackSites.length})</Typography.Text>
                      </div>
                      <Row gutter={[16, 16]}>
                        {rackSites.map((s) => {
                          const meta = SITE_TYPE_META[s.type] || { label: s.type || '机房', color: 'purple' };
                          return (
                            <Col key={s.id} xs={24} sm={12} md={8}>
                              <Card
                                hoverable
                                size="small"
                                onClick={() => handleChangeSite(s.id)}
                                styles={{ body: { padding: 16 } }}
                              >
                                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 8, marginBottom: 8 }}>
                                  <Space size={6} wrap>
                                    <DatabaseOutlined style={{ color: '#722ed1' }} />
                                    <Typography.Text strong style={{ fontSize: 15 }}>
                                      {s.name}
                                    </Typography.Text>
                                    {s.code && <Tag style={{ marginRight: 0 }}>{s.code}</Tag>}
                                  </Space>
                                  <Tag color={meta.color} style={{ marginRight: 0, flexShrink: 0 }}>
                                    {meta.label} · 3D 机柜
                                  </Tag>
                                </div>
                                <Space size={12} style={{ fontSize: 12, color: '#64748b', marginBottom: 6 }}>
                                  <span>设备 {s.onlineDeviceCount}/{s.deviceCount}</span>
                                  <span>终端 {s.endpointCount}</span>
                                </Space>
                                {(s.address || s.description) && (
                                  <Typography.Paragraph
                                    type="secondary"
                                    ellipsis={{ rows: 1 }}
                                    style={{ fontSize: 12, marginBottom: 0 }}
                                  >
                                    {s.address || s.description}
                                  </Typography.Paragraph>
                                )}
                              </Card>
                            </Col>
                          );
                        })}
                      </Row>
                    </div>
                  )}

                  {officeSites.length > 0 && (
                    <div>
                      <div style={{ marginBottom: 12, display: 'flex', alignItems: 'center', gap: 6 }}>
                        <ApartmentOutlined style={{ color: '#1677ff' }} />
                        <Typography.Text strong>办公区 / 工位区域 ({officeSites.length})</Typography.Text>
                      </div>
                      <Row gutter={[16, 16]}>
                        {officeSites.map((s) => {
                          const meta = SITE_TYPE_META[s.type] || { label: '办公区', color: 'blue' };
                          return (
                            <Col key={s.id} xs={24} sm={12} md={8}>
                              <Card
                                hoverable
                                size="small"
                                onClick={() => handleChangeSite(s.id)}
                                styles={{ body: { padding: 16 } }}
                              >
                                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 8, marginBottom: 8 }}>
                                  <Space size={6} wrap>
                                    <ApartmentOutlined style={{ color: '#1677ff' }} />
                                    <Typography.Text strong style={{ fontSize: 15 }}>
                                      {s.name}
                                    </Typography.Text>
                                    {s.code && <Tag style={{ marginRight: 0 }}>{s.code}</Tag>}
                                  </Space>
                                  <Tag color={meta.color} style={{ marginRight: 0, flexShrink: 0 }}>
                                    {meta.label} · 3D 工位
                                  </Tag>
                                </div>
                                <Space size={12} style={{ fontSize: 12, color: '#64748b', marginBottom: 6 }}>
                                  <span>设备 {s.onlineDeviceCount}/{s.deviceCount}</span>
                                  <span>终端 {s.endpointCount}</span>
                                </Space>
                                {(s.address || s.description) && (
                                  <Typography.Paragraph
                                    type="secondary"
                                    ellipsis={{ rows: 1 }}
                                    style={{ fontSize: 12, marginBottom: 0 }}
                                  >
                                    {s.address || s.description}
                                  </Typography.Paragraph>
                                )}
                              </Card>
                            </Col>
                          );
                        })}
                      </Row>
                    </div>
                  )}
                </Space>
              )}
            </div>
          </div>
        ) : (
        <>
        <div style={{ flex: 1, minWidth: 0, height: '100%', position: 'relative' }}>
          {scene.racks.length === 0 ? (
            <div
              style={{
                width: '100%',
                height: '100%',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                background: '#f1f5f9',
              }}
            >
              <Empty
                description={
                  <span style={{ color: '#475569' }}>
                    当前尚无机柜数据，请先新建机柜并将网络设备上架
                  </span>
                }
              >
                <Button
                  type="primary"
                  icon={<PlusOutlined />}
                  onClick={() => {
                    setEditingRack(null);
                    setRackModalOpen(true);
                  }}
                >
                  新建机柜
                </Button>
              </Empty>
            </div>
          ) : (
            <Rack3DViewer
              sceneData={scene}
              height="100%"
              selectedRackId={selectedRackId}
              selectedDeviceId={selectedDeviceId}
              selectedEndpointId={selectedEndpointId}
              selectedLinkId={selectedLinkId}
              showLinks={showLinks}
              showLabels={showLabels}
              cameraPreset={cameraPreset}
              presetVersion={presetVersion}
              onSelectRack={handleSelectRack}
              onSelectDevice={handleSelectDevice}
              onSelectEndpoint={handleSelectEndpoint}
              onSelectLink={handleSelectLink}
              onSelectEmptySlot={handleSelectEmptySlot}
            />
          )}
        </div>

        {!panelCollapsed && (
          <div
            style={{
              width: 400,
              flexShrink: 0,
              height: '100%',
              background: '#ffffff',
              borderLeft: '1px solid #e2e8f0',
              display: 'flex',
              flexDirection: 'column',
              padding: '0 12px 12px',
              overflow: 'hidden',
            }}
          >
            <Tabs
              activeKey={rightTab}
              onChange={setRightTab}
              size="small"
              items={[
                { key: 'racks', label: `机柜 (${scene.racks.length})` },
                { key: 'device', label: '设备详情' },
                { key: 'links', label: `物理连接 (${scene.links.length})` },
              ]}
            />

            <div style={{ flex: 1, overflowY: 'auto', paddingRight: 2 }}>
              {rightTab === 'racks' && (
                <div>
                  {selectedRack && (
                    <Card
                      size="small"
                      style={{ marginBottom: 12, background: '#fafafa' }}
                      title={
                        <Space>
                          <span>{selectedRack.code ? `${selectedRack.code} · ` : ''}{selectedRack.name}</span>
                          <Badge status={RACK_STATUS_META[selectedRack.status]?.badge || 'success'} />
                        </Space>
                      }
                      extra={
                        <Space size={4}>
                          <Button
                            size="small"
                            type="link"
                            icon={<UploadOutlined />}
                            onClick={() => {
                              openMountAtSlot(selectedRack.id, 1, undefined);
                            }}
                          >
                            上架
                          </Button>
                          <Button
                            size="small"
                            type="link"
                            icon={<EditOutlined />}
                            onClick={() => {
                              setEditingRack(selectedRack);
                              setRackModalOpen(true);
                            }}
                          />
                          <Popconfirm
                            title="确认删除该机柜？"
                            description="存在已上架设备时无法删除"
                            onConfirm={() => handleDeleteRack(selectedRack.id)}
                          >
                            <Button size="small" type="link" danger icon={<DeleteOutlined />} />
                          </Popconfirm>
                        </Space>
                      }
                    >
                      <Descriptions size="small" column={2}>
                        <Descriptions.Item label="所属机房">{selectedRack.siteName || '未分配'}</Descriptions.Item>
                        <Descriptions.Item label="行列位置">
                          第 {selectedRack.row} 排 / 第 {selectedRack.col} 列
                        </Descriptions.Item>
                        <Descriptions.Item label="U 位占用">
                          {selectedRack.usedU} / {selectedRack.uHeight}U (余 {selectedRack.freeU}U)
                        </Descriptions.Item>
                        <Descriptions.Item label="在线设备">
                          {selectedRack.onlineDeviceCount} / {selectedRack.deviceCount}
                        </Descriptions.Item>
                      </Descriptions>

                      <div style={{ marginTop: 8, marginBottom: 4, fontWeight: 500, fontSize: 12 }}>
                        已上架设备与服务器 ({selectedRackDevices.length + selectedRackEndpoints.length})
                      </div>
                      {selectedRackDevices.length === 0 && selectedRackEndpoints.length === 0 ? (
                        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                          暂未上架设备，点击右上角“上架”或直接点击 3D 空槽位绑定
                        </Typography.Text>
                      ) : (
                        <>
                          {selectedRackDevices.length > 0 && (
                            <List
                              size="small"
                              dataSource={selectedRackDevices}
                              renderItem={(d) => {
                                const span = d.rackUHeight || 1;
                                const uLabel =
                                  span > 1
                                    ? `U${d.rackUStart}-U${(d.rackUStart || 1) + span - 1}`
                                    : `U${d.rackUStart}`;
                                return (
                                  <List.Item
                                    style={{
                                      padding: '6px 4px',
                                      cursor: 'pointer',
                                      background: selectedDeviceId === d.id ? '#e6f4ff' : undefined,
                                      borderRadius: 4,
                                    }}
                                    onClick={() => handleSelectDevice(d)}
                                    actions={[
                                      <Popconfirm
                                        key="unmount"
                                        title="确认将该设备下架？"
                                        onConfirm={(e) => {
                                          e?.stopPropagation();
                                          handleUnmount(selectedRack.id, d.id);
                                        }}
                                      >
                                        <a onClick={(e) => e.stopPropagation()} style={{ color: '#ff4d4f' }}>
                                          下架
                                        </a>
                                      </Popconfirm>,
                                    ]}
                                  >
                                    <List.Item.Meta
                                      title={
                                        <Space size={4}>
                                          <Tag color="blue">{uLabel}</Tag>
                                          <Badge status={STATUS_META[d.status]?.badge || 'default'} />
                                          <span style={{ fontSize: 12 }}>{d.name}</span>
                                        </Space>
                                      }
                                      description={
                                        <span style={{ fontSize: 11 }}>
                                          {d.mgmtIp} · {d.model || d.family}
                                        </span>
                                      }
                                    />
                                  </List.Item>
                                );
                              }}
                            />
                          )}
                          {selectedRackEndpoints.length > 0 && (
                            <List
                              size="small"
                              dataSource={selectedRackEndpoints}
                              renderItem={(ep) => {
                                const span = ep.rackUHeight || 1;
                                const uLabel =
                                  span > 1
                                    ? `U${ep.rackUStart}-U${(ep.rackUStart || 1) + span - 1}`
                                    : `U${ep.rackUStart}`;
                                return (
                                  <List.Item
                                    style={{
                                      padding: '6px 4px',
                                      cursor: 'pointer',
                                      background: selectedEndpointId === ep.id ? '#e6f4ff' : undefined,
                                      borderRadius: 4,
                                    }}
                                    onClick={() => handleSelectEndpoint(ep)}
                                    actions={[
                                      <Popconfirm
                                        key="unmount"
                                        title="确认将该终端/服务器下架？"
                                        onConfirm={(e) => {
                                          e?.stopPropagation();
                                          handleUnmountEndpoint(selectedRack.id, ep.id);
                                        }}
                                      >
                                        <a onClick={(e) => e.stopPropagation()} style={{ color: '#ff4d4f' }}>
                                          下架
                                        </a>
                                      </Popconfirm>,
                                    ]}
                                  >
                                    <List.Item.Meta
                                      title={
                                        <Space size={4}>
                                          <Tag color="purple">{uLabel}</Tag>
                                          <Badge status={STATUS_META[ep.status]?.badge || 'default'} />
                                          <span style={{ fontSize: 12 }}>{ep.name || ep.ip || ep.mac}</span>
                                        </Space>
                                      }
                                      description={
                                        <span style={{ fontSize: 11 }}>
                                          {ep.ip || ep.mac} · {ENDPOINT_TYPE_META[ep.type]?.label || ep.type}
                                        </span>
                                      }
                                    />
                                  </List.Item>
                                );
                              }}
                            />
                          )}
                        </>
                      )}

                      {/* 紧凑 U 位占用条（点击空闲 U 位可直接上架） */}
                      <div style={{ marginTop: 10 }}>
                        <div style={{ fontSize: 11, color: '#64748b', marginBottom: 4 }}>
                          U 位分布（1U → {selectedRack.uHeight}U，点击灰色空槽可直接上架）
                        </div>
                        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 2 }}>
                          {Array.from({ length: selectedRack.uHeight }, (_, idx) => {
                            const u = idx + 1;
                            const occ = rackSlotMap.get(u);
                            let maxAvail = 0;
                            if (!occ) {
                              for (let k = u; k <= selectedRack.uHeight && !rackSlotMap.has(k); k++) {
                                maxAvail++;
                              }
                            }
                            const isSelected =
                              occ &&
                              ((occ.kind === 'device' && selectedDeviceId === occ.device.id) ||
                                (occ.kind === 'endpoint' && selectedEndpointId === occ.endpoint.id));
                            const bg = !occ
                              ? '#e2e8f0'
                              : isSelected
                                ? '#1677ff'
                                : occ.kind === 'endpoint'
                                  ? occ.endpoint.status === 'online'
                                    ? '#722ed1'
                                    : '#ff4d4f'
                                  : occ.device.status === 'online'
                                    ? '#52c41a'
                                    : '#ff4d4f';
                            const label = !occ
                              ? `U${u}: 空闲（向上连续可用 ${maxAvail}U，点击直接上架）`
                              : occ.kind === 'device'
                                ? `U${u}: ${occ.device.name}`
                                : `U${u}: [服务器/终端] ${occ.endpoint.name || occ.endpoint.ip || occ.endpoint.mac}`;
                            return (
                              <div
                                key={u}
                                title={label}
                                onClick={() => {
                                  if (!occ) {
                                    openMountAtSlot(selectedRack.id, u, maxAvail);
                                  } else if (occ.kind === 'device') {
                                    handleSelectDevice(occ.device);
                                  } else {
                                    handleSelectEndpoint(occ.endpoint);
                                  }
                                }}
                                style={{
                                  width: 22,
                                  height: 16,
                                  lineHeight: '16px',
                                  textAlign: 'center',
                                  fontSize: 10,
                                  borderRadius: 2,
                                  cursor: 'pointer',
                                  background: bg,
                                  color: occ ? '#fff' : '#475569',
                                }}
                              >
                                {u}
                              </div>
                            );
                          })}
                        </div>
                      </div>
                    </Card>
                  )}

                  <List
                    size="small"
                    header={<span style={{ fontSize: 12, fontWeight: 500 }}>全部机柜列表</span>}
                    dataSource={scene.racks}
                    renderItem={(r) => {
                      const pct = r.uHeight > 0 ? Math.round((r.usedU / r.uHeight) * 100) : 0;
                      const active = r.id === selectedRackId;
                      return (
                        <List.Item
                          style={{
                            cursor: 'pointer',
                            padding: '8px 8px',
                            borderRadius: 6,
                            background: active ? '#e6f4ff' : undefined,
                          }}
                          onClick={() => {
                            setSelectedRackId(r.id);
                            setSelectedDeviceId(null);
                            setPresetVersion((v) => v + 1);
                          }}
                        >
                          <div style={{ width: '100%' }}>
                            <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 4 }}>
                              <Space size={4}>
                                <Badge status={RACK_STATUS_META[r.status]?.badge || 'success'} />
                                <Typography.Text strong style={{ fontSize: 13 }}>
                                  {r.name}
                                </Typography.Text>
                                {r.code && <Tag style={{ marginRight: 0 }}>{r.code}</Tag>}
                              </Space>
                              <Typography.Text type="secondary" style={{ fontSize: 11 }}>
                                {r.deviceCount} 台 · {r.usedU}/{r.uHeight}U
                              </Typography.Text>
                            </div>
                            <Progress
                              percent={pct}
                              size="small"
                              showInfo={false}
                              strokeColor={pct > 85 ? '#ff4d4f' : pct > 65 ? '#faad14' : '#52c41a'}
                            />
                          </div>
                        </List.Item>
                      );
                    }}
                  />
                </div>
              )}

              {rightTab === 'device' && (
                <div>
                  {!selectedDevice && !selectedEndpoint ? (
                    <Empty description="请在 3D 视图或机柜列表中点击一台设备或服务器" style={{ marginTop: 80 }} />
                  ) : selectedEndpoint ? (
                    <div>
                      <Descriptions
                        bordered
                        size="small"
                        column={1}
                        title={
                          <Space>
                            <Badge status={STATUS_META[selectedEndpoint.status]?.badge || 'default'} />
                            <span>{selectedEndpoint.name || selectedEndpoint.ip || selectedEndpoint.mac}</span>
                            <Tag color="purple">
                              {ENDPOINT_TYPE_META[selectedEndpoint.type]?.label || selectedEndpoint.type}
                            </Tag>
                          </Space>
                        }
                      >
                        <Descriptions.Item label="IP 地址">{selectedEndpoint.ip || '-'}</Descriptions.Item>
                        <Descriptions.Item label="MAC 地址">{selectedEndpoint.mac}</Descriptions.Item>
                        <Descriptions.Item label="OUI 厂商">{selectedEndpoint.vendor || '-'}</Descriptions.Item>
                        <Descriptions.Item label="所在 U 位">
                          U{selectedEndpoint.rackUStart} (占用 {selectedEndpoint.rackUHeight || 1}U ·{' '}
                          {selectedEndpoint.rackSide === 'rear' ? '后置' : '前置'})
                        </Descriptions.Item>
                        <Descriptions.Item label="接入交换机">
                          {selectedEndpoint.deviceName || '-'} / <code>{selectedEndpoint.ifName || '-'}</code> (VLAN{' '}
                          {selectedEndpoint.vlan})
                        </Descriptions.Item>
                        {selectedEndpoint.owner && (
                          <Descriptions.Item label="责任人">{selectedEndpoint.owner}</Descriptions.Item>
                        )}
                      </Descriptions>
                    </div>
                  ) : selectedDevice ? (
                    <div>
                      <Descriptions
                        bordered
                        size="small"
                        column={1}
                        title={
                          <Space>
                            <Badge status={STATUS_META[selectedDevice.status]?.badge || 'default'} />
                            <span>{selectedDevice.name}</span>
                            <Tag color={ROLE_META[selectedDevice.role]?.color || 'default'}>
                              {ROLE_META[selectedDevice.role]?.label || selectedDevice.role}
                            </Tag>
                          </Space>
                        }
                      >
                        <Descriptions.Item label="管理 IP">{selectedDevice.mgmtIp || '-'}</Descriptions.Item>
                        <Descriptions.Item label="厂商 / 型号">
                          {[selectedDevice.vendor, selectedDevice.model].filter(Boolean).join(' ') || '-'}
                        </Descriptions.Item>
                        <Descriptions.Item label="所在 U 位">
                          U{selectedDevice.rackUStart} (占用 {selectedDevice.rackUHeight || 1}U ·{' '}
                          {selectedDevice.rackSide === 'rear' ? '后置' : '前置'})
                        </Descriptions.Item>
                        <Descriptions.Item label="资源指标">
                          CPU {selectedDevice.cpuUsage}% · 内存 {selectedDevice.memUsage}% · 温度{' '}
                          {selectedDevice.temperature || '-'}℃
                        </Descriptions.Item>
                        <Descriptions.Item label="接口 / 终端">
                          {selectedDevice.interfaceCount} 接口 · {selectedDevice.endpointCount} 终端
                        </Descriptions.Item>
                      </Descriptions>

                      <div style={{ marginTop: 12 }}>
                        <DevicePortPanel
                          device={selectedDevice}
                          interfaces={selectedDeviceInterfaces}
                          compact
                          onBoardsSaved={async () => {
                            await loadData();
                          }}
                        />
                      </div>

                      {/* 接口使用情况汇总与明细 */}
                      <Card
                        size="small"
                        style={{ marginTop: 12, background: '#fafafa' }}
                        title={
                          <Space size={6}>
                            <span style={{ fontSize: 13 }}>接口使用情况</span>
                            <Tag color={interfaceUsageStats.upPct > 85 ? 'orange' : 'green'}>
                              UP {interfaceUsageStats.up} / {interfaceUsageStats.total} ({interfaceUsageStats.upPct}%)
                            </Tag>
                          </Space>
                        }
                      >
                        <Progress
                          percent={interfaceUsageStats.upPct}
                          size="small"
                          strokeColor={interfaceUsageStats.upPct > 85 ? '#faad14' : '#52c41a'}
                          style={{ marginBottom: 8 }}
                        />
                        <Space wrap size={[4, 4]} style={{ marginBottom: 8 }}>
                          <Tag color="green">在线 {interfaceUsageStats.up}</Tag>
                          <Tag>空闲/DOWN {interfaceUsageStats.down}</Tag>
                          <Tag color="blue">上联/聚合 {interfaceUsageStats.uplink}</Tag>
                          {interfaceUsageStats.errCnt > 0 && (
                            <Tag color="red">错包口 {interfaceUsageStats.errCnt}</Tag>
                          )}
                          {(interfaceUsageStats.totalIn > 0 || interfaceUsageStats.totalOut > 0) && (
                            <Tag color="cyan">
                              总流量 ↓{fmtBps(interfaceUsageStats.totalIn)} / ↑{fmtBps(interfaceUsageStats.totalOut)}
                            </Tag>
                          )}
                        </Space>

                        <div style={{ marginBottom: 8 }}>
                          <Segmented
                            size="small"
                            block
                            value={ifFilter}
                            onChange={(v) => setIfFilter(v as typeof ifFilter)}
                            options={[
                              { label: `全部(${interfaceUsageStats.total})`, value: 'all' },
                              { label: `UP(${interfaceUsageStats.up})`, value: 'up' },
                              { label: `DOWN(${interfaceUsageStats.down})`, value: 'down' },
                              { label: `上联(${interfaceUsageStats.uplink})`, value: 'uplink' },
                              ...(interfaceUsageStats.errCnt > 0
                                ? [{ label: `错包(${interfaceUsageStats.errCnt})`, value: 'error' as const }]
                                : []),
                            ]}
                          />
                        </div>

                        {filteredDeviceInterfaces.length === 0 ? (
                          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                            暂无匹配的接口记录
                          </Typography.Text>
                        ) : (
                          <List
                            size="small"
                            dataSource={filteredDeviceInterfaces}
                            style={{ maxHeight: 240, overflowY: 'auto' }}
                            renderItem={(it) => {
                              const isUp = it.operStatus === 'up';
                              const hasTraffic = Number(it.inBps || 0) > 0 || Number(it.outBps || 0) > 0;
                              const hasErr = Number(it.inErrors || 0) > 0 || Number(it.outErrors || 0) > 0;
                              const speedNum = Number(it.speedMbps || 0);
                              const speedLabel =
                                speedNum >= 1000 ? `${speedNum / 1000}G` : speedNum > 0 ? `${speedNum}M` : '';
                              return (
                                <List.Item style={{ padding: '6px 4px' }}>
                                  <div style={{ width: '100%' }}>
                                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 4 }}>
                                      <Space size={4} style={{ minWidth: 0 }}>
                                        <Badge status={isUp ? 'success' : 'default'} />
                                        <Typography.Text
                                          strong
                                          ellipsis
                                          style={{ fontSize: 12, fontFamily: 'monospace' }}
                                        >
                                          {it.name}
                                        </Typography.Text>
                                        {it.kind && (
                                          <Tag
                                            color={IF_KIND_META[it.kind]?.color || 'default'}
                                            style={{ marginRight: 0, fontSize: 10, lineHeight: '16px' }}
                                          >
                                            {IF_KIND_META[it.kind]?.label || it.kind}
                                          </Tag>
                                        )}
                                      </Space>
                                      <Space size={4}>
                                        {speedLabel && (
                                          <Typography.Text type="secondary" style={{ fontSize: 11 }}>
                                            {speedLabel}
                                          </Typography.Text>
                                        )}
                                        {hasErr && (
                                          <Tag color="error" style={{ marginRight: 0, fontSize: 10, lineHeight: '16px' }}>
                                            错包 {it.inErrors}/{it.outErrors}
                                          </Tag>
                                        )}
                                      </Space>
                                    </div>
                                    <div style={{ fontSize: 11, color: '#64748b', marginTop: 2, display: 'flex', justifyContent: 'space-between', flexWrap: 'wrap', gap: 4 }}>
                                      <span>
                                        {hasTraffic
                                          ? `↓${fmtBps(it.inBps)} / ↑${fmtBps(it.outBps)} (${it.utilizationPct || 0}%)`
                                          : isUp
                                            ? '在线（无显著流量）'
                                            : '未连接'}
                                      </span>
                                      <span>
                                        {it.macCount > 0 ? `MAC ${it.macCount}` : ''}
                                        {it.neighbor ? `${it.macCount > 0 ? ' · ' : ''}邻居: ${it.neighbor}` : ''}
                                        {!it.neighbor && it.alias ? `${it.macCount > 0 ? ' · ' : ''}${it.alias}` : ''}
                                      </span>
                                    </div>
                                  </div>
                                </List.Item>
                              );
                            }}
                          />
                        )}
                      </Card>

                      <div style={{ marginTop: 12, marginBottom: 6, fontWeight: 500, fontSize: 13 }}>
                        <LinkOutlined /> 关联物理连接 ({selectedDeviceLinks.length})
                      </div>
                      {selectedDeviceLinks.length === 0 ? (
                        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                          该设备暂无已发现的拓扑物理链路
                        </Typography.Text>
                      ) : (
                        <List
                          size="small"
                          dataSource={selectedDeviceLinks}
                          renderItem={(l) => {
                            const isA = l.aDeviceId === selectedDevice.id;
                            const localIf = isA ? l.aIfName : l.bIfName;
                            const peerName = isA ? l.bDeviceName : l.aDeviceName;
                            const peerIf = isA ? l.bIfName : l.aIfName;
                            const crossRack = l.aRackId !== l.bRackId;
                            return (
                              <List.Item
                                style={{
                                  cursor: 'pointer',
                                  padding: '6px 8px',
                                  borderRadius: 4,
                                  background: selectedLinkId === l.id ? '#e6f4ff' : undefined,
                                }}
                                onClick={() => setSelectedLinkId(l.id)}
                              >
                                <div style={{ width: '100%' }}>
                                  <Space size={4} style={{ marginBottom: 2 }}>
                                    <Tag color={l.status === 'up' ? 'green' : l.status === 'down' ? 'red' : 'orange'}>
                                      {l.status}
                                    </Tag>
                                    <Tag color={crossRack ? 'blue' : 'cyan'}>
                                      {crossRack ? '跨机柜/外部' : '同机柜'}
                                    </Tag>
                                  </Space>
                                  <div style={{ fontSize: 12 }}>
                                    <code>{localIf}</code> → <strong>{peerName}</strong> (<code>{peerIf}</code>)
                                  </div>
                                </div>
                              </List.Item>
                            );
                          }}
                        />
                      )}
                    </div>
                  ) : null}
                </div>
              )}

              {rightTab === 'links' && (
                <List
                  size="small"
                  dataSource={scene.links}
                  locale={{ emptyText: '当前场景中的已上架设备尚无物理连接' }}
                  renderItem={(l) => {
                    const crossRack = l.aRackId !== l.bRackId;
                    const active = selectedLinkId === l.id;
                    return (
                      <List.Item
                        style={{
                          cursor: 'pointer',
                          padding: '8px 8px',
                          borderRadius: 6,
                          background: active ? '#e6f4ff' : undefined,
                        }}
                        onClick={() => setSelectedLinkId(active ? null : l.id)}
                      >
                        <div style={{ width: '100%' }}>
                          <Space size={4} style={{ marginBottom: 4 }}>
                            <Tag color={l.status === 'up' ? 'green' : l.status === 'down' ? 'red' : 'orange'}>
                              {l.status}
                            </Tag>
                            <Tag color={crossRack ? 'blue' : 'cyan'}>
                              {crossRack ? '跨机柜/外部' : '机柜内'}
                            </Tag>
                            <Typography.Text type="secondary" style={{ fontSize: 11 }}>
                              {l.kind}
                            </Typography.Text>
                          </Space>
                          <div style={{ fontSize: 12 }}>
                            <strong>{l.aDeviceName}</strong> ({l.aIfName}) ↔ <strong>{l.bDeviceName}</strong> (
                            {l.bIfName})
                          </div>
                        </div>
                      </List.Item>
                    );
                  }}
                />
              )}
            </div>
          </div>
        )}
        </>
        )}
      </div>

      {/* 新建 / 编辑机柜弹窗 */}
      <ModalForm
        title={editingRack ? `编辑机柜：${editingRack.name}` : '新建机柜'}
        open={rackModalOpen}
        modalProps={{ destroyOnClose: true }}
        onOpenChange={setRackModalOpen}
        initialValues={
          editingRack
            ? {
                siteId: editingRack.siteId && editingRack.siteId !== '0' ? editingRack.siteId : undefined,
                name: editingRack.name,
                code: editingRack.code,
                row: editingRack.row,
                col: editingRack.col,
                uHeight: editingRack.uHeight,
                widthMm: editingRack.widthMm,
                depthMm: editingRack.depthMm,
                maxPowerW: editingRack.maxPowerW,
                status: editingRack.status,
                description: editingRack.description,
              }
            : {
                siteId,
                row: 1,
                col: scene.racks.length + 1,
                uHeight: 42,
                widthMm: 600,
                depthMm: 1000,
                maxPowerW: 10000,
                status: 'normal',
              }
        }
        onFinish={async (vals) => {
          const payload = {
            siteId: vals.siteId || '0',
            name: vals.name,
            code: vals.code || '',
            row: Number(vals.row || 1),
            col: Number(vals.col || 1),
            uHeight: Number(vals.uHeight || 42),
            widthMm: Number(vals.widthMm || 600),
            depthMm: Number(vals.depthMm || 1000),
            maxPowerW: Number(vals.maxPowerW || 0),
            status: vals.status || 'normal',
            description: vals.description || '',
          };
          if (editingRack) {
            await updateRack(editingRack.id, payload);
            message.success('机柜已更新');
          } else {
            const created = await createRack(payload);
            setSelectedRackId(created.id);
            message.success('机柜已创建');
          }
          await loadData();
          return true;
        }}
      >
        <ProFormSelect
          name="siteId"
          label="所属机房"
          options={sites
            .filter((s) => s.type !== 'office')
            .map((s) => ({ label: s.name, value: s.id }))}
          placeholder="可选，仅机房/园区/分支支持添加机柜（办公区请使用工位视图）"
        />
        <Row gutter={12}>
          <Col span={14}>
            <ProFormText name="name" label="机柜名称" rules={[{ required: true }]} placeholder="如：A区1排01号机柜" />
          </Col>
          <Col span={10}>
            <ProFormText name="code" label="机柜编码" placeholder="如：A1-01（唯一）" />
          </Col>
        </Row>
        <Row gutter={12}>
          <Col span={6}>
            <ProFormDigit name="row" label="排号" min={1} max={50} fieldProps={{ precision: 0 }} />
          </Col>
          <Col span={6}>
            <ProFormDigit name="col" label="列号" min={1} max={50} fieldProps={{ precision: 0 }} />
          </Col>
          <Col span={6}>
            <ProFormDigit name="uHeight" label="总 U 数" min={6} max={60} fieldProps={{ precision: 0 }} />
          </Col>
          <Col span={6}>
            <ProFormSelect
              name="status"
              label="状态"
              options={[
                { label: '正常', value: 'normal' },
                { label: '告警', value: 'warning' },
                { label: '离线', value: 'offline' },
              ]}
            />
          </Col>
        </Row>
        <Row gutter={12}>
          <Col span={8}>
            <ProFormDigit name="widthMm" label="宽度 (mm)" min={400} max={1200} fieldProps={{ precision: 0 }} />
          </Col>
          <Col span={8}>
            <ProFormDigit name="depthMm" label="深度 (mm)" min={500} max={1500} fieldProps={{ precision: 0 }} />
          </Col>
          <Col span={8}>
            <ProFormDigit name="maxPowerW" label="额定功耗 (W)" min={0} max={50000} fieldProps={{ precision: 0 }} />
          </Col>
        </Row>
        <ProFormTextArea name="description" label="备注说明" fieldProps={{ rows: 2 }} />
      </ModalForm>

      {/* 设备 / 服务器上架弹窗 */}
      <ModalForm
        title={
          mountMaxAvailU
            ? `上架到 U${mountInitialU}（向上连续可用 ${mountMaxAvailU}U）`
            : '设备 / 服务器上架到机柜'
        }
        open={mountModalOpen}
        modalProps={{ destroyOnClose: true }}
        onOpenChange={setMountModalOpen}
        initialValues={{
          rackId: mountTargetRackId,
          uStart: mountInitialU,
          uHeight: 1,
          side: 'front',
        }}
        onFinish={async (vals) => {
          if (mountKind === 'endpoint') {
            await mountRackEndpoint(vals.rackId, {
              endpointId: vals.endpointId,
              uStart: Number(vals.uStart || 1),
              uHeight: Number(vals.uHeight || 1),
              side: vals.side || 'front',
            });
            message.success('终端/服务器上架成功');
            setSelectedRackId(vals.rackId);
            setSelectedEndpointId(vals.endpointId);
            setSelectedDeviceId(null);
          } else {
            await mountRackDevice(vals.rackId, {
              deviceId: vals.deviceId,
              uStart: Number(vals.uStart || 1),
              uHeight: Number(vals.uHeight || 1),
              side: vals.side || 'front',
            });
            message.success('网络设备上架成功');
            setSelectedRackId(vals.rackId);
            setSelectedDeviceId(vals.deviceId);
            setSelectedEndpointId(null);
          }
          await loadData();
          return true;
        }}
      >
        <div style={{ marginBottom: 14, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <Segmented
            value={mountKind}
            onChange={(v) => setMountKind(v as 'device' | 'endpoint')}
            options={[
              { label: `网络设备 (${allDevices.length})`, value: 'device' },
              { label: `机房服务器 / 可上架终端 (${rackableEndpoints.length})`, value: 'endpoint' },
            ]}
          />
          {mountKind === 'endpoint' && (
            <Space size={4}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                显示全部终端
              </Typography.Text>
              <Switch size="small" checked={showAllEndpoints} onChange={setShowAllEndpoints} />
            </Space>
          )}
        </div>
        <ProFormSelect
          name="rackId"
          label="目标机柜"
          rules={[{ required: true }]}
          options={scene.racks.map((r) => ({
            label: `${r.code ? `${r.code} · ` : ''}${r.name} (余 ${r.freeU}/${r.uHeight}U)`,
            value: r.id,
          }))}
        />
        {mountKind === 'device' ? (
          <ProFormSelect
            name="deviceId"
            label="选择网络设备"
            rules={[{ required: true }]}
            showSearch
            options={allDevices.map((d) => ({
              label: `${d.name} (${d.mgmtIp || '无IP'})${d.rackId && d.rackId !== '0' ? ` [当前在机柜#${d.rackId} U${d.rackUStart}]` : ' [未上架]'}`,
              value: d.id,
            }))}
          />
        ) : (
          <ProFormSelect
            name="endpointId"
            label="选择服务器 / 可上架终端"
            rules={[{ required: true }]}
            showSearch
            extra="可在「接入终端」页将设备标记为“可上架机柜”，或开启右上角开关直接选取任意终端"
            options={rackableEndpoints.map((e) => ({
              label: `${e.name || e.ip || e.mac} (${e.ip || e.mac} · ${ENDPOINT_TYPE_META[e.type]?.label || e.type})${e.rackId && e.rackId !== '0' ? ` [当前在机柜#${e.rackId} U${e.rackUStart}]` : ' [未上架]'}`,
              value: e.id,
            }))}
          />
        )}
        <Row gutter={12}>
          <Col span={8}>
            <ProFormDigit
              name="uStart"
              label="起始 U 位 (底部=1)"
              min={1}
              max={60}
              rules={[{ required: true }]}
              fieldProps={{ precision: 0 }}
            />
          </Col>
          <Col span={8}>
            <ProFormDigit
              name="uHeight"
              label="占用 U 数"
              min={1}
              max={mountMaxAvailU ? Math.max(1, mountMaxAvailU) : 20}
              extra={mountMaxAvailU ? `当前槽位最多可选 ${mountMaxAvailU}U` : '常见 1U / 2U / 4U'}
              rules={[{ required: true }]}
              fieldProps={{ precision: 0 }}
            />
          </Col>
          <Col span={8}>
            <ProFormSelect
              name="side"
              label="安装方向"
              options={[
                { label: '前置 (Front)', value: 'front' },
                { label: '后置 (Rear)', value: 'rear' },
              ]}
            />
          </Col>
        </Row>
      </ModalForm>
    </div>
  );
};

export default RacksPage;
