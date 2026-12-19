import { DownloadOutlined, LineChartOutlined, PlusOutlined, SyncOutlined, WifiOutlined } from '@ant-design/icons';
import {
  type ActionType,
  ModalForm,
  PageContainer,
  type ProColumns,
  ProFormDigit,
  ProFormSelect,
  ProFormText,
  ProTable,
} from '@ant-design/pro-components';
import { useAccess } from '@umijs/max';
import { Badge, Button, Card, Descriptions, Drawer, Modal, message, Popconfirm, Space, Switch, Table, Tabs, Tag, Tooltip } from 'antd';
import React, { useEffect, useRef, useState } from 'react';
import DevicePortPanel from '@/components/DevicePortPanel';
import MetricSparkChart from '@/components/MetricSparkChart';
import {
  type AgentItem,
  type Credential,
  createControlAction,
  createDevice,
  deleteDevice,
  type Device,
  type DeviceInterface,
  type DeviceMetricPoint,
  fetchAllPages,
  type InterfaceMetricPoint,
  listAgents,
  listCredentials,
  listDeviceMetrics,
  listDeviceRoutes,
  listDevices,
  listInterfaceMetrics,
  listInterfaces,
  listSites,
  listWirelessAPs,
  listWriteCredentials,
  pollDevice,
  type RouteEntry,
  type Site,
  updateDevice,
  type VrrpGroup,
  type WirelessAP,
  type WriteCredential,
} from '@/services/hoptrace';
import { downloadCsv, fmtBps, fmtUnix, fmtUptime, IF_KIND_META, ROLE_META, STATUS_META } from '../constants';

