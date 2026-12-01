import {
  HistoryOutlined,
  PlusOutlined,
  RadarChartOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  WarningOutlined,
} from '@ant-design/icons';
import { PageContainer, ProCard } from '@ant-design/pro-components';
import { useAccess } from '@umijs/max';
import {
  Button,
  Drawer,
  Form,
  Input,
  InputNumber,
  Modal,
  message,
  Popconfirm,
  Progress,
  Segmented,
  Select,
  Space,
  Table,
  Tabs,
  Tag,
} from 'antd';
import React, { useEffect, useState } from 'react';
import {
  deleteIpBinding,
  deleteIpReservation,
  deleteSubnet,
  getIpHistory,
  getSubnetDetail,
  type IpBinding,
  type IpHistoryEntry,
  type IpLease,
  type IpReservation,
  listAnomalies,
  listIpBindings,
  listIpReservations,
  listSites,
  listSubnets,
  type NetworkAnomaly,
  saveIpBinding,
  saveIpReservation,
  saveSubnet,
  scanSubnet,
  type Site,
  type SubnetSummary,
} from '@/services/hoptrace';
import { fmtUnix } from '../constants';

const ANOMALY_META: Record<string, { label: string; color: string }> = {
  ip_conflict: { label: 'IP 地址冲突', color: 'error' },
  suspect_hub: { label: '疑似私接小交换机', color: 'warning' },
  mac_flap: { label: 'MAC 多口漂移/环路嫌疑', color: 'orange' },
  binding_violation: { label: 'IP-MAC-Port 合规违例', color: 'magenta' },
};

