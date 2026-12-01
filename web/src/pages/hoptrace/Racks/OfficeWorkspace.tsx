import {
  DeleteOutlined,
  EditOutlined,
  EyeOutlined,
  FullscreenExitOutlined,
  FullscreenOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  PlusOutlined,
  ReloadOutlined,
} from '@ant-design/icons';
import {
  ModalForm,
  ProFormDigit,
  ProFormSelect,
  ProFormText,
  ProFormTextArea,
} from '@ant-design/pro-components';
import {
  Badge,
  Button,
  Card,
  Col,
  Empty,
  List,
  message,
  Popconfirm,
  Row,
  Segmented,
  Select,
  Space,
  Switch,
  Tabs,
  Tag,
  Typography,
} from 'antd';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import Office3DViewer from '@/components/Office3D';
import type { CameraPreset } from '@/components/Rack3D';
import {
  assignOfficeSeat,
  clearOfficeSeat,
  createOfficeZone,
  deleteOfficeZone,
  type Device,
  type Endpoint,
  getOfficeScene,
  type OfficeScene,
  type OfficeSeat,
  type OfficeZone,
  type Site,
  updateOfficeZone,
} from '@/services/hoptrace';
import { ENDPOINT_TYPE_META, STATUS_META } from '../constants';

const ZONE_KIND_META: Record<string, { label: string; color: string }> = {
  open_zone: { label: '开放工位区', color: 'blue' },
  room: { label: '独立小房间', color: 'purple' },
  closet: { label: '楼层弱电间', color: 'cyan' },
};

const ZONE_COLOR_OPTIONS = [
  { label: '科技蓝', value: '#3b82f6' },
  { label: '会议紫', value: '#8b5cf6' },
  { label: '生态绿', value: '#10b981' },
  { label: '暖阳橙', value: '#f59e0b' },
  { label: '弱电青', value: '#0284c7' },
  { label: '玫瑰红', value: '#ec4899' },
];

interface OfficeWorkspaceProps {
  site: Site;
  sites: Site[];
  onChangeSite: (siteId?: string) => void;
  allEndpoints: Endpoint[];
  allDevices: Device[];
}

