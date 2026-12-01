import { BellOutlined, CheckOutlined, ClockCircleOutlined, PlusOutlined, SendOutlined } from '@ant-design/icons';
import {
  type ActionType,
  PageContainer,
  ProCard,
  type ProColumns,
  ProTable,
} from '@ant-design/pro-components';
import { useAccess } from '@umijs/max';
import {
  Button,
  DatePicker,
  Form,
  Input,
  InputNumber,
  Modal,
  message,
  Popconfirm,
  Select,
  Space,
  Switch,
  Table,
  Tabs,
  Tag,
} from 'antd';
import dayjs from 'dayjs';
import React, { useEffect, useRef, useState } from 'react';
import {
  ackAlert,
  type AlertChannel,
  type AlertItem,
  deleteAlertChannel,
  deleteMaintenanceWindow,
  listAlertChannels,
  listAlerts,
  listMaintenanceWindows,
  listSites,
  listSyslogs,
  type MaintenanceWindow,
  resolveAlert,
  saveAlertChannel,
  saveMaintenanceWindow,
  type Site,
  type SyslogEntry,
  testAlertChannel,
} from '@/services/hoptrace';
import { fmtUnix } from '../constants';

const SEV_COLOR: Record<string, string> = {
  critical: 'error',
  warning: 'warning',
  info: 'processing',
};

const KIND_LABEL: Record<string, string> = {
  device_offline: '设备离线',
  link_down: '链路中断',
  new_endpoint: '新终端接入',
  endpoint_moved: '终端漂移',
  ip_conflict: 'IP 冲突',
  suspect_hub: '疑似私接',
  optical_low_power: '光衰异常',
  syslog_security: 'Syslog 安全事件',
};

const CHANNEL_LABEL: Record<string, string> = {
  wecom: '企业微信',
  dingtalk: '钉钉',
  feishu: '飞书',
  smtp: 'SMTP 邮件',
  webhook: '通用 Webhook',
};