const DevicesPage: React.FC = () => {
  const access = useAccess();
  const actionRef = useRef<ActionType>(null);
  const lastFilterRef = useRef<Record<string, any>>({});
  const [creds, setCreds] = useState<Credential[]>([]);
  const [writeCreds, setWriteCreds] = useState<WriteCredential[]>([]);
  const [agents, setAgents] = useState<AgentItem[]>([]);
  const [sites, setSites] = useState<Site[]>([]);
  const [aps, setAps] = useState<WirelessAP[]>([]);
  const [apLoading, setApLoading] = useState(false);

  const [createOpen, setCreateOpen] = useState(false);
  const [editing, setEditing] = useState<Device | null>(null);
  const [detail, setDetail] = useState<Device | null>(null);
  const [ifaces, setIfaces] = useState<DeviceInterface[]>([]);
  const [devMetrics, setDevMetrics] = useState<DeviceMetricPoint[]>([]);
  const [routes, setRoutes] = useState<RouteEntry[]>([]);
  const [vrrpList, setVrrpList] = useState<VrrpGroup[]>([]);
  const [ifLoading, setIfLoading] = useState(false);
  const [pollingId, setPollingId] = useState<string | null>(null);
  const [togglingPauseId, setTogglingPauseId] = useState<string | null>(null);

  const [metricIf, setMetricIf] = useState<DeviceInterface | null>(null);
  const [ifMetrics, setIfMetrics] = useState<InterfaceMetricPoint[]>([]);

  useEffect(() => {
    listCredentials().then((r) => setCreds(r.items || [])).catch(() => {});
    listWriteCredentials().then((r) => setWriteCreds(r.items || [])).catch(() => {});
    listAgents().then((r) => setAgents(r.items || [])).catch(() => {});
    listSites().then((r) => setSites(r.items || [])).catch(() => {});
    setApLoading(true);
    listWirelessAPs()
      .then((r) => setAps(r.items || []))
      .catch(() => {})
      .finally(() => setApLoading(false));
  }, []);

  const openDetail = async (d: Device) => {
    setDetail(d);
    setIfLoading(true);
    try {
      const [ifRes, mRes, rtRes] = await Promise.all([
        listInterfaces(d.id),
        listDeviceMetrics(d.id, 60).catch(() => ({ items: [] })),
        listDeviceRoutes(d.id).catch(() => ({ routes: [], vrrpGroups: [] })),
      ]);
      setIfaces(ifRes.items || []);
      setDevMetrics((mRes.items || []).slice().reverse());
      setRoutes(rtRes.routes || []);
      setVrrpList(rtRes.vrrpGroups || []);
    } finally {
      setIfLoading(false);
    }
  };

  const openIfMetrics = async (it: DeviceInterface) => {
    if (!detail) return;
    setMetricIf(it);
    const res = await listInterfaceMetrics(detail.id, it.ifIndex, 60);
    setIfMetrics((res.items || []).slice().reverse());
  };

  const handlePoll = async (d: Device) => {
    setPollingId(d.id);
    try {
      await pollDevice(d.id);
      message.success(`已提交 ${d.name || d.mgmtIp} 后台采集任务，请稍后刷新查看最新数据`);
      window.setTimeout(() => actionRef.current?.reload(), 3000);
    } finally {
      setPollingId(null);
    }
  };

  const handleTogglePollPaused = async (d: Device, nextPaused: boolean) => {
    setTogglingPauseId(d.id);
    try {
      await updateDevice(d.id, {
        name: d.name,
        credentialId: d.credentialId,
        role: d.roleManual ? d.role : '',
        site: d.site,
        location: d.location,
        pollPaused: nextPaused,
        pollPausedSpecified: true,
      });
      message.success(nextPaused ? `已暂停 ${d.name || d.mgmtIp} 的后台自动轮询` : `已恢复 ${d.name || d.mgmtIp} 的后台自动轮询`);
      actionRef.current?.reload();
    } finally {
      setTogglingPauseId(null);
    }
  };

  const agentNameById = React.useMemo(() => {
    const m: Record<string, string> = {};
    for (const a of agents) m[a.id] = a.name;
    return m;
  }, [agents]);

  const columns: ProColumns<Device>[] = [
    {
      title: '关键词',
      dataIndex: 'keyword',
      hideInTable: true,
      fieldProps: { placeholder: '名称 / IP / 型号 / 站点' },
    },
    {
      title: '设备名称',
      dataIndex: 'name',
      search: false,
      render: (_, r) => (
        <Space>
          <a onClick={() => openDetail(r)}>{r.name || r.mgmtIp}</a>
          {!r.managed && <Tag>未纳管占位</Tag>}
          {r.pollPaused && <Tag color="default">已暂停轮询</Tag>}
          {r.stackMembers > 1 && <Tag color="cyan">堆叠×{r.stackMembers}</Tag>}
          {r.haRole && <Tag color="purple">HA:{r.haRole}</Tag>}
        </Space>
      ),
    },
    { title: '管理 IP', dataIndex: 'mgmtIp', search: false, width: 135, render: (v) => v || '-' },
    {
      title: '机房 / 办公区',
      dataIndex: 'site',
      width: 130,
      valueType: 'select',
      fieldProps: {
        allowClear: true,
        placeholder: '全部机房/办公区',
        options: [
          ...sites.map((s) => ({ label: s.name, value: s.name })),
          { label: '未归属', value: '__unassigned__' },
        ],
      },
      render: (_, r) => (r.site ? <Tag color="geekblue">{r.site}</Tag> : <span style={{ color: '#bfbfbf' }}>未归属</span>),
    },
    {
      title: '远程采集器',
      dataIndex: 'agentId',
      search: false,
      width: 135,
      render: (_, r) =>
        r.agentId && r.agentId !== '0' ? (
          <Tag color="purple">{agentNameById[r.agentId] || `Agent #${r.agentId}`}</Tag>
        ) : null,
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 90,
      valueEnum: {
        online: { text: '在线' },
        offline: { text: '离线' },
        unknown: { text: '未知' },
      },
      render: (_, r) => {
        const m = STATUS_META[r.status] || { label: r.status, badge: 'default' as const };
        return <Badge status={m.badge} text={m.label} />;
      },
    },
    {
      title: '角色',
      dataIndex: 'role',
      width: 110,
      valueEnum: Object.fromEntries(Object.entries(ROLE_META).map(([k, v]) => [k, { text: v.label }])),
      render: (_, r) => {
        const m = ROLE_META[r.role] || { label: r.role, color: 'default' };
        return <Tag color={m.color}>{m.label}</Tag>;
      },
    },
    {
      title: '厂商 / 型号',
      dataIndex: 'model',
      search: false,
      render: (_, r) => `${r.vendor || '-'} ${r.model || ''}`.trim(),
    },
    {
      title: 'CPU / 内存 / Ping',
      dataIndex: 'cpuUsage',
      search: false,
      width: 150,
      render: (_, r) =>
        r.managed
          ? `${r.cpuUsage}% / ${r.memUsage}%${r.pingRttMs ? ` · ${r.pingRttMs.toFixed(1)}ms` : ''}`
          : '-',
    },
    { title: '接口', dataIndex: 'interfaceCount', search: false, width: 65 },
    { title: '终端', dataIndex: 'endpointCount', search: false, width: 65 },
    {
      title: '自动轮询',
      dataIndex: 'pollPaused',
      search: false,
      width: 90,
      render: (_, r) =>
        r.managed ? (
          <Switch
            size="small"
            checked={!r.pollPaused}
            loading={togglingPauseId === r.id}
            disabled={!access.canWrite}
            checkedChildren="开"
            unCheckedChildren="停"
            onChange={(checked) => handleTogglePollPaused(r, !checked)}
          />
        ) : (
          '-'
        ),
    },
    {
      title: '操作',
      valueType: 'option',
      width: 175,
      render: (_, r) => [
        <a key="detail" onClick={() => openDetail(r)}>
          详情
        </a>,
        access.canWrite && r.managed && (
          <a key="poll" onClick={() => handlePoll(r)}>
            {pollingId === r.id ? <SyncOutlined spin /> : '轮询'}
          </a>
        ),
        access.canWrite && (
          <a key="edit" onClick={() => setEditing(r)}>
            编辑
          </a>
        ),
        access.canWrite && (
          <Popconfirm
            key="del"
            title="确认删除该设备及其关联数据？"
            onConfirm={async () => {
              await deleteDevice(r.id);
              message.success('已删除');
              actionRef.current?.reload();
            }}
          >
            <a style={{ color: '#ff4d4f' }}>删除</a>
          </Popconfirm>
        ),
      ],
    },
  ];

  const credOptions = creds.map((c) => ({ label: `${c.name} (${c.version})`, value: c.id }));
  const writeCredOptions = writeCreds.map((c) => ({ label: `${c.name} (${c.protocol})`, value: c.id }));
  const agentOptions = agents.map((a) => ({ label: `${a.name} (${a.site || '全局'})`, value: a.id }));
  const siteOptions = sites.map((s) => ({ label: s.name, value: s.name }));

  const ifChartRows = ifMetrics.map((m) => ({
    at: m.at,
    inMbps: Number(m.inBps || 0) / 1e6,
    outMbps: Number(m.outBps || 0) / 1e6,
    util: m.utilizationPct || 0,
    errors: Number(m.inErrors || 0) + Number(m.outErrors || 0),
  }));

  return (
    <PageContainer title="网络设备与无线 AP 台账">
      <Tabs
        items={[
          {
            key: 'devices',
            label: '网络设备台账',
            children: (
              <ProTable<Device>
                actionRef={actionRef}
                rowKey="id"
                columns={columns}
                search={{ labelWidth: 'auto' }}
                toolBarRender={() => [
                  <Button
                    key="export"
                    icon={<DownloadOutlined />}
                    onClick={async () => {
                      const f = lastFilterRef.current;
                      const all = await fetchAllPages((page, pageSize) =>
                        listDevices({ ...f, page, pageSize }),
                      );
                      downloadCsv(
                        `hoptrace-devices-${Date.now()}.csv`,
                        ['名称', '管理IP', '状态', '角色', '站点', '厂商', '型号', '版本', '序列号', 'CPU%', '内存%', '温度', '接入终端数'],
                        all.map((d) => [
                          d.name, d.mgmtIp, d.status, d.role, d.site, d.vendor, d.model, d.osVersion, d.serial,
                          d.cpuUsage, d.memUsage, d.temperature, d.endpointCount,
                        ]),
                      );
                    }}
                  >
                    导出 CSV
                  </Button>,
                  access.canWrite && (
                    <Button key="add" type="primary" icon={<PlusOutlined />} onClick={() => setCreateOpen(true)}>
                      手工添加设备
                    </Button>
                  ),
                ]}
                request={async (params) => {
                  const f = {
                    keyword: params.keyword,
                    status: params.status,
                    role: params.role,
                    site: params.site,
                  };
                  lastFilterRef.current = f;
                  const res = await listDevices({
                    ...f,
                    page: params.current,
                    pageSize: params.pageSize,
                  });
                  return { data: res.items || [], total: Number(res.total || 0), success: true };
                }}
              />
            ),
          },
          {
            key: 'aps',
            label: (
              <Space>
                <WifiOutlined />
                无线 AP 台账 ({aps.length})
              </Space>
            ),
            children: (
              <Card>
                <Table
                  rowKey="id"
                  loading={apLoading}
                  size="small"
                  dataSource={aps}
                  columns={[
                    { title: 'AP 名称', dataIndex: 'name', width: 170 },
                    {
                      title: '状态',
                      dataIndex: 'status',
                      width: 90,
                      render: (s: string) => <Tag color={s === 'online' ? 'success' : 'error'}>{s}</Tag>,
                    },
                    { title: '所属 AC', dataIndex: 'acName', width: 150 },
                    { title: 'IP / MAC', render: (_, r) => `${r.ip || '-'} / ${r.mac}` },
                    { title: '型号 / 序列号', render: (_, r) => `${r.model || '-'} (${r.serial || '-'})` },
                    { title: '在线终端数', dataIndex: 'clientCount', width: 100 },
                    { title: '2.4G / 5G 信道', render: (_, r) => `CH ${r.channel2g || '-'} / CH ${r.channel5g || '-'}` },
                    { title: '站点 / 分组', render: (_, r) => [r.site, r.groupName].filter(Boolean).join(' · ') || '-' },
                  ]}
                />
              </Card>
            ),
          },
        ]}
      />

      <ModalForm
        title="手工添加设备"
        open={createOpen}
        onOpenChange={setCreateOpen}
        modalProps={{ destroyOnHidden: true }}
        onFinish={async (vals) => {
          await createDevice(vals as any);
          message.success('设备已添加并触发首次采集');
          actionRef.current?.reload();
          return true;
        }}
      >
        <ProFormText name="mgmtIp" label="管理 IP" rules={[{ required: true }]} placeholder="例如 10.255.0.1" />
        <ProFormSelect
          name="credentialId"
          label="SNMP 凭据"
          rules={[{ required: true }]}
          options={credOptions}
          placeholder="请选择凭据"
        />
        <ProFormText name="name" label="设备名称（留空自动读取 sysName）" />
        <ProFormDigit name="snmpPort" label="SNMP 端口" initialValue={161} fieldProps={{ precision: 0 }} />
        <ProFormSelect
          name="site"
          label="所属机房 / 办公区"
          allowClear
          showSearch
          options={siteOptions}
          placeholder="请选择机房或办公区"
        />
        <ProFormSelect
          name="agentId"
          label="远程采集器（可选，留空由中心直采）"
          allowClear
          options={agentOptions}
          placeholder="跨分支采集时选择远程 Agent"
        />
        <ProFormSelect
          name="writeCredentialId"
          label="管控写凭据（可选）"
          allowClear
          options={writeCredOptions}
          placeholder="绑定设备专属写凭据"
        />
        <ProFormText name="location" label="物理位置（机柜/楼层）" />
      </ModalForm>

      <ModalForm
        title={`编辑设备: ${editing?.name || editing?.mgmtIp || ''}`}
        open={!!editing}
        onOpenChange={(o) => !o && setEditing(null)}
        modalProps={{ destroyOnHidden: true }}
        initialValues={
          editing
            ? {
                name: editing.name,
                credentialId: editing.credentialId !== '0' ? editing.credentialId : undefined,
                writeCredentialId:
                  editing.writeCredentialId && editing.writeCredentialId !== '0' ? editing.writeCredentialId : undefined,
                agentId: editing.agentId && editing.agentId !== '0' ? editing.agentId : undefined,
                role: editing.roleManual ? editing.role : undefined,
                site: editing.site,
                location: editing.location,
              }
            : undefined
        }
        onFinish={async (vals: any) => {
          if (!editing) return false;
          await updateDevice(editing.id, {
            ...vals,
            writeCredentialId: Number(vals.writeCredentialId || 0),
            writeCredentialSpecified: true,
            agentId: Number(vals.agentId || 0),
            agentSpecified: true,
          });
          message.success('已更新');
          setEditing(null);
          actionRef.current?.reload();
          return true;
        }}
      >
        <ProFormText name="name" label="设备名称" />
        <ProFormSelect name="credentialId" label="SNMP 读凭据" options={credOptions} />
        <ProFormSelect
          name="writeCredentialId"
          label="管控写凭据（SSH / NETCONF / SNMP Set）"
          allowClear
          options={writeCredOptions}
          placeholder="绑定设备专属写凭据"
        />
        <ProFormSelect
          name="agentId"
          label="远程采集器（留空由中心直采）"
          allowClear
          options={agentOptions}
          placeholder="跨分支采集时选择远程 Agent"
        />
        <ProFormSelect
          name="role"
          label="手工指定角色（留空恢复自动判定）"
          allowClear
          options={Object.entries(ROLE_META).map(([k, v]) => ({ label: v.label, value: k }))}
        />
        <ProFormSelect
          name="site"
          label="所属机房 / 办公区"
          allowClear
          showSearch
          options={siteOptions}
        />
        <ProFormText name="location" label="物理位置（机柜/楼层）" />
      </ModalForm>

      <Drawer
        title={detail ? `${detail.name || detail.mgmtIp} (${detail.model || detail.vendor})` : ''}
        width={960}
        open={!!detail}
        onClose={() => setDetail(null)}
      >
        {detail && (
          <Tabs
            items={[
              {
                key: 'interfaces',
                label: `接口面板与 DOM/PoE/STP (${ifaces.length})`,
                children: (
                  <>
                    <Descriptions bordered size="small" column={2} style={{ marginBottom: 16 }}>
                      <Descriptions.Item label="管理 IP">{detail.mgmtIp || '-'}</Descriptions.Item>
                      <Descriptions.Item label="底盘 MAC">{detail.chassisMac || '-'}</Descriptions.Item>
                      <Descriptions.Item label="厂商 / 型号">{`${detail.vendor} ${detail.model}`}</Descriptions.Item>
                      <Descriptions.Item label="系统版本">{detail.osVersion || '-'}</Descriptions.Item>
                      <Descriptions.Item label="序列号">{detail.serial || '-'}</Descriptions.Item>
                      <Descriptions.Item label="运行时长">{fmtUptime(detail.uptimeSeconds)}</Descriptions.Item>
                      <Descriptions.Item label="硬件与 Ping">
                        CPU {detail.cpuUsage}% / 内存 {detail.memUsage}% / 温度 {detail.temperature}°C
                        {detail.pingRttMs ? ` · Ping ${detail.pingRttMs.toFixed(1)}ms` : ''}
                      </Descriptions.Item>
                      <Descriptions.Item label="PoE 供电预算">
                        {detail.poeBudgetW ? `${detail.poeUsedW || 0}W / ${detail.poeBudgetW}W` : '-'}
                      </Descriptions.Item>
                    </Descriptions>

                    <Card size="small" style={{ marginBottom: 16 }}>
                      <DevicePortPanel
                        device={detail}
                        interfaces={ifaces}
                        onBoardsSaved={(updated) => {
                          setDetail(updated);
                          actionRef.current?.reload();
                        }}
                      />
                    </Card>

                    <Table
                      rowKey="id"
                      size="small"
                      loading={ifLoading}
                      pagination={{ pageSize: 15 }}
                      dataSource={ifaces}
                      columns={[
                        { title: '接口名', dataIndex: 'name', width: 150 },
                        {
                          title: '状态 / STP',
                          width: 115,
                          render: (_, it) => (
                            <Space size={4}>
                              <Badge status={it.operStatus === 'up' ? 'success' : 'error'} text={it.operStatus} />
                              {it.stpState && it.stpState !== 'forwarding' && (
                                <Tag color="volcano">{it.stpState}</Tag>
                              )}
                            </Space>
                          ),
                        },
                        {
                          title: '类别',
                          dataIndex: 'kind',
                          width: 95,
                          render: (v: string) => {
                            const m = IF_KIND_META[v] || { label: v, color: 'default' };
                            return <Tag color={m.color}>{m.label}</Tag>;
                          },
                        },
                        {
                          title: '流量 / 利用率',
                          width: 165,
                          render: (_, it) =>
                            Number(it.inBps || 0) > 0 || Number(it.outBps || 0) > 0
                              ? `↓${fmtBps(it.inBps)} / ↑${fmtBps(it.outBps)} (${it.utilizationPct || 0}%)`
                              : '-',
                        },
                        {
                          title: '光模块 DOM / PoE',
                          width: 220,
                          render: (_, it) => {
                            const hasOptical = Boolean(it.opticalPresent);
                            const rxLow = (it.opticalRxDbm || 0) < -20;
                            const tempHigh = (it.opticalTempC || 0) > 70;
                            const domTooltip = hasOptical ? (
                              <div style={{ fontSize: 12, lineHeight: 1.7 }}>
                                <div>收光功率 (Rx)：{it.opticalRxDbm !== undefined ? `${it.opticalRxDbm.toFixed(2)} dBm` : '-'}</div>
                                <div>发光功率 (Tx)：{it.opticalTxDbm ? `${it.opticalTxDbm.toFixed(2)} dBm` : '-'}</div>
                                <div>模块温度：{it.opticalTempC ? `${it.opticalTempC.toFixed(1)} ℃` : '-'}</div>
                                <div>偏置电流：{it.opticalBiasMa ? `${it.opticalBiasMa.toFixed(1)} mA` : '-'}</div>
                                {it.opticalModel && <div>模块型号：{it.opticalModel}</div>}
                                {it.opticalSerial && <div>序列号：{it.opticalSerial}</div>}
                              </div>
                            ) : null;
                            return (
                              <Space size={4} wrap>
                                {hasOptical && (
                                  <Tooltip title={domTooltip}>
                                    <Space size={4} wrap style={{ cursor: 'help' }}>
                                      <Tag color={rxLow ? 'error' : 'cyan'} style={{ marginInlineEnd: 0 }}>
                                        Rx {it.opticalRxDbm?.toFixed(1)}dBm
                                      </Tag>
                                      {it.opticalTxDbm ? (
                                        <Tag color="blue" style={{ marginInlineEnd: 0 }}>
                                          Tx {it.opticalTxDbm.toFixed(1)}dBm
                                        </Tag>
                                      ) : null}
                                      {it.opticalTempC ? (
                                        <Tag color={tempHigh ? 'error' : 'default'} style={{ marginInlineEnd: 0 }}>
                                          {it.opticalTempC.toFixed(0)}℃
                                        </Tag>
                                      ) : null}
                                    </Space>
                                  </Tooltip>
                                )}
                                {it.poePowerW && it.poePowerW > 0 ? (
                                  <Tag color="gold" style={{ marginInlineEnd: 0 }}>
                                    PoE {it.poePowerW.toFixed(1)}W
                                  </Tag>
                                ) : null}
                                {!hasOptical && !(it.poePowerW && it.poePowerW > 0) && '-'}
                              </Space>
                            );
                          },
                        },
                        { title: 'LLDP 邻居', dataIndex: 'neighbor', ellipsis: true, render: (v) => v || '-' },
                        {
                          title: '操作',
                          width: 120,
                          render: (_, it) => (
                            <Space size="small">
                              <a onClick={() => openIfMetrics(it)}>
                                <LineChartOutlined /> 趋势
                              </a>
                              {access.canWrite && it.poePowerW && it.poePowerW > 0 ? (
                                <Popconfirm
                                  title={`确认提交 ${it.name} 远程 PoE 断电重启工单？`}
                                  onConfirm={async () => {
                                    await createControlAction({
                                      action: 'poe_reset',
                                      deviceId: detail.id,
                                      ifIndex: it.ifIndex,
                                      protocol: 'ssh',
                                      reason: `远程重启 PoE 端口 ${it.name}`,
                                    });
                                    message.success('已提交 PoE 重启审批单');
                                  }}
                                >
                                  <a style={{ color: '#fa8c16' }}>PoE重启</a>
                                </Popconfirm>
                              ) : null}
                            </Space>
                          ),
                        },
                      ]}
                    />
                  </>
                ),
              },
              {
                key: 'metrics',
                label: '性能与 Ping 监控曲线',
                children: (
                  <Space direction="vertical" size="large" style={{ width: '100%' }}>
                    <Card size="small">
                      <MetricSparkChart
                        title="CPU / 内存 / 温度历史趋势"
                        data={devMetrics}
                        series={[
                          { key: 'cpuUsage', label: 'CPU', color: '#1677ff', unit: '%' },
                          { key: 'memUsage', label: '内存', color: '#722ed1', unit: '%' },
                          { key: 'temperature', label: '温度', color: '#fa8c16', unit: '°C' },
                        ]}
                      />
                    </Card>
                    <Card size="small">
                      <MetricSparkChart
                        title="ICMP Ping 延迟与丢包率"
                        data={devMetrics}
                        series={[
                          { key: 'pingRttMs', label: 'RTT 延迟', color: '#13c2c2', unit: 'ms' },
                          { key: 'pingLossPct', label: '丢包率', color: '#ff4d4f', unit: '%' },
                        ]}
                      />
                    </Card>
                  </Space>
                ),
              },
              {
                key: 'l3',
                label: `路由表 (${routes.length}) & VRRP (${vrrpList.length})`,
                children: (
                  <Space direction="vertical" size="middle" style={{ width: '100%' }}>
                    {vrrpList.length > 0 && (
                      <Card size="small" title="VRRP / 双机高可用状态">
                        <Table
                          rowKey={(r) => `${r.vrid}-${r.ifIndex}`}
                          size="small"
                          pagination={false}
                          dataSource={vrrpList}
                          columns={[
                            { title: 'VRID', dataIndex: 'vrid', width: 80 },
                            { title: '接口', dataIndex: 'ifName', width: 140 },
                            {
                              title: '状态',
                              dataIndex: 'state',
                              width: 100,
                              render: (s: string) => <Tag color={s === 'master' ? 'success' : 'processing'}>{s}</Tag>,
                            },
                            { title: '虚拟 IP', dataIndex: 'virtualIp', width: 150 },
                            { title: '优先级', dataIndex: 'priority', width: 90 },
                          ]}
                        />
                      </Card>
                    )}
                    <Card size="small" title="三层路由表">
                      <Table
                        rowKey={(r, i) => `${r.destCidr}-${r.nextHop}-${i}`}
                        size="small"
                        pagination={{ pageSize: 15 }}
                        dataSource={routes}
                        columns={[
                          { title: '目标网段', dataIndex: 'destCidr', width: 170 },
                          { title: '下一跳', dataIndex: 'nextHop', width: 150 },
                          { title: '出接口', dataIndex: 'ifName', width: 150 },
                          { title: '协议', dataIndex: 'protocol', width: 100, render: (p: string) => <Tag>{p}</Tag> },
                          { title: '开销 Metric', dataIndex: 'metric', width: 100 },
                        ]}
                      />
                    </Card>
                  </Space>
                ),
              },
            ]}
          />
        )}
      </Drawer>

      <Modal
        title={metricIf ? `接口历史流量与错包：${detail?.name} · ${metricIf.name}` : '接口趋势'}
        open={!!metricIf}
        footer={null}
        width={720}
        onCancel={() => setMetricIf(null)}
      >
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <MetricSparkChart
            title="入/出方向吞吐量 (Mbps)"
            data={ifChartRows}
            series={[
              { key: 'inMbps', label: '入速率', color: '#1677ff', unit: ' Mbps' },
              { key: 'outMbps', label: '出速率', color: '#52c41a', unit: ' Mbps' },
            ]}
          />
          <MetricSparkChart
            title="带宽利用率 (%) 与错包数"
            data={ifChartRows}
            series={[
              { key: 'util', label: '利用率', color: '#fa8c16', unit: '%' },
              { key: 'errors', label: '总错包', color: '#ff4d4f' },
            ]}
          />
        </Space>
      </Modal>
    </PageContainer>
  );
};

export default DevicesPage;
