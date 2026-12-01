import {
  DeleteOutlined,
  DownloadOutlined,
  FileDoneOutlined,
  PrinterOutlined,
  ReloadOutlined,
} from '@ant-design/icons';
import { PageContainer } from '@ant-design/pro-components';
import { useAccess } from '@umijs/max';
import {
  Button,
  Card,
  Col,
  Descriptions,
  Drawer,
  Form,
  Input,
  Modal,
  Popconfirm,
  Progress,
  Row,
  Select,
  Space,
  Statistic,
  Table,
  Tag,
  Typography,
  message,
} from 'antd';
import dayjs from 'dayjs';
import React, { useEffect, useState } from 'react';
import {
  deleteReport,
  generateReport,
  getReport,
  type InspectionReport,
  listReports,
  listSites,
  type Site,
} from '@/services/hoptrace';
import { fmtBps } from '../constants';

const ReportsPage: React.FC = () => {
  const access = useAccess();
  const [items, setItems] = useState<InspectionReport[]>([]);
  const [sites, setSites] = useState<Site[]>([]);
  const [loading, setLoading] = useState(false);
  const [genOpen, setGenOpen] = useState(false);
  const [generating, setGenerating] = useState(false);
  const [active, setActive] = useState<InspectionReport | null>(null);
  const [form] = Form.useForm();

  const load = async () => {
    setLoading(true);
    try {
      const [rRes, sRes] = await Promise.all([listReports({ page: 1, pageSize: 50 }), listSites()]);
      setItems(rRes.items || []);
      setSites(sRes.items || []);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  const handleGenerate = async () => {
    const v = await form.validateFields();
    setGenerating(true);
    try {
      const rep = await generateReport({ title: v.title, site: v.site || '', period: v.period || 'instant' });
      message.success(`巡检报告已生成，健康评分 ${rep.healthScore} 分`);
      setGenOpen(false);
      setActive(rep);
      load();
    } finally {
      setGenerating(false);
    }
  };

  const downloadFile = (filename: string, content: string, mime: string) => {
    const blob = new Blob([content], { type: mime });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    a.click();
    URL.revokeObjectURL(url);
  };

  const printReport = (rep: InspectionReport) => {
    const win = window.open('', '_blank', 'width=960,height=760');
    if (!win) return;
    const riskRows = (rep.risks || [])
      .map(
        (r) =>
          `<tr><td>${r.severity.toUpperCase()}</td><td>${r.category}</td><td>${r.target}</td><td>${r.detail}</td><td>${r.suggestion}</td></tr>`,
      )
      .join('');
    win.document.write(`<!doctype html><html><head><meta charset="utf-8"><title>${rep.title}</title>
      <style>body{font-family:-apple-system,BlinkMacSystemFont,"PingFang SC",sans-serif;padding:24px;color:#222}
      h1{border-bottom:2px solid #1677ff;padding-bottom:8px}table{width:100%;border-collapse:collapse;margin:12px 0}
      th,td{border:1px solid #d9d9d9;padding:6px 10px;text-align:left;font-size:13px}th{background:#fafafa}</style></head>
      <body><h1>${rep.title}</h1><p>${rep.summary}</p>
      <p><b>健康评分：</b>${rep.healthScore} / 100 &nbsp;|&nbsp; <b>站点：</b>${rep.site || '全网'} &nbsp;|&nbsp; <b>生成人：</b>${rep.createdBy}</p>
      <h2>风险项与整改建议</h2>${
        riskRows
          ? `<table><thead><tr><th>级别</th><th>分类</th><th>对象</th><th>详情</th><th>建议</th></tr></thead><tbody>${riskRows}</tbody></table>`
          : '<p>当前未发现显著网络风险。</p>'
      }
      <script>window.onload=function(){window.print();}</script></body></html>`);
    win.document.close();
  };

  return (
    <PageContainer
      title="一键网络健康巡检报告"
      subTitle="自动汇总设备在线率、光衰/PoE、高负载端口 TopN、单点故障风险、IP 冲突与近期配置变更，支持导出与打印 PDF"
      extra={
        <Space>
          <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>
            刷新
          </Button>
          {access.canWrite && (
            <Button
              type="primary"
              icon={<FileDoneOutlined />}
              onClick={() => {
                form.resetFields();
                form.setFieldsValue({ period: 'instant' });
                setGenOpen(true);
              }}
            >
              一键生成巡检报告
            </Button>
          )}
        </Space>
      }
    >
      <Card>
        <Table
          rowKey="id"
          loading={loading}
          dataSource={items}
          size="middle"
          columns={[
            {
              title: '报告标题',
              dataIndex: 'title',
              render: (v: string, r) => (
                <a
                  onClick={async () => {
                    const full = await getReport(r.id);
                    setActive(full);
                  }}
                >
                  {v}
                </a>
              ),
            },
            { title: '范围', dataIndex: 'site', width: 120, render: (v: string) => v || '全网' },
            {
              title: '健康评分',
              dataIndex: 'healthScore',
              width: 140,
              render: (s: number) => (
                <Progress
                  percent={s}
                  size="small"
                  status={s >= 85 ? 'success' : s >= 60 ? 'normal' : 'exception'}
                />
              ),
            },
            {
              title: '设备(在线/总)',
              width: 120,
              render: (_, r) => `${r.devicesOnline} / ${r.devicesTotal}`,
            },
            {
              title: '未恢复告警 / 冲突',
              width: 140,
              render: (_, r) => (
                <Space size={4}>
                  <Tag color={Number(r.openAlerts) > 0 ? 'warning' : 'success'}>{r.openAlerts} 告警</Tag>
                  {Number(r.ipConflicts) > 0 && <Tag color="error">{r.ipConflicts} 冲突</Tag>}
                </Space>
              ),
            },
            { title: '创建人', dataIndex: 'createdBy', width: 100 },
            {
              title: '生成时间',
              dataIndex: 'createdAt',
              width: 165,
              render: (v: string) => dayjs(Number(v) * 1000).format('YYYY-MM-DD HH:mm:ss'),
            },
            {
              title: '操作',
              width: 180,
              render: (_, r) => (
                <Space size="small">
                  <Button
                    size="small"
                    onClick={async () => {
                      const full = await getReport(r.id);
                      setActive(full);
                    }}
                  >
                    查看
                  </Button>
                  <Button
                    size="small"
                    icon={<PrinterOutlined />}
                    onClick={async () => {
                      const full = await getReport(r.id);
                      printReport(full);
                    }}
                  >
                    打印
                  </Button>
                  {access.isAdmin && (
                    <Popconfirm
                      title="确认删除该巡检报告？"
                      onConfirm={async () => {
                        await deleteReport(r.id);
                        message.success('已删除');
                        load();
                      }}
                    >
                      <Button size="small" danger icon={<DeleteOutlined />} />
                    </Popconfirm>
                  )}
                </Space>
              ),
            },
          ]}
        />
      </Card>

      <Modal
        title="生成网络健康巡检报告"
        open={genOpen}
        confirmLoading={generating}
        onCancel={() => setGenOpen(false)}
        onOk={handleGenerate}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="title" label="报告标题（留空自动命名）">
            <Input placeholder="例如：2026年Q4核心机房健康巡检报告" />
          </Form.Item>
          <Form.Item name="site" label="巡检站点（留空为全网）">
            <Select
              allowClear
              placeholder="全网所有站点"
              options={sites.map((s) => ({ label: s.name, value: s.name }))}
            />
          </Form.Item>
          <Form.Item name="period" label="报告类型">
            <Select
              options={[
                { label: '即时巡检 (instant)', value: 'instant' },
                { label: '日报 (daily)', value: 'daily' },
                { label: '周报 (weekly)', value: 'weekly' },
                { label: '月报 (monthly)', value: 'monthly' },
              ]}
            />
          </Form.Item>
        </Form>
      </Modal>

      <Drawer
        title={active?.title || '巡检报告详情'}
        width={820}
        open={!!active}
        onClose={() => setActive(null)}
        extra={
          active && (
            <Space>
              <Button
                icon={<DownloadOutlined />}
                onClick={() => downloadFile(`${active.title}.md`, active.contentMarkdown || '', 'text/markdown;charset=utf-8')}
              >
                导出 Markdown
              </Button>
              <Button
                icon={<DownloadOutlined />}
                onClick={() => downloadFile(`${active.title}.json`, JSON.stringify(active, null, 2), 'application/json')}
              >
                导出 JSON
              </Button>
              <Button type="primary" icon={<PrinterOutlined />} onClick={() => printReport(active)}>
                打印 / 另存 PDF
              </Button>
            </Space>
          )
        }
      >
        {active && (
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Row gutter={12}>
              <Col span={6}>
                <Card size="small">
                  <Statistic
                    title="综合健康评分"
                    value={active.healthScore}
                    suffix="/ 100"
                    valueStyle={{ color: active.healthScore >= 85 ? '#52c41a' : active.healthScore >= 60 ? '#faad14' : '#ff4d4f' }}
                  />
                </Card>
              </Col>
              <Col span={6}>
                <Card size="small">
                  <Statistic title="在线设备" value={`${active.devicesOnline} / ${active.devicesTotal}`} />
                </Card>
              </Col>
              <Col span={6}>
                <Card size="small">
                  <Statistic title="未恢复告警" value={active.openAlerts} valueStyle={{ color: Number(active.openAlerts) > 0 ? '#faad14' : undefined }} />
                </Card>
              </Col>
              <Col span={6}>
                <Card size="small">
                  <Statistic title="近7天配置变更" value={active.backupChanges7d} />
                </Card>
              </Col>
            </Row>

            <Descriptions bordered size="small" column={2}>
              <Descriptions.Item label="巡检范围">{active.site || '全网'}</Descriptions.Item>
              <Descriptions.Item label="生成人">{active.createdBy}</Descriptions.Item>
              <Descriptions.Item label="IP 冲突 / 合规违例">{`${active.ipConflicts} / ${active.bindingViolations}`}</Descriptions.Item>
              <Descriptions.Item label="光衰异常端口">{active.opticalWarnings}</Descriptions.Item>
              <Descriptions.Item label="巡检摘要" span={2}>
                {active.summary}
              </Descriptions.Item>
            </Descriptions>

            <Typography.Title level={5} style={{ marginBottom: 0 }}>
              风险项与整改建议 ({active.risks?.length || 0})
            </Typography.Title>
            <Table
              rowKey={(_, i) => String(i)}
              size="small"
              pagination={false}
              dataSource={active.risks || []}
              columns={[
                {
                  title: '级别',
                  dataIndex: 'severity',
                  width: 85,
                  render: (s: string) => <Tag color={s === 'critical' ? 'error' : s === 'warning' ? 'warning' : 'default'}>{s}</Tag>,
                },
                { title: '分类', dataIndex: 'category', width: 85, render: (c: string) => <Tag>{c}</Tag> },
                { title: '对象', dataIndex: 'target', width: 150 },
                { title: '问题描述', dataIndex: 'detail' },
                { title: '整改建议', dataIndex: 'suggestion' },
              ]}
            />

            {(active.topInterfaces?.length || 0) > 0 && (
              <>
                <Typography.Title level={5} style={{ marginBottom: 0 }}>
                  高负载接口 Top {active.topInterfaces.length}
                </Typography.Title>
                <Table
                  rowKey={(r) => `${r.deviceId}-${r.ifIndex}`}
                  size="small"
                  pagination={false}
                  dataSource={active.topInterfaces}
                  columns={[
                    { title: '设备', dataIndex: 'deviceName', width: 140 },
                    { title: '接口', dataIndex: 'ifName', width: 130 },
                    { title: '利用率', dataIndex: 'utilizationPct', width: 90, render: (v: number) => `${v.toFixed(1)}%` },
                    { title: '入/出速率', render: (_, r) => `${fmtBps(r.inBps)} / ${fmtBps(r.outBps)}` },
                    { title: '错包(In/Out)', render: (_, r) => `${r.inErrors} / ${r.outErrors}` },
                  ]}
                />
              </>
            )}
          </Space>
        )}
      </Drawer>
    </PageContainer>
  );
};

export default ReportsPage;
