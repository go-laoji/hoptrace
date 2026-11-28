import { DeleteOutlined, PlusOutlined, SettingOutlined, ThunderboltOutlined } from '@ant-design/icons';
import {
  Badge,
  Button,
  Card,
  Col,
  Empty,
  Form,
  Input,
  InputNumber,
  message,
  Modal,
  Popover,
  Row,
  Select,
  Space,
  Tag,
  Typography,
} from 'antd';
import React, { useMemo, useState } from 'react';
import { fmtBps, IF_KIND_META } from '@/pages/hoptrace/constants';
import { type Device, type DeviceBoard, type DeviceInterface, saveDeviceBoards } from '@/services/hoptrace';
import {
  BOARD_PREFIX_OPTIONS,
  BOARD_PRESETS,
  type BoardView,
  buildDeviceBoardViews,
  inferBoardsFromInterfaces,
  type PortSlotView,
  shortPrefix,
} from './boardUtils';

interface DevicePortPanelProps {
  device: Device;
  interfaces: DeviceInterface[];
  compact?: boolean;
  onBoardsSaved?: (updated: Device) => void;
}

function portStatusColor(p: PortSlotView): { bg: string; border: string; led: string } {
  const it = p.iface;
  if (!it) {
    return { bg: '#f1f5f9', border: '#cbd5e1', led: '#cbd5e1' };
  }
  if (it.operStatus === 'up') {
    if (it.kind === 'uplink' || it.kind === 'lag') {
      return { bg: '#e0f2fe', border: '#0284c7', led: '#0284c7' };
    }
    if (it.kind === 'suspect') {
      return { bg: '#fef3c7', border: '#f59e0b', led: '#f59e0b' };
    }
    return { bg: '#dcfce7', border: '#16a34a', led: '#22c55e' };
  }
  return { bg: '#f8fafc', border: '#94a3b8', led: '#94a3b8' };
}

const PortCell: React.FC<{ port: PortSlotView; compact?: boolean }> = ({ port, compact }) => {
  const style = portStatusColor(port);
  const it = port.iface;
  const size = compact ? 24 : 28;

  const content = (
    <div style={{ fontSize: 12, maxWidth: 260 }}>
      <div style={{ fontWeight: 600, marginBottom: 4, fontFamily: 'monospace' }}>{port.name}</div>
      {!it ? (
        <Typography.Text type="secondary">背板预设端口（暂未匹配到 SNMP 采集接口）</Typography.Text>
      ) : (
        <Space direction="vertical" size={2} style={{ width: '100%' }}>
          <div>
            状态:{' '}
            <Badge
              status={it.operStatus === 'up' ? 'success' : 'default'}
              text={`${it.operStatus || 'down'} (管理: ${it.adminStatus || '-'})`}
            />
          </div>
          <div>
            类别:{' '}
            <Tag color={IF_KIND_META[it.kind]?.color || 'default'} style={{ marginRight: 0 }}>
              {IF_KIND_META[it.kind]?.label || it.kind || '普通'}
            </Tag>
            {Number(it.speedMbps) > 0 && <span style={{ marginLeft: 6 }}>{it.speedMbps} Mbps</span>}
          </div>
          {(Number(it.inBps) > 0 || Number(it.outBps) > 0) && (
            <div>
              流量: ↓{fmtBps(it.inBps)} / ↑{fmtBps(it.outBps)} ({it.utilizationPct || 0}%)
            </div>
          )}
          {it.neighbor && (
            <div>
              邻居: <Typography.Text strong>{it.neighbor}</Typography.Text>
            </div>
          )}
          {it.alias && <div>描述: {it.alias}</div>}
          {it.macCount > 0 && <div>学习 MAC: {it.macCount}</div>}
        </Space>
      )}
    </div>
  );

  return (
    <Popover content={content} trigger="hover" placement="top">
      <div
        style={{
          width: size,
          height: size,
          borderRadius: port.isOptical ? 3 : 4,
          background: style.bg,
          border: `1.5px solid ${style.border}`,
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          justifyContent: 'center',
          cursor: 'pointer',
          position: 'relative',
          boxSizing: 'border-box',
          userSelect: 'none',
        }}
      >
        <span
          style={{
            position: 'absolute',
            top: 2,
            right: 2,
            width: 5,
            height: 5,
            borderRadius: '50%',
            background: style.led,
          }}
        />
        <span
          style={{
            fontSize: compact ? 9 : 10,
            fontWeight: 600,
            color: '#0f172a',
            fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace',
            lineHeight: 1,
          }}
        >
          {port.portNumber}
        </span>
      </div>
    </Popover>
  );
};