const IpamPage: React.FC = () => {
  const access = useAccess();
  const [subnets, setSubnets] = useState<SubnetSummary[]>([]);
  const [anomalies, setAnomalies] = useState<NetworkAnomaly[]>([]);
  const [bindings, setBindings] = useState<IpBinding[]>([]);
  const [reservations, setReservations] = useState<IpReservation[]>([]);
  const [sites, setSites] = useState<Site[]>([]);
  const [loading, setLoading] = useState(false);

  const [activeCidr, setActiveCidr] = useState<string | null>(null);
  const [leases, setLeases] = useState<IpLease[]>([]);
  const [leaseFilter, setLeaseFilter] = useState<'all' | 'used' | 'free' | 'conflict' | 'reserved'>('used');
  const [detailLoading, setDetailLoading] = useState(false);
  const [scanning, setScanning] = useState(false);

  const [historyIp, setHistoryIp] = useState<string | null>(null);
  const [historyItems, setHistoryItems] = useState<IpHistoryEntry[]>([]);

  const [subModalOpen, setSubModalOpen] = useState(false);
  const [resModalOpen, setResModalOpen] = useState(false);
  const [bindModalOpen, setBindModalOpen] = useState(false);
  const [subForm] = Form.useForm();
  const [resForm] = Form.useForm();
  const [bindForm] = Form.useForm();

  const load = async () => {
    setLoading(true);
    try {
      const [s, a, b, r, st] = await Promise.all([
        listSubnets(),
        listAnomalies(),
        listIpBindings(),
        listIpReservations(),
        listSites(),
      ]);
      setSubnets(s.items || []);
      setAnomalies(a.items || []);
      setBindings(b.items || []);
      setReservations(r.items || []);
      setSites(st.items || []);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  const openSubnet = async (cidr: string) => {
    setActiveCidr(cidr);
    setDetailLoading(true);
    try {
      const res = await getSubnetDetail(cidr);
      setLeases(res.leases || []);
    } finally {
      setDetailLoading(false);
    }
  };

  const handleScan = async (cidr: string) => {
    setScanning(true);
    try {
      const res = await scanSubnet(cidr);
      message.success(`扫描完成：探测 ${res.probed} 个地址，存活 ${res.alive} 个（新发现 ${res.newlySeenIps?.length || 0} 个）`);
      if (activeCidr === cidr) {
        await openSubnet(cidr);
      }
    } finally {
      setScanning(false);
    }
  };

  const openHistory = async (ip: string) => {
    setHistoryIp(ip);
    const res = await getIpHistory(ip);
    setHistoryItems(res.items || []);
  };

  const filteredLeases = leases.filter((l) => {
    if (leaseFilter === 'used') return l.used;
    if (leaseFilter === 'free') return !l.used;
    if (leaseFilter === 'conflict') return l.conflict;
    if (leaseFilter === 'reserved') return !!l.reserved;
    return true;
  });

  return (
    <PageContainer
      title="IP 地址管理 (IPAM)、合规绑定与异常检测"
      extra={[
        <Button key="reload" icon={<ReloadOutlined />} loading={loading} onClick={load}>
          刷新分析
        </Button>,
      ]}
    >
      <Tabs
        items={[
          {
            key: 'subnets',
            label: `规划与发现子网 (${subnets.length})`,
            children: (
              <ProCard
                extra={
                  access.canWrite && (
                    <Button
                      type="primary"
                      size="small"
                      icon={<PlusOutlined />}
                      onClick={() => {
                        subForm.resetFields();
                        setSubModalOpen(true);
                      }}
                    >
                      新增规划子网
                    </Button>
                  )
                }
              >
                <Table
                  rowKey="cidr"
                  loading={loading}
                  pagination={{ pageSize: 20 }}
                  dataSource={subnets}
                  columns={[
                    {
                      title: '网段 CIDR',
                      dataIndex: 'cidr',
                      render: (v: string, r) => (
                        <Space>
                          <a onClick={() => openSubnet(v)}>{v}</a>
                          {r.managed ? <Tag color="blue">已规划</Tag> : <Tag>自动发现</Tag>}
                        </Space>
                      ),
                    },
                    { title: '名称 / VLAN / 站点', render: (_, r) => [r.name, r.vlan ? `VLAN ${r.vlan}` : '', r.site].filter(Boolean).join(' · ') || '-' },
                    { title: '网关', render: (_, r) => r.gateway || r.gatewayDevice || '-' },
                    { title: '已用 / 可用 / 保留', render: (_, r) => `${r.usedHosts} / ${r.freeHosts} / ${r.reservedHosts || 0} (共 ${r.totalHosts})` },
                    {
                      title: '占用率',
                      dataIndex: 'usagePct',
                      width: 180,
                      render: (v: number) => (
                        <Progress percent={v} size="small" status={v > 85 ? 'exception' : 'normal'} />
                      ),
                    },
                    {
                      title: '冲突',
                      dataIndex: 'conflictCount',
                      width: 90,
                      render: (v: number) => (v > 0 ? <Tag color="error">{v} 处</Tag> : <Tag color="success">正常</Tag>),
                    },
                    {
                      title: '操作',
                      width: 210,
                      render: (_, r) => (
                        <Space size="small">
                          <a onClick={() => openSubnet(r.cidr)}>明细</a>
                          {access.canWrite && (
                            <a onClick={() => handleScan(r.cidr)}>
                              <RadarChartOutlined /> Ping扫描
                            </a>
                          )}
                          {access.canWrite && r.managed && r.id && (
                            <Popconfirm
                              title="删除该规划子网？"
                              onConfirm={async () => {
                                await deleteSubnet(r.id!);
                                message.success('已删除');
                                load();
                              }}
                            >
                              <a style={{ color: '#ff4d4f' }}>删除</a>
                            </Popconfirm>
                          )}
                        </Space>
                      ),
                    },
                  ]}
                />
              </ProCard>
            ),
          },
          {
            key: 'bindings',
            label: (
              <Space>
                <SafetyCertificateOutlined />
                IP-MAC-Port 合规绑定 ({bindings.length})
              </Space>
            ),
            children: (
              <ProCard
                extra={
                  access.canWrite && (
                    <Button
                      type="primary"
                      size="small"
                      icon={<PlusOutlined />}
                      onClick={() => {
                        bindForm.resetFields();
                        setBindModalOpen(true);
                      }}
                    >
                      新增合规绑定
                    </Button>
                  )
                }
              >
                <Table
                  rowKey="id"
                  size="small"
                  loading={loading}
                  dataSource={bindings}
                  columns={[
                    { title: '绑定 IP', dataIndex: 'ip', width: 135 },
                    { title: '绑定 MAC', dataIndex: 'mac', width: 165 },
                    { title: '绑定端口', render: (_, r) => (r.deviceName ? `${r.deviceName} / ${r.ifName}` : '不限端口') },
                    { title: '责任人 / 站点', render: (_, r) => [r.owner, r.site].filter(Boolean).join(' · ') || '-' },
                    {
                      title: '合规状态',
                      dataIndex: 'status',
                      width: 110,
                      render: (s: string) =>
                        s === 'compliant' ? (
                          <Tag color="success">合规</Tag>
                        ) : s === 'violated' ? (
                          <Tag color="error">违例</Tag>
                        ) : (
                          <Tag>离线</Tag>
                        ),
                    },
                    { title: '违例详情', dataIndex: 'violationDetail', ellipsis: true, render: (v) => v || '-' },
                    {
                      title: '操作',
                      width: 80,
                      render: (_, r) =>
                        access.canWrite ? (
                          <Popconfirm
                            title="确认删除该绑定规则？"
                            onConfirm={async () => {
                              await deleteIpBinding(r.id);
                              message.success('已删除');
                              load();
                            }}
                          >
                            <a style={{ color: '#ff4d4f' }}>删除</a>
                          </Popconfirm>
                        ) : (
                          '-'
                        ),
                    },
                  ]}
                />
              </ProCard>
            ),
          },
          {
            key: 'reservations',
            label: `静态保留 IP (${reservations.length})`,
            children: (
              <ProCard
                extra={
                  access.canWrite && (
                    <Button
                      type="primary"
                      size="small"
                      icon={<PlusOutlined />}
                      onClick={() => {
                        resForm.resetFields();
                        resForm.setFieldsValue({ kind: 'static' });
                        setResModalOpen(true);
                      }}
                    >
                      新增保留 IP
                    </Button>
                  )
                }
              >
                <Table
                  rowKey="id"
                  size="small"
                  dataSource={reservations}
                  columns={[
                    { title: '保留 IP', dataIndex: 'ip', width: 140 },
                    { title: '所属网段', dataIndex: 'cidr', width: 150 },
                    { title: '类型', dataIndex: 'kind', width: 100, render: (k: string) => <Tag>{k}</Tag> },
                    { title: '主机名/用途', dataIndex: 'hostname', width: 160 },
                    { title: '预留 MAC', dataIndex: 'mac', width: 160 },
                    { title: '责任人 / 备注', render: (_, r) => [r.owner, r.remark].filter(Boolean).join(' · ') || '-' },
                    {
                      title: '操作',
                      width: 80,
                      render: (_, r) =>
                        access.canWrite ? (
                          <Popconfirm
                            title="删除该保留 IP？"
                            onConfirm={async () => {
                              await deleteIpReservation(r.id);
                              message.success('已删除');
                              load();
                            }}
                          >
                            <a style={{ color: '#ff4d4f' }}>删除</a>
                          </Popconfirm>
                        ) : (
                          '-'
                        ),
                    },
                  ]}
                />
              </ProCard>
            ),
          },
          {
            key: 'anomalies',
            label: (
              <Space>
                <WarningOutlined />
                异常检测 ({anomalies.length})
              </Space>
            ),
            children: (
              <ProCard>
                <Table
                  rowKey={(r, i) => `${r.kind}-${r.target}-${i}`}
                  loading={loading}
                  pagination={{ pageSize: 20 }}
                  dataSource={anomalies}
                  columns={[
                    {
                      title: '异常类型',
                      dataIndex: 'kind',
                      width: 170,
                      render: (v: string) => {
                        const m = ANOMALY_META[v] || { label: v, color: 'default' };
                        return <Tag color={m.color}>{m.label}</Tag>;
                      },
                    },
                    { title: '目标对象', dataIndex: 'target', width: 220 },
                    { title: '详细说明', dataIndex: 'detail' },
                  ]}
                />
              </ProCard>
            ),
          },
        ]}
      />

      <Drawer
        title={`子网 IP 明细 · ${activeCidr || ''}`}
        width={940}
        open={!!activeCidr}
        onClose={() => setActiveCidr(null)}
        extra={
          <Space>
            {access.canWrite && activeCidr && (
              <Button size="small" icon={<RadarChartOutlined />} loading={scanning} onClick={() => handleScan(activeCidr)}>
                主动 Ping 扫描
              </Button>
            )}
            <Segmented
              value={leaseFilter}
              onChange={(v) => setLeaseFilter(v as any)}
              options={[
                { label: '已用', value: 'used' },
                { label: '空闲', value: 'free' },
                { label: '保留', value: 'reserved' },
                { label: '冲突', value: 'conflict' },
                { label: '全部', value: 'all' },
              ]}
            />
          </Space>
        }
      >
        <Table
          rowKey="ip"
          size="small"
          loading={detailLoading}
          pagination={{ pageSize: 30 }}
          dataSource={filteredLeases}
          columns={[
            { title: 'IP 地址', dataIndex: 'ip', width: 130 },
            {
              title: '状态',
              width: 150,
              render: (_, r) => (
                <Space size={4} wrap>
                  {r.conflict ? <Tag color="error">冲突</Tag> : r.used ? <Tag color="blue">已用</Tag> : <Tag>空闲</Tag>}
                  {r.reserved && <Tag color="purple">保留:{r.reservationKind}</Tag>}
                  {r.pingAlive && <Tag color="green">Ping存活</Tag>}
                  {r.compliance === 'violated' && <Tag color="magenta">违例</Tag>}
                </Space>
              ),
            },
            {
              title: 'MAC 地址',
              width: 165,
              render: (_, r) => (r.macs && r.macs.length > 1 ? r.macs.join(', ') : r.mac || '-'),
            },
            { title: '厂商 / 备注', ellipsis: true, render: (_, r) => r.reservationNote || r.vendor || '-' },
            {
              title: '接入位置',
              render: (_, r) => (r.deviceName ? `${r.deviceName} / ${r.ifName}` : '-'),
            },
            {
              title: '轨迹',
              width: 70,
              render: (_, r) => (
                <a onClick={() => openHistory(r.ip)}>
                  <HistoryOutlined /> 历史
                </a>
              ),
            },
          ]}
        />
      </Drawer>

      <Modal title={`IP 使用历史轨迹：${historyIp || ''}`} open={!!historyIp} footer={null} onCancel={() => setHistoryIp(null)} width={700}>
        <Table
          rowKey={(r, i) => `${r.id || i}-${r.mac}`}
          size="small"
          pagination={false}
          dataSource={historyItems}
          columns={[
            { title: 'MAC 地址', dataIndex: 'mac', width: 165 },
            { title: '终端名称', dataIndex: 'endpointName', render: (v) => v || '-' },
            { title: '接入位置', render: (_, r) => (r.deviceName ? `${r.deviceName} / ${r.ifName}` : '-') },
            { title: '首次发现', dataIndex: 'firstSeen', width: 155, render: fmtUnix },
            { title: '最近活跃', dataIndex: 'lastSeen', width: 155, render: fmtUnix },
          ]}
        />
      </Modal>

      <Modal
        title="新增/编辑规划子网"
        open={subModalOpen}
        onCancel={() => setSubModalOpen(false)}
        onOk={async () => {
          const v = await subForm.validateFields();
          await saveSubnet(v);
          message.success('规划子网已保存');
          setSubModalOpen(false);
          load();
        }}
      >
        <Form form={subForm} layout="vertical">
          <Form.Item name="cidr" label="网段 CIDR（支持任意掩码如 /22, /23, /24）" rules={[{ required: true }]}>
            <Input placeholder="10.20.0.0/23" />
          </Form.Item>
          <Form.Item name="name" label="子网名称">
            <Input placeholder="研发办公网段" />
          </Form.Item>
          <Space style={{ width: '100%' }}>
            <Form.Item name="vlan" label="VLAN ID" style={{ width: 140 }}>
              <InputNumber min={1} max={4094} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item name="site" label="所属站点" style={{ flex: 1 }}>
              <Select allowClear options={sites.map((s) => ({ label: s.name, value: s.name }))} />
            </Form.Item>
          </Space>
          <Form.Item name="gateway" label="网关 IP">
            <Input placeholder="10.20.0.1" />
          </Form.Item>
          <Space style={{ width: '100%' }}>
            <Form.Item name="dhcpStart" label="DHCP 起始 IP" style={{ flex: 1 }}>
              <Input placeholder="10.20.0.100" />
            </Form.Item>
            <Form.Item name="dhcpEnd" label="DHCP 结束 IP" style={{ flex: 1 }}>
              <Input placeholder="10.20.1.200" />
            </Form.Item>
          </Space>
          <Form.Item name="description" label="备注">
            <Input.TextArea rows={2} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="新增静态保留 IP"
        open={resModalOpen}
        onCancel={() => setResModalOpen(false)}
        onOk={async () => {
          const v = await resForm.validateFields();
          await saveIpReservation(v);
          message.success('保留 IP 已保存');
          setResModalOpen(false);
          load();
        }}
      >
        <Form form={resForm} layout="vertical">
          <Form.Item name="ip" label="保留 IP" rules={[{ required: true }]}>
            <Input placeholder="10.20.0.10" />
          </Form.Item>
          <Form.Item name="cidr" label="所属网段 CIDR（留空自动归类 /24）">
            <Input placeholder="10.20.0.0/24" />
          </Form.Item>
          <Form.Item name="kind" label="保留类型">
            <Select
              options={[
                { label: '网关 (gateway)', value: 'gateway' },
                { label: '高可用 VIP (vip)', value: 'vip' },
                { label: '静态服务器 (static)', value: 'static' },
                { label: '打印机/外设 (printer)', value: 'printer' },
                { label: '其它保留 (reserved)', value: 'reserved' },
              ]}
            />
          </Form.Item>
          <Form.Item name="hostname" label="主机名/用途">
            <Input />
          </Form.Item>
          <Form.Item name="mac" label="关联 MAC（可选）">
            <Input />
          </Form.Item>
          <Form.Item name="owner" label="责任人">
            <Input />
          </Form.Item>
          <Form.Item name="remark" label="备注">
            <Input />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="新增 IP-MAC-Port 合规绑定"
        open={bindModalOpen}
        onCancel={() => setBindModalOpen(false)}
        onOk={async () => {
          const v = await bindForm.validateFields();
          await saveIpBinding(v);
          message.success('合规绑定已保存');
          setBindModalOpen(false);
          load();
        }}
      >
        <Form form={bindForm} layout="vertical">
          <Form.Item name="ip" label="基线 IP" rules={[{ required: true }]}>
            <Input placeholder="10.20.0.50" />
          </Form.Item>
          <Form.Item name="mac" label="基线 MAC" rules={[{ required: true }]}>
            <Input placeholder="aa:bb:cc:dd:ee:ff" />
          </Form.Item>
          <Form.Item name="site" label="所属站点">
            <Select allowClear options={sites.map((s) => ({ label: s.name, value: s.name }))} />
          </Form.Item>
          <Form.Item name="owner" label="责任人">
            <Input />
          </Form.Item>
          <Form.Item name="remark" label="备注">
            <Input />
          </Form.Item>
        </Form>
      </Modal>
    </PageContainer>
  );
};

export default IpamPage;
