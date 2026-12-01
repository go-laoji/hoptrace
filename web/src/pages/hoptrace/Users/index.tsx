import { AuditOutlined, KeyOutlined, PlusOutlined, TeamOutlined } from '@ant-design/icons';
import {
  ModalForm,
  PageContainer,
  ProCard,
  type ProColumns,
  ProFormSelect,
  ProFormText,
  ProTable,
} from '@ant-design/pro-components';
import { Button, Form, Input, Modal, message, Popconfirm, Select, Space, Table, Tabs, Tag } from 'antd';
import React, { useEffect, useState } from 'react';
import {
  type AuditLogEntry,
  type AuthUser,
  createUser,
  deleteUser,
  listAuditLogs,
  listSites,
  listUsers,
  resetUserPassword,
  type Site,
  updateUserRole,
  updateUserSites,
} from '@/services/hoptrace';
import { fmtUnix } from '../constants';

const ROLE_TAG: Record<string, { label: string; color: string }> = {
  admin: { label: '管理员', color: 'red' },
  operator: { label: '运维工程师', color: 'blue' },
  viewer: { label: '只读审计', color: 'default' },
};

const UsersPage: React.FC = () => {
  const [users, setUsers] = useState<AuthUser[]>([]);
  const [sites, setSites] = useState<Site[]>([]);
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState(false);
  const [editUser, setEditUser] = useState<AuthUser | null>(null);
  const [resetTarget, setResetTarget] = useState<AuthUser | null>(null);
  const [editForm] = Form.useForm();
  const [resetForm] = Form.useForm();

  const load = async () => {
    setLoading(true);
    try {
      const [uRes, sRes] = await Promise.all([listUsers(), listSites()]);
      setUsers(uRes.items || []);
      setSites(sRes.items || []);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  const auditCols: ProColumns<AuditLogEntry>[] = [
    { title: '时间', dataIndex: 'createdAt', search: false, width: 165, render: (_, r) => fmtUnix(r.createdAt) },
    { title: '用户', dataIndex: 'username', width: 110 },
    {
      title: '角色',
      dataIndex: 'role',
      search: false,
      width: 90,
      render: (_, r) => <Tag color={ROLE_TAG[r.role]?.color || 'default'}>{ROLE_TAG[r.role]?.label || r.role}</Tag>,
    },
    { title: '动作', dataIndex: 'action', width: 110, render: (v) => <Tag color="blue">{String(v)}</Tag> },
    { title: '资源类型', dataIndex: 'resourceType', width: 120 },
    { title: '请求路径', dataIndex: 'path', search: false, ellipsis: true, render: (_, r) => `${r.method} ${r.path}` },
    { title: '来源 IP', dataIndex: 'clientIp', search: false, width: 130 },
    {
      title: '状态码',
      dataIndex: 'statusCode',
      search: false,
      width: 80,
      render: (v) => <Tag color={Number(v) < 400 ? 'success' : 'error'}>{String(v)}</Tag>,
    },
  ];

  return (
    <PageContainer
      title="用户权限与操作审计中心"
      extra={[
        <Button key="add" type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>
          新建用户
        </Button>,
      ]}
    >
      <Tabs
        items={[
          {
            key: 'users',
            label: (
              <Space>
                <TeamOutlined />
                用户与站点授权 ({users.length})
              </Space>
            ),
            children: (
              <ProCard>
                <Table
                  rowKey="id"
                  loading={loading}
                  pagination={false}
                  dataSource={users}
                  columns={[
                    { title: '用户名', dataIndex: 'username', width: 130 },
                    { title: '显示名称', dataIndex: 'displayName', width: 130 },
                    {
                      title: '角色',
                      dataIndex: 'role',
                      width: 110,
                      render: (v: string) => {
                        const m = ROLE_TAG[v] || { label: v, color: 'default' };
                        return <Tag color={m.color}>{m.label}</Tag>;
                      },
                    },
                    {
                      title: '来源',
                      dataIndex: 'authSource',
                      width: 90,
                      render: (v?: string) => <Tag color={v === 'oidc' ? 'purple' : 'default'}>{v === 'oidc' ? 'OIDC' : '本地'}</Tag>,
                    },
                    {
                      title: '站点数据范围',
                      dataIndex: 'allowedSites',
                      render: (arr?: string[]) =>
                        !arr || arr.length === 0 ? (
                          <Tag color="green">全网站点</Tag>
                        ) : (
                          <Space size={4} wrap>
                            {arr.map((s) => (
                              <Tag key={s} color="geekblue">
                                {s}
                              </Tag>
                            ))}
                          </Space>
                        ),
                    },
                    { title: '创建时间', dataIndex: 'createdAt', width: 165, render: fmtUnix },
                    {
                      title: '操作',
                      width: 220,
                      render: (_, r) => (
                        <Space size="small">
                          <a
                            onClick={() => {
                              setEditUser(r);
                              editForm.setFieldsValue({
                                role: r.role,
                                displayName: r.displayName,
                                allowedSites: r.allowedSites || [],
                              });
                            }}
                          >
                            角色/站点
                          </a>
                          <a
                            onClick={() => {
                              setResetTarget(r);
                              resetForm.resetFields();
                            }}
                          >
                            <KeyOutlined /> 重置密码
                          </a>
                          <Popconfirm
                            title={`确认删除用户 ${r.username}？`}
                            onConfirm={async () => {
                              await deleteUser(r.id);
                              message.success('已删除');
                              load();
                            }}
                          >
                            <a style={{ color: '#ff4d4f' }}>删除</a>
                          </Popconfirm>
                        </Space>
                      ),
                    },
                  ]}
                />
              </ProCard>
            ),
          },
          {
            key: 'audit',
            label: (
              <Space>
                <AuditOutlined />
                操作审计日志
              </Space>
            ),
            children: (
              <ProTable<AuditLogEntry>
                rowKey="id"
                columns={auditCols}
                search={{ labelWidth: 'auto' }}
                request={async (params) => {
                  const res = await listAuditLogs({
                    username: params.username,
                    action: params.action,
                    resourceType: params.resourceType,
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

      <ModalForm
        title="新建用户"
        open={open}
        onOpenChange={setOpen}
        modalProps={{ destroyOnHidden: true }}
        initialValues={{ role: 'operator' }}
        onFinish={async (vals: any) => {
          await createUser(vals);
          message.success('用户已创建');
          load();
          return true;
        }}
      >
        <ProFormText name="username" label="用户名" rules={[{ required: true }]} />
        <ProFormText name="displayName" label="显示名称" />
        <ProFormText.Password
          name="password"
          label="初始密码（至少 8 位）"
          rules={[{ required: true }, { min: 8, message: '密码至少 8 位' }]}
        />
        <ProFormSelect
          name="role"
          label="角色"
          rules={[{ required: true }]}
          options={[
            { label: '管理员 (admin) - 全部权限含用户管理', value: 'admin' },
            { label: '运维工程师 (operator) - 设备/拓扑/终端/发现读写', value: 'operator' },
            { label: '只读审计 (viewer) - 仅查看与检索', value: 'viewer' },
          ]}
        />
      </ModalForm>

      <Modal
        title={`编辑权限与站点范围：${editUser?.username || ''}`}
        open={!!editUser}
        onCancel={() => setEditUser(null)}
        onOk={async () => {
          if (!editUser) return;
          const v = await editForm.validateFields();
          await updateUserRole(editUser.id, { role: v.role, displayName: v.displayName });
          await updateUserSites(editUser.id, v.allowedSites || []);
          message.success('角色与站点授权已更新');
          setEditUser(null);
          load();
        }}
      >
        <Form form={editForm} layout="vertical">
          <Form.Item name="displayName" label="显示名称">
            <Input />
          </Form.Item>
          <Form.Item name="role" label="角色" rules={[{ required: true }]}>
            <Select
              options={[
                { label: '管理员 (admin)', value: 'admin' },
                { label: '运维工程师 (operator)', value: 'operator' },
                { label: '只读审计 (viewer)', value: 'viewer' },
              ]}
            />
          </Form.Item>
          <Form.Item name="allowedSites" label="允许访问的站点（留空表示全网权限）">
            <Select
              mode="multiple"
              allowClear
              placeholder="留空则拥有全网站点权限"
              options={sites.map((s) => ({ label: s.name, value: s.name }))}
            />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={`重置密码：${resetTarget?.username || ''}`}
        open={!!resetTarget}
        onCancel={() => setResetTarget(null)}
        onOk={async () => {
          if (!resetTarget) return;
          const v = await resetForm.validateFields();
          await resetUserPassword(resetTarget.id, v.newPassword);
          message.success('密码已重置，该用户旧会话已自动失效');
          setResetTarget(null);
        }}
      >
        <Form form={resetForm} layout="vertical">
          <Form.Item
            name="newPassword"
            label="新密码（至少 8 位）"
            rules={[
              { required: true, message: '请输入新密码' },
              { min: 8, message: '密码长度至少 8 位' },
            ]}
          >
            <Input.Password />
          </Form.Item>
        </Form>
      </Modal>
    </PageContainer>
  );
};

export default UsersPage;
