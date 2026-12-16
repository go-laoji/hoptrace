import {
  ApartmentOutlined,
  ClusterOutlined,
  FireOutlined,
  LaptopOutlined,
  RadarChartOutlined,
  ReloadOutlined,
  SwapOutlined,
} from '@ant-design/icons';
import { PageContainer, ProCard } from '@ant-design/pro-components';
import { history } from '@umijs/max';
import { Alert, Button, Col, Progress, Row, Segmented, Space, Statistic, Table, Tag, Typography } from 'antd';
import React, { useEffect, useMemo, useState } from 'react';
import { type DashboardData, getDashboard, type HotInterface, subscribeLiveEvents } from '@/services/hoptrace';
import { ENDPOINT_TYPE_META, EVENT_META, fmtBps, fmtUnix, IF_KIND_META, ROLE_META } from '../constants';

const DashboardPage: React.FC = () => {
  const [data, setData] = useState<DashboardData | null>(null);
  const [loading, setLoading] = useState(false);
  const [hotSort, setHotSort] = useState<'util' | 'bps'>('util');

  const load = async () => {
    setLoading(true);
    try {
      setData(await getDashboard());
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
    return subscribeLiveEvents(() => {
      load();
    });
  }, []);

  const devTotal = Number(data?.devicesTotal || 0);
  const epTotal = Number(data?.endpointsTotal || 0);

  const hotInterfaces = useMemo(() => {
    const list = [...(data?.hotInterfaces || [])];
    if (hotSort === 'bps') {
      list.sort((a, b) => Number(b.totalBps || 0) - Number(a.totalBps || 0));
    } else {
      list.sort((a, b) => (b.utilizationPct || 0) - (a.utilizationPct || 0) || Number(b.totalBps || 0) - Number(a.totalBps || 0));
    }
    return list;
  }, [data?.hotInterfaces, hotSort]);

  const criticalCount = hotInterfaces.filter((i) => i.level === 'critical').length;
  const warningCount = hotInterfaces.filter((i) => i.level === 'warning').length;

  return (
    <PageContainer
      title="网络总览"
      extra={[
        <Button key="discover" type="primary" icon={<RadarChartOutlined />} onClick={() => history.push('/inventory/discovery')}>
          发起设备发现
        </Button>,
        <Button key="topo" icon={<ApartmentOutlined />} onClick={() => history.push('/network-view/topology')}>
          查看拓扑图
        </Button>,
        <Button key="refresh" icon={<ReloadOutlined />} loading={loading} onClick={load}>
          刷新
        </Button>,
      ]}
    >
      {data && devTotal === 0 && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          message="尚未发现任何网络设备"
          description="请先前往「发现与凭据」创建 SNMP 凭据，并输入种子设备 IP（如模拟器种子 10.255.0.1）启动自动发现。"
          action={
            <Button size="small" type="primary" onClick={() => history.push('/inventory/discovery')}>
              立即配置
            </Button>
          }
        />
      )}

      <Row gutter={[16, 16]}>
        <Col xs={24} sm={12} lg={6}>
          <ProCard hoverable onClick={() => history.push('/inventory/devices')}>
            <Statistic
              title="网络设备（在线 / 总计）"
              prefix={<ClusterOutlined />}
              value={Number(data?.devicesOnline || 0)}
              suffix={`/ ${devTotal}`}
            />
            <div style={{ marginTop: 8, fontSize: 12, color: '#8c8c8c' }}>
              离线 {data?.devicesOffline || 0} · 未纳管占位 {data?.devicesUnmanaged || 0}
            </div>
          </ProCard>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <ProCard hoverable onClick={() => history.push('/network-view/topology')}>
            <Statistic
              title="拓扑逻辑链路"
              prefix={<ApartmentOutlined />}
              value={Number(data?.linksTotal || 0)}
            />
            <div style={{ marginTop: 8, fontSize: 12, color: '#8c8c8c' }}>
              中断 {data?.linksDown || 0} · 陈旧 {data?.linksStale || 0}
            </div>
          </ProCard>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <ProCard hoverable onClick={() => history.push('/inventory/endpoints')}>
            <Statistic
              title="接入终端（在线 / 总计）"
              prefix={<LaptopOutlined />}
              value={Number(data?.endpointsOnline || 0)}
              suffix={`/ ${epTotal}`}
            />
            <div style={{ marginTop: 8, fontSize: 12, color: '#8c8c8c' }}>
              近 24 小时新接入 {data?.endpointsNew24h || 0}
            </div>
          </ProCard>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <ProCard hoverable onClick={() => history.push('/inventory/endpoints')}>
            <Statistic
              title="待确认信任终端"
              value={Number(data?.endpointsUntrusted || 0)}
              valueStyle={{ color: Number(data?.endpointsUntrusted || 0) > 0 ? '#fa8c16' : '#52c41a' }}
            />
            <div style={{ marginTop: 8, fontSize: 12, color: '#8c8c8c' }}>
              可在接入终端页标记为已信任或阻断
            </div>
          </ProCard>
        </Col>
      </Row>

      {/* 高流量 / 高使用率接口监控区域 */}
      <ProCard
        style={{ marginTop: 16 }}
        loading={loading}
        title={
          <Space>
            <FireOutlined style={{ color: criticalCount > 0 ? '#ff4d4f' : warningCount > 0 ? '#fa8c16' : '#1677ff' }} />
            <span>高流量 / 高使用率接口监控</span>
            {criticalCount > 0 && <Tag color="error">高负载 {criticalCount}</Tag>}
            {warningCount > 0 && <Tag color="warning">偏高 {warningCount}</Tag>}
          </Space>
        }
        extra={
          <Segmented
            size="small"
            value={hotSort}
            onChange={(v) => setHotSort(v as 'util' | 'bps')}
            options={[
              { label: '按使用率排序', value: 'util' },
              { label: '按总流量排序', value: 'bps' },
            ]}
          />
        }
      >
        {(criticalCount > 0 || warningCount > 0) && (
          <Alert
            type={criticalCount > 0 ? 'error' : 'warning'}
            showIcon
            style={{ marginBottom: 12 }}
            message={
              criticalCount > 0
                ? `检测到 ${criticalCount} 个高负载接口（使用率 ≥ 80% 或总流量 ≥ 500 Mbps）${warningCount > 0 ? `，另有 ${warningCount} 个偏高负载接口` : ''}`
                : `检测到 ${warningCount} 个流量偏高接口（使用率 ≥ 50% 或总流量 ≥ 100 Mbps），请关注对端设备负载`
            }
          />
        )}
        <Table<HotInterface>
          rowKey={(r) => `${r.deviceId}-${r.ifIndex}`}
          size="small"
          pagination={false}
          locale={{ emptyText: '当前暂无活跃流量接口（需完成至少两轮 SNMP 轮询以计算实时速率）' }}
          dataSource={hotInterfaces}
          columns={[
            {
              title: '负载等级',
              dataIndex: 'level',
              width: 90,
              render: (v: string) =>
                v === 'critical' ? (
                  <Tag color="error">高负载</Tag>
                ) : v === 'warning' ? (
                  <Tag color="warning">偏高</Tag>
                ) : (
                  <Tag color="blue">活跃</Tag>
                ),
            },
            {
              title: '本端设备与接口',
              width: 280,
              render: (_, r) => {
                const speedNum = Number(r.speedMbps || 0);
                const speedLabel = speedNum >= 1000 ? `${speedNum / 1000}G` : speedNum > 0 ? `${speedNum}M` : '';
                return (
                  <Space direction="vertical" size={2}>
                    <Space size={4}>
                      <a onClick={() => history.push('/inventory/devices')} style={{ fontWeight: 500 }}>
                        {r.deviceName || r.deviceIp}
                      </a>
                      {r.kind && (
                        <Tag color={IF_KIND_META[r.kind]?.color || 'default'} style={{ marginRight: 0 }}>
                          {IF_KIND_META[r.kind]?.label || r.kind}
                        </Tag>
                      )}
                    </Space>
                    <Space size={6} style={{ fontSize: 12, color: '#64748b' }}>
                      <code>{r.ifName}</code>
                      {speedLabel && <span>{speedLabel}</span>}
                    </Space>
                  </Space>
                );
              },
            },
            {
              title: '连接两端（对端定位）',
              width: 300,
              render: (_, r) => {
                if (!r.peerName) {
                  return <Typography.Text type="secondary">未关联到对端设备/终端</Typography.Text>;
                }
                const peerTag =
                  r.peerKind === 'device'
                    ? { label: '网络设备', color: 'geekblue' }
                    : r.peerKind === 'endpoint'
                      ? { label: '接入终端', color: 'purple' }
                      : { label: 'LLDP 邻居', color: 'cyan' };
                return (
                  <Space direction="vertical" size={2}>
                    <Space size={4}>
                      <SwapOutlined style={{ color: '#0284c7' }} />
                      <Tag color={peerTag.color} style={{ marginRight: 0 }}>
                        {peerTag.label}
                      </Tag>
                      <Typography.Text strong>{r.peerName}</Typography.Text>
                    </Space>
                    {r.peerPort && (
                      <Typography.Text type="secondary" style={{ fontSize: 12, paddingLeft: 18 }}>
                        对端端口/IP: <code>{r.peerPort}</code>
                      </Typography.Text>
                    )}
                  </Space>
                );
              },
            },
            {
              title: '带宽使用率',
              dataIndex: 'utilizationPct',
              width: 160,
              render: (v: number) => {
                const pct = Number((v || 0).toFixed(1));
                const color = pct >= 80 ? '#ff4d4f' : pct >= 50 ? '#fa8c16' : '#1677ff';
                return <Progress percent={Math.min(100, pct)} size="small" strokeColor={color} format={() => `${pct}%`} />;
              },
            },
            {
              title: '实时流量（入 / 出 / 合计）',
              width: 220,
              render: (_, r) => (
                <Space direction="vertical" size={0} style={{ fontSize: 12 }}>
                  <Typography.Text strong>{fmtBps(r.totalBps)}</Typography.Text>
                  <Typography.Text type="secondary">
                    ↓{fmtBps(r.inBps)} / ↑{fmtBps(r.outBps)}
                  </Typography.Text>
                </Space>
              ),
            },
            {
              title: '错包',
              width: 90,
              render: (_, r) =>
                Number(r.inErrors || 0) > 0 || Number(r.outErrors || 0) > 0 ? (
                  <Tag color="error">{`${r.inErrors || 0}/${r.outErrors || 0}`}</Tag>
                ) : (
                  <span style={{ color: '#8c8c8c' }}>0</span>
                ),
            },
          ]}
        />
      </ProCard>

      <Row gutter={[16, 16]} style={{ marginTop: 16 }}>
        <Col xs={24} lg={12}>
          <ProCard title="设备角色分布" loading={loading}>
            <Space direction="vertical" style={{ width: '100%' }}>
              {(data?.devicesByRole || []).map((kv) => {
                const meta = ROLE_META[kv.name] || { label: kv.name || '未知', color: 'default' };
                const val = Number(kv.value || 0);
                const pct = devTotal > 0 ? Math.round((val / devTotal) * 100) : 0;
                return (
                  <div key={kv.name} style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                    <Tag color={meta.color} style={{ width: 92, textAlign: 'center' }}>
                      {meta.label}
                    </Tag>
                    <Progress percent={pct} size="small" style={{ flex: 1, marginBottom: 0 }} format={() => `${val} 台`} />
                  </div>
                );
              })}
              {(!data?.devicesByRole || data.devicesByRole.length === 0) && (
                <span style={{ color: '#8c8c8c' }}>暂无数据</span>
              )}
            </Space>
          </ProCard>
        </Col>
        <Col xs={24} lg={12}>
          <ProCard title="接入终端类型分布" loading={loading}>
            <Space direction="vertical" style={{ width: '100%' }}>
              {(data?.endpointsByType || []).map((kv) => {
                const meta = ENDPOINT_TYPE_META[kv.name] || { label: kv.name || '未知', color: 'default' };
                const val = Number(kv.value || 0);
                const pct = epTotal > 0 ? Math.round((val / epTotal) * 100) : 0;
                return (
                  <div key={kv.name} style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                    <Tag color={meta.color} style={{ width: 108, textAlign: 'center' }}>
                      {meta.label}
                    </Tag>
                    <Progress percent={pct} size="small" style={{ flex: 1, marginBottom: 0 }} format={() => `${val} 个`} />
                  </div>
                );
              })}
              {(!data?.endpointsByType || data.endpointsByType.length === 0) && (
                <span style={{ color: '#8c8c8c' }}>暂无数据</span>
              )}
            </Space>
          </ProCard>
        </Col>
      </Row>

      <ProCard title="最近终端动态" style={{ marginTop: 16 }} loading={loading}>
        <Table
          rowKey="id"
          size="small"
          pagination={false}
          dataSource={data?.recentEvents || []}
          columns={[
            {
              title: '事件',
              dataIndex: 'type',
              width: 120,
              render: (v: string) => {
                const m = EVENT_META[v] || { label: v, color: 'default' };
                return <Tag color={m.color}>{m.label}</Tag>;
              },
            },
            { title: 'MAC', dataIndex: 'mac', width: 160 },
            { title: 'IP', dataIndex: 'ip', width: 140, render: (v) => v || '-' },
            { title: '终端名称', dataIndex: 'name', width: 160, render: (v) => v || '-' },
            { title: '详情', dataIndex: 'detail' },
            { title: '时间', dataIndex: 'at', width: 170, render: fmtUnix },
          ]}
        />
      </ProCard>
    </PageContainer>
  );
};

export default DashboardPage;
