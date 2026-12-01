import {
  CloudServerOutlined,
  CopyOutlined,
  DeleteOutlined,
  KeyOutlined,
  PlusOutlined,
  ReloadOutlined,
} from '@ant-design/icons';
import { PageContainer } from '@ant-design/pro-components';
import { useAccess } from '@umijs/max';
import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Modal,
  Popconfirm,
  Select,
  Space,
  Switch,
  Table,
  Tabs,
  Tag,
  Typography,
  message,
} from 'antd';
import dayjs from 'dayjs';
import React, { useEffect, useState } from 'react';
import {
  type AgentItem,
  type AgentTaskItem,
  createAgent,
  deleteAgent,
  listAgents,
  listAgentTasks,
  listSites,
  rotateAgentToken,
  type Site,
  updateAgent,
} from '@/services/hoptrace';

const AgentsPage: React.FC = () => {
  const access = useAccess();
  const [agents, setAgents] = useState<AgentItem[]>([]);
  const [tasks, setTasks] = useState<AgentTaskItem[]>([]);
  const [sites, setSites] = useState<Site[]>([]);
  const [loading, setLoading] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<AgentItem | null>(null);
  const [issuedToken, setIssuedToken] = useState<{ name: string; token: string } | null>(null);
  const [form] = Form.useForm();

  const load = async () => {
    setLoading(true);
    try {
      const [aRes, tRes, sRes] = await Promise.all([
        listAgents(),
        listAgentTasks({ limit: 100 }),
        listSites(),
      ]);
      setAgents(aRes.items || []);
      setTasks(tRes.items || []);
      setSites(sRes.items || []);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  const handleSave = async () => {
    const v = await form.validateFields();
    if (editing) {
      await updateAgent(editing.id, {
        name: v.name,
        site: v.site || '',
        description: v.description || '',
        enabled: v.enabled ?? true,
      });
      message.success('采集器已更新');
    } else {
      const res = await createAgent({
        name: v.name,
        site: v.site || '',
        description: v.description || '',
      });
      setIssuedToken({ name: res.agent.name, token: res.token });
      message.success('采集器已注册，请妥善保存接入 Token');
    }
    setModalOpen(false);
    setEditing(null);
    load();
  };

  const handleRotate = async (a: AgentItem) => {
    const res = await rotateAgentToken(a.id);
    setIssuedToken({ name: a.name, token: res.token });
    message.success('Token 已轮换，旧 Token 已失效');
    load();
  };

  return (
    <PageContainer
      title="远程采集器（hoptrace-agent）"
      subTitle="支持跨分支/跨 NAT/防火墙单向出站连接中心 gRPC 通道执行本地 SNMP 采集与管控任务"
      extra={
        <Space>
          <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>
            刷新
          </Button>
          {access.isAdmin && (
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => {
                setEditing(null);
                form.resetFields();
                form.setFieldsValue({ enabled: true });
                setModalOpen(true);
              }}
            >
              注册采集器
            </Button>
          )}
        </Space>
      }
    >
      <Card>
        <Tabs
          items={[
            {
              key: 'agents',
              label: (
                <span>
                  <CloudServerOutlined /> 采集器列表 ({agents.length})
                </span>
              ),
              children: (
                <Table
                  rowKey="id"
                  loading={loading}
                  dataSource={agents}
                  size="middle"
                  columns={[
                    { title: '名称', dataIndex: 'name', width: 160 },
                    {
                      title: '状态',
                      dataIndex: 'status',
                      width: 100,
                      render: (s: string) =>
                        s === 'online' ? (
                          <Tag color="success">在线</Tag>
                        ) : s === 'disabled' ? (
                          <Tag color="default">已禁用</Tag>
                        ) : (
                          <Tag color="error">离线</Tag>
                        ),
                    },
                    { title: '所属站点', dataIndex: 'site', width: 130, render: (v: string) => v || '全局' },
                    { title: 'Token 前缀', dataIndex: 'tokenPrefix', width: 130, render: (v: string) => <code>{v}...</code> },
                    { title: '绑定设备数', dataIndex: 'deviceCount', width: 100 },
                    { title: '版本 / 主机', key: 'host', render: (_, r) => `${r.version || '-'} / ${r.hostname || r.ip || '-'}` },
                    {
                      title: '最近心跳',
                      dataIndex: 'lastHeartbeatAt',
                      width: 170,
                      render: (v: string) => (Number(v) > 0 ? dayjs(Number(v) * 1000).format('YYYY-MM-DD HH:mm:ss') : '尚未连接'),
                    },
                    {
                      title: '操作',
                      key: 'act',
                      width: 220,
                      render: (_, r) =>
                        access.isAdmin ? (
                          <Space size="small">
                            <Button
                              size="small"
                              onClick={() => {
                                setEditing(r);
                                form.setFieldsValue({
                                  name: r.name,
                                  site: r.site,
                                  description: r.description,
                                  enabled: r.status !== 'disabled',
                                });
                                setModalOpen(true);
                              }}
                            >
                              编辑
                            </Button>
                            <Popconfirm title="轮换 Token 后旧采集器需更新配置，确定继续？" onConfirm={() => handleRotate(r)}>
                              <Button size="small" icon={<KeyOutlined />}>
                                轮换 Token
                              </Button>
                            </Popconfirm>
                            <Popconfirm
                              title="确定删除该采集器？关联设备将自动解绑回中心直采。"
                              onConfirm={async () => {
                                await deleteAgent(r.id);
                                message.success('已删除');
                                load();
                              }}
                            >
                              <Button size="small" danger icon={<DeleteOutlined />} />
                            </Popconfirm>
                          </Space>
                        ) : (
                          '-'
                        ),
                    },
                  ]}
                />
              ),
            },
            {
              key: 'tasks',
              label: `近期派发任务 (${tasks.length})`,
              children: (
                <Table
                  rowKey="id"
                  loading={loading}
                  dataSource={tasks}
                  size="small"
                  columns={[
                    { title: '任务 ID', dataIndex: 'id', width: 80 },
                    { title: '采集器', dataIndex: 'agentName', width: 140 },
                    { title: '类型', dataIndex: 'kind', width: 100, render: (k: string) => <Tag>{k}</Tag> },
                    { title: '目标设备 IP', dataIndex: 'deviceIp', width: 140 },
                    {
                      title: '状态',
                      dataIndex: 'status',
                      width: 100,
                      render: (s: string) => (
                        <Tag color={s === 'done' ? 'success' : s === 'failed' ? 'error' : s === 'running' ? 'processing' : 'default'}>
                          {s}
                        </Tag>
                      ),
                    },
                    { title: '错误信息', dataIndex: 'error', ellipsis: true },
                    {
                      title: '创建时间',
                      dataIndex: 'createdAt',
                      width: 165,
                      render: (v: string) => (Number(v) > 0 ? dayjs(Number(v) * 1000).format('YYYY-MM-DD HH:mm:ss') : '-'),
                    },
                  ]}
                />
              ),
            },
          ]}
        />
      </Card>

      <Modal
        title={editing ? `编辑采集器：${editing.name}` : '注册远程采集器'}
        open={modalOpen}
        onCancel={() => setModalOpen(false)}
        onOk={handleSave}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="采集器名称" rules={[{ required: true, message: '请输入名称' }]}>
            <Input placeholder="例如：上海分支-Agent-01" />
          </Form.Item>
          <Form.Item name="site" label="绑定站点（可选）">
            <Select
              allowClear
              placeholder="选择站点或留空"
              options={sites.map((s) => ({ label: s.name, value: s.name }))}
            />
          </Form.Item>
          <Form.Item name="description" label="备注说明">
            <Input.TextArea rows={2} />
          </Form.Item>
          {editing && (
            <Form.Item name="enabled" label="启用状态" valuePropName="checked">
              <Switch />
            </Form.Item>
          )}
        </Form>
      </Modal>

      <Modal
        title={`采集器接入凭据：${issuedToken?.name || ''}`}
        open={!!issuedToken}
        footer={<Button type="primary" onClick={() => setIssuedToken(null)}>我已保存</Button>}
        onCancel={() => setIssuedToken(null)}
        width={620}
      >
        <Alert
          type="warning"
          showIcon
          message="明文 Token 仅展示这一次，请立即复制保存！"
          style={{ marginBottom: 12 }}
        />
        <Typography.Paragraph>
          <Space>
            <Typography.Text code>{issuedToken?.token}</Typography.Text>
            <Button
              size="small"
              icon={<CopyOutlined />}
              onClick={() => {
                navigator.clipboard?.writeText(issuedToken?.token || '');
                message.success('已复制 Token');
              }}
            >
              复制
            </Button>
          </Space>
        </Typography.Paragraph>
        <Typography.Text type="secondary">启动命令示例：</Typography.Text>
        <pre style={{ background: '#f5f5f5', padding: 12, borderRadius: 6, marginTop: 6, overflowX: 'auto' }}>
          {`./bin/hoptrace-agent -server <中心gRPC地址>:9000 -token "${issuedToken?.token || ''}"`}
        </pre>
      </Modal>
    </PageContainer>
  );
};

export default AgentsPage;