const BoardStrip: React.FC<{ board: BoardView; compact?: boolean }> = ({ board, compact }) => {
  // 经典交换机上下双排交错布局（奇数口在上排，偶数口在下排）
  const useTwoRows = board.primaryPorts.length >= 12;
  const topRow = useTwoRows ? board.primaryPorts.filter((_, i) => i % 2 === 0) : board.primaryPorts;
  const bottomRow = useTwoRows ? board.primaryPorts.filter((_, i) => i % 2 === 1) : [];

  const upCount = [...board.primaryPorts, ...board.uplinkPorts].filter(
    (p) => p.iface?.operStatus === 'up',
  ).length;
  const totalCount = board.primaryPorts.length + board.uplinkPorts.length;

  return (
    <div
      style={{
        background: '#f8fafc',
        border: '1px solid #cbd5e1',
        borderRadius: 6,
        padding: compact ? '6px 8px' : '8px 12px',
        marginBottom: 8,
      }}
    >
      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          marginBottom: 6,
          flexWrap: 'wrap',
          gap: 4,
        }}
      >
        <Space size={6}>
          <Tag color="geekblue" style={{ marginRight: 0, fontFamily: 'monospace' }}>
            Slot {board.slot}/{board.subslot}
          </Tag>
          <Typography.Text strong style={{ fontSize: 12 }}>
            {board.name}
          </Typography.Text>
          <Typography.Text type="secondary" style={{ fontSize: 11, fontFamily: 'monospace' }}>
            {shortPrefix(board.primaryPrefix)} {board.slot}/{board.subslot}/
            {board.primaryPorts[0]?.portNumber ?? 1}-
            {board.primaryPorts[board.primaryPorts.length - 1]?.portNumber ?? 0}
            {board.uplinkPorts.length > 0 && board.uplinkPrefix
              ? ` + ${shortPrefix(board.uplinkPrefix)} ${board.slot}/${board.subslot}/${board.uplinkPorts[0].portNumber}-${board.uplinkPorts[board.uplinkPorts.length - 1].portNumber}`
              : ''}
          </Typography.Text>
        </Space>
        <Typography.Text type="secondary" style={{ fontSize: 11 }}>
          UP {upCount}/{totalCount}
        </Typography.Text>
      </div>

      <div style={{ display: 'flex', alignItems: 'center', gap: 10, overflowX: 'auto', paddingBottom: 2 }}>
        {/* 主端口区（电口 / 主业务口） */}
        <div style={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
          <div style={{ display: 'flex', gap: 3 }}>
            {topRow.map((p) => (
              <PortCell key={p.name} port={p} compact={compact} />
            ))}
          </div>
          {bottomRow.length > 0 && (
            <div style={{ display: 'flex', gap: 3 }}>
              {bottomRow.map((p) => (
                <PortCell key={p.name} port={p} compact={compact} />
              ))}
            </div>
          )}
        </div>

        {/* 上联光口区 (SFP+ / XGE / 40GE) */}
        {board.uplinkPorts.length > 0 && (
          <div
            style={{
              borderLeft: '2px dashed #94a3b8',
              paddingLeft: 8,
              display: 'flex',
              flexDirection: 'column',
              gap: 3,
            }}
          >
            <div style={{ fontSize: 10, color: '#0284c7', fontWeight: 600 }}>
              {shortPrefix(board.uplinkPrefix || 'XGE')} 上联
            </div>
            <div style={{ display: 'flex', gap: 3 }}>
              {board.uplinkPorts.map((p) => (
                <PortCell key={p.name} port={p} compact={compact} />
              ))}
            </div>
          </div>
        )}
      </div>
    </div>
  );
};