const AlertsPage: React.FC = () => {
  const access = useAccess();
  const alertRef = useRef<ActionType>(null);
  const [channels, setChannels] = useState<AlertChannel[]>([]);
  const [windows, setWindows] = useState<MaintenanceWindow[]>([]);
  const [sites, setSites] = useState<Site[]>([]);
  const [chOpen, setChOpen] = useState(false);
  const [editingCh, setEditingCh] = useState<AlertChannel | null>(null);
  const [mwOpen, setMwOpen] = useState(false);
  const [chForm] = Form.useForm();
  const [mwForm] = Form.useForm();
  const chKind = Form.useWatch('kind', chForm);

  const loadChannels = async () => {
    const [chRes, mwRes, sRes] = await Promise.all([
      listAlertChannels(),
      listMaintenanceWindows(),
      listSites(),
    ]);
    setChannels(chRes.items || []);
    setWindows(mwRes.items || []);
    setSites(sRes.items || []);
  };

  useEffect(() => {
    loadChannels().catch(() => {});
  }, []);

  const alertCols: ProColumns<AlertItem>[] = [
    {
      title: '级别',
      dataIndex: 'severity',
      width: 90,
      valueEnum: { critical: { text: '严重' }, warning: { text: '告警' }, info: { text: '提示' } },
      render: (_, r) => <Tag color={SEV_COLOR[r.severity] || 'default'}>{r.severity.toUpperCase()}</Tag>,
    },
    {
      title: '类型',
      dataIndex: 'kind',
      width: 135,
      valueEnum: Object.fromEntries(Object.entries(KIND_LABEL).map(([k, v]) => [k, { text: v }])),
      render: (_, r) => <Tag>{KIND_LABEL[r.kind] || r.kind}</Tag>,
    },
    {
      title: '标题',
      dataIndex: 'title',
      search: false,
      width: 240,
      render: (_, r) => (
        <Space size={4}>
          <span>{r.title}</span>
          {r.suppressed && <Tag color="default">已静默/抑制</Tag>}
        </Space>
      ),
    },
    { title: '详情', dataIndex: 'message', search: false, ellipsis: true },
    {
      title: '状态',
      dataIndex: 'status',
      width: 95,
      valueEnum: { open: { text: '未处理' }, acked: { text: '已确认' }, resolved: { text: '已解决' } },
      render: (_, r) => (
        <Tag color={r.status === 'open' ? 'red' : r.status === 'acked' ? 'orange' : 'green'}>
          {r.status === 'open' ? '未处理' : r.status === 'acked' ? '已确认' : '已解决'}
        </Tag>
      ),
    },
    { title: '时间', dataIndex: 'updatedAt', search: false, width: 165, render: (_, r) => fmtUnix(r.updatedAt) },
    {
      title: '操作',
      valueType: 'option',
      width: 130,
      render: (_, r) =>
        access.canWrite
          ? [
              r.status === 'open' && (
                <a
                  key="ack"
                  onClick={async () => {
                    await ackAlert(r.id);
                    message.success('已确认告警');
                    alertRef.current?.reload();
                  }}
                >
                  确认
                </a>
              ),
              r.status !== 'resolved' && (
                <a
                  key="resolve"
                  style={{ color: '#52c41a' }}
                  onClick={async () => {
                    await resolveAlert(r.id);
                    message.success('已标记解决');
                    alertRef.current?.reload();
                  }}
                >
                  <CheckOutlined /> 解决
                </a>
              ),
            ]
          : [],
    },
  ];

  const syslogCols: ProColumns<SyslogEntry>[] = [
    { title: '关键词', dataIndex: 'keyword', hideInTable: true, fieldProps: { placeholder: '消息 / 标签 / 设备名 / IP' } },
    {
      title: '级别',
      dataIndex: 'severity',
      search: false,
      width: 80,
      render: (v) => <Tag color={Number(v) <= 3 ? 'red' : Number(v) === 4 ? 'orange' : 'blue'}>Sev {String(v)}</Tag>,
    },
    { title: '来源设备', dataIndex: 'deviceName', search: false, width: 160, render: (_, r) => r.deviceName || r.sourceIp },
    { title: '标签', dataIndex: 'tag', search: false, width: 200, ellipsis: true, render: (v) => v || '-' },
    { title: '日志内容', dataIndex: 'message', search: false, ellipsis: true },
    { title: '接收时间', dataIndex: 'receivedAt', search: false, width: 165, render: (_, r) => fmtUnix(r.receivedAt) },
  ];

  return (
    <PageContainer title="告警中心、静默窗口与设备日志">
      <Tabs
        items={[
          {
            key: 'alerts',
            label: (
              <Space>
                <BellOutlined />
                实时告警
              </Space>
            ),
            children: (
              <ProTable<AlertItem>
                actionRef={alertRef}
                rowKey="id"
                columns={alertCols}
                search={{ labelWidth: 'auto' }}
                request={async (params) => {
                  const res = await listAlerts({
                    status: params.status,
                    severity: params.severity,
                    kind: params.kind,
                    page: params.current,
                    pageSize: params.pageSize,
                  });
                  return { data: res.items || [], total: Number(res.total || 0), success: true };
                }}
              />
            ),
          },
          {
            key: 'channels',
            label: `通知渠道 (${channels.length})`,
            children: (
              <ProCard
                extra={
                  access.isAdmin && (
                    <Button
                      type="primary"
                      size="small"
                      icon={<PlusOutlined />}
                      onClick={() => {
                        setEditingCh(null);
                        chForm.resetFields();
                        chForm.setFieldsValue({ kind: 'wecom', enabled: true, smtpPort: 465, smtpTls: true });
                        setChOpen(true);
                      }}
                    >
                      新增通知渠道
                    </Button>
                  )
                }
              >
                <Table
                  rowKey="id"
                  size="small"
                  pagination={false}
                  dataSource={channels}
                  columns={[
                    { title: '名称', dataIndex: 'name', width: 150 },
                    {
                      title: '平台',
                      dataIndex: 'kind',
                      width: 110,
                      render: (v: string) => <Tag color="blue">{CHANNEL_LABEL[v] || v}</Tag>,
                    },
                    {
                      title: '目标地址 / SMTP',
                      ellipsis: true,
                      render: (_, r) => (r.kind === 'smtp' ? `${r.smtpHost}:${r.smtpPort} -> ${(r.smtpTo || []).join(',')}` : r.webhookUrl),
                    },
                    {
                      title: '启停',
                      dataIndex: 'enabled',
                      width: 90,
                      render: (v: boolean, r) => (
                        <Switch
                          size="small"
                          checked={v}
                          disabled={!access.isAdmin}
                          onChange={async (checked) => {
                            await saveAlertChannel({ ...r, id: Number(r.id), enabled: checked });
                            message.success(checked ? '已启用渠道' : '已停用渠道');
                            loadChannels();
                          }}
                        />
                      ),
                    },
                    {
                      title: '操作',
                      width: 180,
                      render: (_, r) =>
                        access.isAdmin ? (
                          <Space>
                            <a
                              onClick={() => {
                                setEditingCh(r);
                                chForm.setFieldsValue({
                                  ...r,
                                  smtpToText: (r.smtpTo || []).join(', '),
                                });
                                setChOpen(true);
                              }}
                            >
                              编辑
                            </a>
                            <a
                              onClick={async () => {
                                const res = await testAlertChannel(r.id);
                                if (res.ok) message.success('测试推送成功: ' + res.detail);
                                else message.error('测试推送失败: ' + res.detail);
                              }}
                            >
                              <SendOutlined /> 测试
                            </a>
                            <Popconfirm
                              title="确认删除该通知渠道？"
                              onConfirm={async () => {
                                await deleteAlertChannel(r.id);
                                message.success('已删除');
                                loadChannels();
                              }}
                            >
                              <a style={{ color: '#ff4d4f' }}>删除</a>
                            </Popconfirm>
                          </Space>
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
            key: 'maintenance',
            label: (
              <Space>
                <ClockCircleOutlined />
                维护静默窗口 ({windows.length})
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
                        mwForm.resetFields();
                        mwForm.setFieldsValue({
                          enabled: true,
                          range: [dayjs(), dayjs().add(2, 'hour')],
                        });
                        setMwOpen(true);
                      }}
                    >
                      新增维护窗口
                    </Button>
                  )
                }
              >
                <Table
                  rowKey="id"
                  size="small"
                  pagination={false}
                  dataSource={windows}
                  columns={[
                    { title: '窗口名称', dataIndex: 'name', width: 180 },
                    { title: '静默范围', dataIndex: 'site', width: 120, render: (v: string) => v || '全局' },
                    {
                      title: '生效时段',
                      render: (_, r) => `${fmtUnix(r.startAt)} ~ ${fmtUnix(r.endAt)}`,
                    },
                    { title: '变更原因', dataIndex: 'reason', ellipsis: true },
                    {
                      title: '状态',
                      dataIndex: 'enabled',
                      width: 85,
                      render: (v: boolean) => <Tag color={v ? 'processing' : 'default'}>{v ? '生效中' : '停用'}</Tag>,
                    },
                    {
                      title: '操作',
                      width: 90,
                      render: (_, r) =>
                        access.canWrite ? (
                          <Popconfirm
                            title="确认删除该维护窗口？"
                            onConfirm={async () => {
                              await deleteMaintenanceWindow(r.id);
                              message.success('已删除');
                              loadChannels();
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
            key: 'syslogs',
            label: '设备 Syslog 日志（UDP 1514）',
            children: (
              <ProTable<SyslogEntry>
                rowKey="id"
                columns={syslogCols}
                search={{ labelWidth: 'auto' }}
                request={async (params) => {
                  const res = await listSyslogs({
                    keyword: params.keyword,
                    page: params.current,
                    pageSize: params.pageSize,
                  });
                  return { data: res.items || [], total: Number(res.total || 0), success: true };
                }}
              />
            ),
          },
        ]}
      />

      <Modal
        title={editingCh ? `编辑通知渠道：${editingCh.name}` : '新增告警通知渠道'}
        open={chOpen}
        onCancel={() => setChOpen(false)}
        onOk={async () => {
          const v = await chForm.validateFields();
          const payload: Record<string, any> = {
            ...v,
            id: editingCh ? Number(editingCh.id) : 0,
          };
          if (v.kind === 'smtp' && v.smtpToText) {
            payload.smtpTo = String(v.smtpToText)
              .split(/[,;\s]+/)
              .map((s) => s.trim())
              .filter(Boolean);
          }
          delete payload.smtpToText;
          await saveAlertChannel(payload);
          message.success('通知渠道已保存');
          setChOpen(false);
          loadChannels();
        }}
      >
        <Form form={chForm} layout="vertical">
          <Form.Item name="name" label="渠道名称" rules={[{ required: true }]}>
            <Input placeholder="如：网络运维告警群" />
          </Form.Item>
          <Form.Item name="kind" label="平台类型" rules={[{ required: true }]}>
            <Select
              options={[
                { label: '企业微信机器人 (WeCom)', value: 'wecom' },
                { label: '钉钉群机器人 (DingTalk · 支持加签)', value: 'dingtalk' },
                { label: '飞书群机器人 (Feishu · 支持加签)', value: 'feishu' },
                { label: 'SMTP 邮件通知', value: 'smtp' },
                { label: '通用 JSON Webhook', value: 'webhook' },
              ]}
            />
          </Form.Item>
          {chKind === 'smtp' ? (
            <>
              <Form.Item name="smtpHost" label="SMTP 服务器" rules={[{ required: true }]}>
                <Input placeholder="smtp.exmail.qq.com" />
              </Form.Item>
              <Space style={{ width: '100%' }}>
                <Form.Item name="smtpPort" label="端口" style={{ width: 120 }}>
                  <InputNumber min={1} max={65535} style={{ width: '100%' }} />
                </Form.Item>
                <Form.Item name="smtpTls" label="启用 TLS" valuePropName="checked">
                  <Switch />
                </Form.Item>
              </Space>
              <Form.Item name="smtpUsername" label="发件账号">
                <Input />
              </Form.Item>
              <Form.Item name="smtpPassword" label="授权码/密码（留空保持原密码）">
                <Input.Password />
              </Form.Item>
              <Form.Item name="smtpFrom" label="发件人地址">
                <Input placeholder="noc@example.com" />
              </Form.Item>
              <Form.Item name="smtpToText" label="收件人列表（逗号分隔）" rules={[{ required: true }]}>
                <Input placeholder="ops1@example.com, ops2@example.com" />
              </Form.Item>
            </>
          ) : (
            <>
              <Form.Item name="webhookUrl" label="Webhook URL" rules={[{ required: true }]}>
                <Input placeholder="https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..." />
              </Form.Item>
              <Form.Item name="secret" label="加签密钥 Secret（钉钉/飞书可选，留空保持原密钥）">
                <Input.Password placeholder="SEC..." />
              </Form.Item>
            </>
          )}
          <Form.Item name="kinds" label="订阅告警类型（留空订阅全部）">
            <Select
              mode="multiple"
              allowClear
              options={Object.entries(KIND_LABEL).map(([k, v]) => ({ label: v, value: k }))}
            />
          </Form.Item>
          <Form.Item name="enabled" label="启用推送" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="新增维护静默窗口"
        open={mwOpen}
        onCancel={() => setMwOpen(false)}
        onOk={async () => {
          const v = await mwForm.validateFields();
          const [start, end] = v.range || [];
          await saveMaintenanceWindow({
            name: v.name,
            site: v.site || '',
            startAt: start ? Math.floor(start.valueOf() / 1000) : Math.floor(Date.now() / 1000),
            endAt: end ? Math.floor(end.valueOf() / 1000) : Math.floor(Date.now() / 1000) + 7200,
            reason: v.reason || '',
            enabled: v.enabled ?? true,
          });
          message.success('维护静默窗口已创建');
          setMwOpen(false);
          loadChannels();
        }}
      >
        <Form form={mwForm} layout="vertical">
          <Form.Item name="name" label="窗口名称" rules={[{ required: true }]}>
            <Input placeholder="如：核心交换机夜间割接窗口" />
          </Form.Item>
          <Form.Item name="site" label="作用站点（留空表示全网静默）">
            <Select allowClear options={sites.map((s) => ({ label: s.name, value: s.name }))} />
          </Form.Item>
          <Form.Item name="range" label="静默时间段" rules={[{ required: true }]}>
            <DatePicker.RangePicker showTime style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="reason" label="变更单号 / 原因">
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item name="enabled" label="启用" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </PageContainer>
  );
};

export default AlertsPage;