export const OfficeWorkspace: React.FC<OfficeWorkspaceProps> = ({
  site,
  sites,
  onChangeSite,
  allEndpoints,
  allDevices,
}) => {
  const [scene, setScene] = useState<OfficeScene>({ zones: [], seats: [], endpoints: [], devices: [] });
  const [loading, setLoading] = useState(false);
  const [selectedZoneId, setSelectedZoneId] = useState<string | null>(null);
  const [selectedSeatKey, setSelectedSeatKey] = useState<string | null>(null);
  const [rightTab, setRightTab] = useState<string>('zones');

  const [showLinks, setShowLinks] = useState(true);
  const [showLabels, setShowLabels] = useState(true);
  const [cameraPreset, setCameraPreset] = useState<CameraPreset>('iso');
  const [presetVersion, setPresetVersion] = useState(0);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [panelCollapsed, setPanelCollapsed] = useState(false);

  const [zoneModalOpen, setZoneModalOpen] = useState(false);
  const [editingZone, setEditingZone] = useState<OfficeZone | null>(null);

  const [seatModalOpen, setSeatModalOpen] = useState(false);
  const [editingSeatTarget, setEditingSeatTarget] = useState<{
    zone: OfficeZone;
    row: number;
    col: number;
    seat?: OfficeSeat;
  } | null>(null);

  const loadScene = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getOfficeScene(site.id);
      setScene({
        zones: res.zones || [],
        seats: res.seats || [],
        endpoints: res.endpoints || [],
        devices: res.devices || [],
      });
    } finally {
      setLoading(false);
    }
  }, [site.id]);

  useEffect(() => {
    loadScene();
  }, [loadScene]);

  const epById = useMemo(() => {
    const m = new Map<string, Endpoint>();
    for (const e of scene.endpoints) m.set(e.id, e);
    return m;
  }, [scene.endpoints]);

  const seatByKey = useMemo(() => {
    const m = new Map<string, OfficeSeat>();
    for (const s of scene.seats) m.set(`${s.zoneId}:${s.row}:${s.col}`, s);
    return m;
  }, [scene.seats]);

  const selectedZone = useMemo(
    () => scene.zones.find((z) => z.id === selectedZoneId) || scene.zones[0] || null,
    [scene.zones, selectedZoneId],
  );

  // 优先展示归属该办公区或未归属站点的办公终端
  const sortedCandidateEndpoints = useMemo(() => {
    return [...allEndpoints].sort((a, b) => {
      const aMatch = a.site === site.name ? 0 : !a.site ? 1 : 2;
      const bMatch = b.site === site.name ? 0 : !b.site ? 1 : 2;
      return aMatch - bMatch;
    });
  }, [allEndpoints, site.name]);

  const totalSeats = scene.zones.reduce((acc, z) => acc + (z.kind === 'closet' ? 0 : z.seatCount || 0), 0);
  const assignedSeats = scene.seats.filter((s) => s.endpointId && s.endpointId !== '0').length;

  const openSeatModal = useCallback((zone: OfficeZone, row: number, col: number, seat?: OfficeSeat) => {
    setSelectedZoneId(zone.id);
    setSelectedSeatKey(`${zone.id}:${row}:${col}`);
    setEditingSeatTarget({ zone, row, col, seat });
    setSeatModalOpen(true);
  }, []);

  const handleZoneTransform = useCallback(
    async (zone: OfficeZone, posX: number, posZ: number, rotationDeg: number) => {
      await updateOfficeZone(zone.id, {
        name: zone.name,
        code: zone.code,
        kind: zone.kind,
        rows: zone.rows,
        cols: zone.cols,
        posX,
        posZ,
        rotationDeg,
        widthM: zone.widthM,
        depthM: zone.depthM,
        color: zone.color,
        description: zone.description,
      });
      message.success(`已更新「${zone.name}」布局 (${posX}m, ${posZ}m · ${rotationDeg}°)`);
      await loadScene();
    },
    [loadScene],
  );

  const handleResetView = () => {
    setSelectedZoneId(null);
    setSelectedSeatKey(null);
    setCameraPreset('iso');
    setPresetVersion((v) => v + 1);
  };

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

      {/* 顶部工具栏（办公区模式：不显示机柜操作，提供划区/独立房间与工位布线控制） */}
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
            placeholder="切换机房 / 办公区"
            style={{ width: 175 }}
            value={site.id}
            onChange={(v) => onChangeSite(v)}
            options={sites.map((s) => ({
              label: `${s.name} (${s.type === 'office' ? '办公区' : '机房'})`,
              value: s.id,
            }))}
          />
          <Tag color="blue" style={{ marginRight: 0 }}>办公区 3D 工位模式</Tag>
          <Select
            allowClear
            size="small"
            placeholder="全景（全部区域/房间）"
            style={{ width: 175 }}
            value={selectedZoneId || undefined}
            onChange={(v) => {
              setSelectedZoneId(v || null);
              setPresetVersion((n) => n + 1);
            }}
            options={scene.zones.map((z) => ({
              label: `${z.code ? `${z.code} · ` : ''}${z.name}`,
              value: z.id,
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
              { label: '正视', value: 'front' },
              { label: '背视', value: 'rear' },
              { label: '俯视', value: 'top' },
            ]}
          />
          <Button size="small" icon={<EyeOutlined />} onClick={handleResetView}>
            重置全景
          </Button>
          <Space size={4}>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>布线</Typography.Text>
            <Switch size="small" checked={showLinks} onChange={setShowLinks} />
          </Space>
          <Space size={4}>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>标签</Typography.Text>
            <Switch size="small" checked={showLabels} onChange={setShowLabels} />
          </Space>
        </Space>

        <Space wrap size={6}>
          <Tag color="purple" style={{ marginRight: 0 }}>区域/房间 {scene.zones.length}</Tag>
          <Tag color="green" style={{ marginRight: 0 }}>工位 {assignedSeats}/{totalSeats}</Tag>
          <Button
            size="small"
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => {
              setEditingZone(null);
              setZoneModalOpen(true);
            }}
          >
            新建工位区 / 房间
          </Button>
          <Button size="small" icon={<ReloadOutlined />} loading={loading} onClick={loadScene} />
          <Button
            size="small"
            icon={panelCollapsed ? <MenuFoldOutlined /> : <MenuUnfoldOutlined />}
            onClick={() => setPanelCollapsed((v) => !v)}
          />
          <Button
            size="small"
            icon={isFullscreen ? <FullscreenExitOutlined /> : <FullscreenOutlined />}
            onClick={() => setIsFullscreen((v) => !v)}
          />
        </Space>
      </div>

      {/* 主体：3D 办公区画布 + 右侧区域/工位矩阵与布线面板 */}
      <div style={{ flex: 1, minHeight: 0, display: 'flex', overflow: 'hidden' }}>
        <div style={{ flex: 1, minWidth: 0, height: '100%', position: 'relative' }}>
          {scene.zones.length === 0 ? (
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
                    当前办公区「{site.name}」尚未划分工位区或独立房间（办公区不支持添加机柜）
                  </span>
                }
              >
                <Button
                  type="primary"
                  icon={<PlusOutlined />}
                  onClick={() => {
                    setEditingZone(null);
                    setZoneModalOpen(true);
                  }}
                >
                  新建第一个工位区 / 独立房间
                </Button>
              </Empty>
            </div>
          ) : (
            <Office3DViewer
              sceneData={scene}
              height="100%"
              selectedZoneId={selectedZoneId}
              selectedSeatKey={selectedSeatKey}
              showLinks={showLinks}
              showLabels={showLabels}
              cameraPreset={cameraPreset}
              presetVersion={presetVersion}
              onSelectZone={(z) => setSelectedZoneId(z?.id || null)}
              onSelectSeat={(zone, row, col, seat) => openSeatModal(zone, row, col, seat)}
              onZoneTransform={handleZoneTransform}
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
                { key: 'zones', label: `区域与工位 (${scene.zones.length})` },
                { key: 'cabling', label: `工位布线 (${assignedSeats})` },
              ]}
            />

            <div style={{ flex: 1, overflowY: 'auto', paddingRight: 2 }}>
              {rightTab === 'zones' && (
                <div>
                  {selectedZone && (
                    <Card
                      size="small"
                      style={{ marginBottom: 12, background: '#fafafa' }}
                      title={
                        <Space size={6}>
                          <Tag color={ZONE_KIND_META[selectedZone.kind]?.color || 'blue'} style={{ marginRight: 0 }}>
                            {ZONE_KIND_META[selectedZone.kind]?.label || selectedZone.kind}
                          </Tag>
                          <span>{selectedZone.name}</span>
                        </Space>
                      }
                      extra={
                        <Space size={4}>
                          <Button
                            size="small"
                            type="link"
                            icon={<EditOutlined />}
                            onClick={() => {
                              setEditingZone(selectedZone);
                              setZoneModalOpen(true);
                            }}
                          />
                          <Popconfirm
                            title="确认删除该区域及内部工位绑定？"
                            onConfirm={async () => {
                              await deleteOfficeZone(selectedZone.id);
                              message.success('已删除');
                              setSelectedZoneId(null);
                              await loadScene();
                            }}
                          >
                            <Button size="small" type="link" danger icon={<DeleteOutlined />} />
                          </Popconfirm>
                        </Space>
                      }
                    >
                      <div style={{ fontSize: 12, color: '#64748b', marginBottom: 8 }}>
                        坐标 ({selectedZone.posX}, {selectedZone.posZ}) ·{' '}
                        {selectedZone.kind === 'closet'
                          ? '作为办公区网线汇聚点'
                          : `${selectedZone.rows} 排 × ${selectedZone.cols} 列（点击下方工位即可绑定/解绑终端）`}
                      </div>

                      {selectedZone.kind === 'closet' ? (
                        <Button
                          size="small"
                          type="dashed"
                          block
                          onClick={() => openSeatModal(selectedZone, 1, 1, seatByKey.get(`${selectedZone.id}:1:1`))}
                        >
                          关联弱电间接入交换机
                        </Button>
                      ) : (
                        <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
                          {Array.from({ length: selectedZone.rows }, (_, rIdx) => {
                            const r = rIdx + 1;
                            return (
                              <div key={r} style={{ display: 'flex', gap: 4, alignItems: 'center' }}>
                                <span style={{ width: 32, fontSize: 11, color: '#64748b' }}>R{r}</span>
                                <div style={{ display: 'flex', gap: 4, flexWrap: 'wrap', flex: 1 }}>
                                  {Array.from({ length: selectedZone.cols }, (_, cIdx) => {
                                    const c = cIdx + 1;
                                    const key = `${selectedZone.id}:${r}:${c}`;
                                    const st = seatByKey.get(key);
                                    const ep = st?.endpointId ? epById.get(st.endpointId) : undefined;
                                    return (
                                      <div
                                        key={c}
                                        title={
                                          ep
                                            ? `${st?.label || `R${r}C${c}`}: ${ep.name || ep.ip} (${ep.deviceName || '-'} / ${ep.ifName || '-'})`
                                            : `第${r}排第${c}列：空闲，点击绑定终端`
                                        }
                                        onClick={() => openSeatModal(selectedZone, r, c, st)}
                                        style={{
                                          minWidth: 36,
                                          height: 24,
                                          padding: '0 4px',
                                          lineHeight: '24px',
                                          textAlign: 'center',
                                          fontSize: 11,
                                          borderRadius: 4,
                                          cursor: 'pointer',
                                          border: selectedSeatKey === key ? '1.5px solid #1677ff' : '1px solid #cbd5e1',
                                          background: ep
                                            ? ep.status === 'online'
                                              ? '#dcfce7'
                                              : '#fee2e2'
                                            : '#f1f5f9',
                                          color: '#0f172a',
                                          fontFamily: 'monospace',
                                        }}
                                      >
                                        {c}
                                      </div>
                                    );
                                  })}
                                </div>
                              </div>
                            );
                          })}
                        </div>
                      )}
                    </Card>
                  )}

                  <List
                    size="small"
                    header={<span style={{ fontSize: 12, fontWeight: 500 }}>全部区域 / 独立房间</span>}
                    dataSource={scene.zones}
                    renderItem={(z) => (
                      <List.Item
                        style={{
                          cursor: 'pointer',
                          padding: '8px',
                          borderRadius: 6,
                          background: selectedZone?.id === z.id ? '#e6f4ff' : undefined,
                        }}
                        onClick={() => {
                          setSelectedZoneId(z.id);
                          setPresetVersion((v) => v + 1);
                        }}
                      >
                        <List.Item.Meta
                          title={
                            <Space size={4}>
                              <Tag color={ZONE_KIND_META[z.kind]?.color || 'blue'} style={{ marginRight: 0 }}>
                                {ZONE_KIND_META[z.kind]?.label || z.kind}
                              </Tag>
                              <span style={{ fontSize: 13 }}>{z.name}</span>
                              {z.code && <Tag style={{ marginRight: 0 }}>{z.code}</Tag>}
                            </Space>
                          }
                          description={
                            <span style={{ fontSize: 11 }}>
                              {z.kind === 'closet'
                                ? `坐标 (${z.posX}, ${z.posZ})`
                                : `${z.rows}排×${z.cols}列 · 已绑 ${z.assignedCount}/${z.seatCount} · 坐标 (${z.posX}, ${z.posZ})`}
                            </span>
                          }
                        />
                      </List.Item>
                    )}
                  />
                </div>
              )}

              {rightTab === 'cabling' && (
                <List
                  size="small"
                  dataSource={scene.seats.filter((s) => s.endpointId && s.endpointId !== '0')}
                  locale={{ emptyText: '暂未绑定工位终端，点击 3D 中任意工位即可绑定' }}
                  renderItem={(s) => {
                    const ep = epById.get(s.endpointId);
                    return (
                      <List.Item
                        actions={[
                          <Popconfirm
                            key="clear"
                            title="确认解除该工位绑定？"
                            onConfirm={async () => {
                              await clearOfficeSeat(s.zoneId, s.row, s.col);
                              message.success('已解绑');
                              await loadScene();
                            }}
                          >
                            <a style={{ color: '#ff4d4f' }}>解绑</a>
                          </Popconfirm>,
                        ]}
                      >
                        <List.Item.Meta
                          title={
                            <Space size={4}>
                              <Tag color="blue">{s.label}</Tag>
                              {ep && <Badge status={STATUS_META[ep.status]?.badge || 'default'} />}
                              <span style={{ fontSize: 12 }}>{ep?.name || ep?.ip || ep?.mac || s.endpointId}</span>
                            </Space>
                          }
                          description={
                            <span style={{ fontSize: 11 }}>
                              {ep?.ip || '-'} ↔ <strong>{ep?.deviceName || '未关联交换机'}</strong>{' '}
                              {ep?.ifName ? `(${ep.ifName})` : ''}
                            </span>
                          }
                        />
                      </List.Item>
                    );
                  }}
                />
              )}
            </div>
          </div>
        )}
      </div>

      {/* 新建 / 编辑办公区划区或独立房间弹窗 */}
      <ModalForm
        title={editingZone ? `编辑区域：${editingZone.name}` : '新建办公工位区 / 独立小房间'}
        open={zoneModalOpen}
        modalProps={{ destroyOnClose: true }}
        onOpenChange={setZoneModalOpen}
        initialValues={
          editingZone
            ? {
                name: editingZone.name,
                code: editingZone.code,
                kind: editingZone.kind,
                rows: editingZone.rows,
                cols: editingZone.cols,
                posX: editingZone.posX,
                posZ: editingZone.posZ,
                widthM: editingZone.widthM || undefined,
                depthM: editingZone.depthM || undefined,
                rotationDeg: editingZone.rotationDeg || 0,
                color: editingZone.color || '#3b82f6',
                description: editingZone.description,
              }
            : {
                kind: 'open_zone',
                rows: 2,
                cols: 4,
                posX: scene.zones.length * 7,
                posZ: 0,
                rotationDeg: 0,
                color: '#3b82f6',
              }
        }
        onFinish={async (vals: any) => {
          if (editingZone) {
            await updateOfficeZone(editingZone.id, {
              name: vals.name,
              code: vals.code || '',
              kind: vals.kind,
              rows: Number(vals.rows || 1),
              cols: Number(vals.cols || 1),
              posX: Number(vals.posX || 0),
              posZ: Number(vals.posZ || 0),
              widthM: vals.widthM ? Number(vals.widthM) : editingZone.widthM,
              depthM: vals.depthM ? Number(vals.depthM) : editingZone.depthM,
              rotationDeg: Number(vals.rotationDeg || 0),
              color: vals.color,
              description: vals.description || '',
            });
            message.success('区域已更新');
          } else {
            const created = await createOfficeZone({
              siteId: site.id,
              name: vals.name,
              code: vals.code || '',
              kind: vals.kind,
              rows: Number(vals.rows || 1),
              cols: Number(vals.cols || 1),
              posX: Number(vals.posX || 0),
              posZ: Number(vals.posZ || 0),
              widthM: vals.widthM ? Number(vals.widthM) : 0,
              depthM: vals.depthM ? Number(vals.depthM) : 0,
              rotationDeg: Number(vals.rotationDeg || 0),
              color: vals.color,
              description: vals.description || '',
            });
            setSelectedZoneId(created.id);
            message.success('区域已创建');
          }
          await loadScene();
          return true;
        }}
      >
        <ProFormSelect
          name="kind"
          label="空间类型"
          rules={[{ required: true }]}
          options={[
            { label: '开放工位区（按排/列排布办公桌）', value: 'open_zone' },
            { label: '独立小房间（带玻璃隔墙与门洞，适合财务室/会议室/经理室）', value: 'room' },
            { label: '楼层弱电间 / 配线箱（作为办公区网线汇聚中心）', value: 'closet' },
          ]}
        />
        <Row gutter={12}>
          <Col span={14}>
            <ProFormText name="name" label="区域 / 房间名称" rules={[{ required: true }]} placeholder="如：研发开放A区 / 财务独立办公室" />
          </Col>
          <Col span={10}>
            <ProFormText name="code" label="区域编码" placeholder="如：A / FIN / IDF" />
          </Col>
        </Row>
        <Row gutter={12}>
          <Col span={6}>
            <ProFormDigit name="rows" label="工位排数" min={1} max={20} fieldProps={{ precision: 0 }} />
          </Col>
          <Col span={6}>
            <ProFormDigit name="cols" label="每排列数" min={1} max={20} fieldProps={{ precision: 0 }} />
          </Col>
          <Col span={6}>
            <ProFormDigit name="posX" label="平面 X (米)" min={-50} max={50} />
          </Col>
          <Col span={6}>
            <ProFormDigit name="posZ" label="平面 Z (米)" min={-50} max={50} />
          </Col>
        </Row>
        <Row gutter={12}>
          <Col span={12}>
            <ProFormDigit name="widthM" label="自定义宽度 (米，留空按列数自动)" min={1.5} max={40} />
          </Col>
          <Col span={12}>
            <ProFormDigit name="depthM" label="自定义进深 (米，留空按排数自动)" min={1.5} max={40} />
          </Col>
        </Row>
        <Row gutter={12}>
          <Col span={12}>
            <ProFormDigit
              name="rotationDeg"
              label="水平旋转角度 (0° ~ 359°)"
              min={0}
              max={359}
              extra="也可在 3D 视图中选中区域后直接拖动蓝色旋转手柄任意角度旋转"
              fieldProps={{ precision: 0, addonAfter: '°' }}
            />
          </Col>
          <Col span={12}>
            <ProFormSelect name="color" label="区域配色" options={ZONE_COLOR_OPTIONS} />
          </Col>
        </Row>
        <ProFormTextArea name="description" label="备注" fieldProps={{ rows: 2 }} />
      </ModalForm>

      {/* 工位绑定终端弹窗 */}
      <ModalForm
        title={
          editingSeatTarget
            ? editingSeatTarget.zone.kind === 'closet'
              ? `弱电间关联交换机：${editingSeatTarget.zone.name}`
              : `绑定工位终端：${editingSeatTarget.zone.name} · 第 ${editingSeatTarget.row} 排第 ${editingSeatTarget.col} 列`
            : '绑定工位'
        }
        open={seatModalOpen}
        modalProps={{ destroyOnClose: true }}
        onOpenChange={setSeatModalOpen}
        initialValues={
          editingSeatTarget
            ? {
                label:
                  editingSeatTarget.seat?.label ||
                  `${editingSeatTarget.zone.code || 'Z'}-${editingSeatTarget.row}-${String(editingSeatTarget.col).padStart(2, '0')}`,
                endpointId:
                  editingSeatTarget.seat?.endpointId && editingSeatTarget.seat.endpointId !== '0'
                    ? editingSeatTarget.seat.endpointId
                    : undefined,
                deviceId:
                  editingSeatTarget.seat?.deviceId && editingSeatTarget.seat.deviceId !== '0'
                    ? editingSeatTarget.seat.deviceId
                    : undefined,
                remark: editingSeatTarget.seat?.remark || '',
              }
            : undefined
        }
        onFinish={async (vals: any) => {
          if (!editingSeatTarget) return false;
          if (!vals.endpointId && !vals.deviceId) {
            await clearOfficeSeat(editingSeatTarget.zone.id, editingSeatTarget.row, editingSeatTarget.col);
            message.success('工位已清空');
          } else {
            await assignOfficeSeat(editingSeatTarget.zone.id, {
              row: editingSeatTarget.row,
              col: editingSeatTarget.col,
              label: vals.label || '',
              endpointId: vals.endpointId || '0',
              deviceId: vals.deviceId || '0',
              remark: vals.remark || '',
            });
            message.success('工位绑定已保存');
          }
          await loadScene();
          return true;
        }}
      >
        <ProFormText name="label" label="工位编号" placeholder="如：A-1-02" />
        {editingSeatTarget?.zone.kind === 'closet' ? (
          <ProFormSelect
            name="deviceId"
            label="关联接入交换机（可选）"
            allowClear
            showSearch
            options={allDevices.map((d) => ({
              label: `${d.name} (${d.mgmtIp || '-'})`,
              value: d.id,
            }))}
          />
        ) : (
          <ProFormSelect
            name="endpointId"
            label="绑定办公终端（留空保存即清空该工位）"
            allowClear
            showSearch
            options={sortedCandidateEndpoints.map((e) => ({
              label: `${e.name || e.ip || e.mac} (${e.ip || e.mac} · ${ENDPOINT_TYPE_META[e.type]?.label || e.type})${e.site ? ` [${e.site}]` : ''}`,
              value: e.id,
            }))}
          />
        )}
        <ProFormText name="remark" label="备注（如工位人员姓名）" />
      </ModalForm>
    </div>
  );
};

export default OfficeWorkspace;