export const DevicePortPanel: React.FC<DevicePortPanelProps> = ({
  device,
  interfaces,
  compact = false,
  onBoardsSaved,
}) => {
  const [configOpen, setConfigOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm<{ boards: DeviceBoard[] }>();

  const boardViews = useMemo(
    () => buildDeviceBoardViews(device, interfaces),
    [device, interfaces],
  );

  const openConfig = () => {
    const initial =
      device.boards && device.boards.length > 0
        ? device.boards
        : inferBoardsFromInterfaces(interfaces);
    form.setFieldsValue({
      boards:
        initial.length > 0
          ? initial
          : [
              {
                slot: 0,
                subslot: 0,
                name: '主业务板',
                prefix: 'GigabitEthernet',
                portCount: 24,
                startPort: 1,
                uplinkPrefix: 'XGigabitEthernet',
                uplinkCount: 4,
                uplinkStart: 1,
              },
            ],
    });
    setConfigOpen(true);
  };

  const handleSave = async () => {
    const vals = await form.validateFields();
    setSaving(true);
    try {
      const updated = await saveDeviceBoards(device.id, vals.boards || []);
      message.success('设备背板与端口布局已保存');
      setConfigOpen(false);
      onBoardsSaved?.(updated);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div>
      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          marginBottom: 8,
        }}
      >
        <Space size={6}>
          <Typography.Text strong style={{ fontSize: 13 }}>
            背板与端口布局
          </Typography.Text>
          {boardViews.length > 0 && (
            <Tag color={boardViews[0].source === 'configured' ? 'blue' : 'default'}>
              {boardViews[0].source === 'configured' ? '自定义背板' : '自动识别'}
            </Tag>
          )}
        </Space>
        <Button size="small" icon={<SettingOutlined />} onClick={openConfig}>
          配置背板
        </Button>
      </div>

      {boardViews.length === 0 ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description="尚未采集到 x/x/x 物理接口，可点击“配置背板”手工定义板卡与端口"
          style={{ margin: '12px 0' }}
        />
      ) : (
        <div>
          {boardViews.map((b) => (
            <BoardStrip key={b.key} board={b} compact={compact} />
          ))}
          <div style={{ display: 'flex', gap: 10, fontSize: 11, color: '#64748b', marginTop: 4 }}>
            <span>
              <i style={{ display: 'inline-block', width: 8, height: 8, borderRadius: 2, background: '#22c55e', marginRight: 4 }} />
              接入 UP
            </span>
            <span>
              <i style={{ display: 'inline-block', width: 8, height: 8, borderRadius: 2, background: '#0284c7', marginRight: 4 }} />
              上联 / 聚合 UP
            </span>
            <span>
              <i style={{ display: 'inline-block', width: 8, height: 8, borderRadius: 2, background: '#94a3b8', marginRight: 4 }} />
              DOWN
            </span>
            <span>
              <i style={{ display: 'inline-block', width: 8, height: 8, borderRadius: 2, background: '#cbd5e1', marginRight: 4 }} />
              未采集/空闲
            </span>
          </div>
        </div>
      )}

      {/* 背板 / 板卡配置弹窗 */}
      <Modal
        title={`配置背板与端口布局：${device.name || device.mgmtIp}`}
        open={configOpen}
        width={820}
        onCancel={() => setConfigOpen(false)}
        onOk={handleSave}
        confirmLoading={saving}
        okText="保存背板配置"
        destroyOnClose
      >
        <Space wrap style={{ marginBottom: 12 }}>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            快速套用型号模板：
          </Typography.Text>
          {BOARD_PRESETS.map((p) => (
            <Button
              key={p.key}
              size="small"
              onClick={() => form.setFieldsValue({ boards: p.boards })}
            >
              {p.label}
            </Button>
          ))}
          {interfaces.length > 0 && (
            <Button
              size="small"
              type="dashed"
              icon={<ThunderboltOutlined />}
              onClick={() => {
                const inferred = inferBoardsFromInterfaces(interfaces);
                if (inferred.length === 0) {
                  message.info('未能从当前接口中识别出 x/x/x 格式的物理端口');
                  return;
                }
                form.setFieldsValue({ boards: inferred });
                message.success(`已自动识别 ${inferred.length} 块板卡`);
              }}
            >
              从采集接口自动识别
            </Button>
          )}
        </Space>

        <Form form={form} layout="vertical">
          <Form.List name="boards">
            {(fields, { add, remove }) => (
              <>
                {fields.map(({ key, name, ...restField }, index) => (
                  <Card
                    key={key}
                    size="small"
                    style={{ marginBottom: 10, background: '#fafafa' }}
                    title={`板卡 #${index + 1}`}
                    extra={
                      <Button
                        size="small"
                        type="text"
                        danger
                        icon={<DeleteOutlined />}
                        onClick={() => remove(name)}
                      >
                        删除
                      </Button>
                    }
                  >
                    <Row gutter={8}>
                      <Col span={4}>
                        <Form.Item {...restField} name={[name, 'slot']} label="槽位 (Slot)" initialValue={index}>
                          <InputNumber min={0} max={32} style={{ width: '100%' }} />
                        </Form.Item>
                      </Col>
                      <Col span={4}>
                        <Form.Item {...restField} name={[name, 'subslot']} label="子卡" initialValue={0}>
                          <InputNumber min={0} max={16} style={{ width: '100%' }} />
                        </Form.Item>
                      </Col>
                      <Col span={16}>
                        <Form.Item {...restField} name={[name, 'name']} label="板卡名称/备注">
                          <Input placeholder="如：LPU-1 24口千兆电+4口万兆光" />
                        </Form.Item>
                      </Col>
                    </Row>
                    <Row gutter={8}>
                      <Col span={8}>
                        <Form.Item
                          {...restField}
                          name={[name, 'prefix']}
                          label="主接口前缀"
                          initialValue="GigabitEthernet"
                        >
                          <Select options={BOARD_PREFIX_OPTIONS} />
                        </Form.Item>
                      </Col>
                      <Col span={4}>
                        <Form.Item {...restField} name={[name, 'portCount']} label="主端口数" initialValue={24}>
                          <InputNumber min={0} max={64} style={{ width: '100%' }} />
                        </Form.Item>
                      </Col>
                      <Col span={4}>
                        <Form.Item {...restField} name={[name, 'startPort']} label="起始号" initialValue={1}>
                          <InputNumber min={0} max={64} style={{ width: '100%' }} />
                        </Form.Item>
                      </Col>
                      <Col span={8}>
                        <Form.Item
                          {...restField}
                          name={[name, 'uplinkPrefix']}
                          label="上联口前缀 (可选)"
                          initialValue="XGigabitEthernet"
                        >
                          <Select allowClear options={BOARD_PREFIX_OPTIONS} />
                        </Form.Item>
                      </Col>
                    </Row>
                    <Row gutter={8}>
                      <Col span={6}>
                        <Form.Item {...restField} name={[name, 'uplinkCount']} label="上联口数量" initialValue={4}>
                          <InputNumber min={0} max={24} style={{ width: '100%' }} />
                        </Form.Item>
                      </Col>
                      <Col span={6}>
                        <Form.Item {...restField} name={[name, 'uplinkStart']} label="上联起始号" initialValue={1}>
                          <InputNumber min={0} max={64} style={{ width: '100%' }} />
                        </Form.Item>
                      </Col>
                    </Row>
                  </Card>
                ))}
                <Button
                  type="dashed"
                  block
                  icon={<PlusOutlined />}
                  onClick={() =>
                    add({
                      slot: fields.length,
                      subslot: 0,
                      name: `业务板 ${fields.length + 1}`,
                      prefix: 'GigabitEthernet',
                      portCount: 24,
                      startPort: 1,
                      uplinkPrefix: 'XGigabitEthernet',
                      uplinkCount: 4,
                      uplinkStart: 1,
                    })
                  }
                >
                  添加一块背板 / 业务板
                </Button>
              </>
            )}
          </Form.List>
        </Form>
      </Modal>
    </div>
  );
};

export default DevicePortPanel;
