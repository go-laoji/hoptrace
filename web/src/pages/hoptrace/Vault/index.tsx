import {
  EyeOutlined,
  KeyOutlined,
  PlusOutlined,
  ReloadOutlined,
  SyncOutlined,
} from '@ant-design/icons';
import {
  type ActionType,
  ModalForm,
  PageContainer,
  type ProColumns,
  ProFormSelect,
  ProFormText,
  ProFormTextArea,
  ProTable,
} from '@ant-design/pro-components';
import { useAccess } from '@umijs/max';
import { Alert, Button, Descriptions, Input, Modal, message, Popconfirm, Space, Tag, Typography } from 'antd';
import dayjs from 'dayjs';
import React, { useRef, useState } from 'react';
import {
  createVaultSecret,
  deleteVaultSecret,
  listVaultSecrets,
  migrateSNMPCredentials,
  type RevealSecretReply,
  revealVaultSecret,
  rotateVaultSecret,
  updateVaultSecret,
  type VaultSecret,
} from '@/services/hoptrace';

const SECRET_TYPE_META: Record<string, { label: string; color: string }> = {
  password: { label: '密码凭据', color: 'blue' },
  ssh_key: { label: 'SSH 私钥', color: 'purple' },
  snmp: { label: 'SNMP 凭据', color: 'cyan' },
};

const VaultPage: React.FC = () => {
  const access = useAccess();
  const actionRef = useRef<ActionType>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [editing, setEditing] = useState<VaultSecret | null>(null);
  const [rotating, setRotating] = useState<VaultSecret | null>(null);
  const [revealTarget, setRevealTarget] = useState<VaultSecret | null>(null);
  const [revealReason, setRevealReason] = useState('');
  const [revealed, setRevealed] = useState<RevealSecretReply | null>(null);
  const [revealing, setRevealing] = useState(false);

  const handleMigrateSNMP = async () => {
    try {
      const res = await migrateSNMPCredentials();
      message.success(`SNMP 凭据同步完成：新增 ${res.migrated} 条，跳过 ${res.skipped} 条`);
      actionRef.current?.reload();
    } catch {
      // handled globally
    }
  };

  const handleReveal = async () => {
    if (!revealTarget) return;
    setRevealing(true);
    try {
      const res = await revealVaultSecret(revealTarget.id, revealReason || '管理员应急查看');
      setRevealed(res);
      setRevealTarget(null);
      setRevealReason('');
    } finally {
      setRevealing(false);
    }
  };

  const columns: ProColumns<VaultSecret>[] = [
    {
      title: '关键词',
      dataIndex: 'keyword',
      hideInTable: true,
      fieldProps: { placeholder: '名称 / 用户名 / 描述' },
    },
    {
      title: '凭据名称',
      dataIndex: 'name',
      search: false,
      render: (_, r) => (
        <Space>
          <KeyOutlined style={{ color: '#1677ff' }} />
          <span style={{ fontWeight: 500 }}>{r.name}</span>
        </Space>
      ),
    },
    {
      title: '类型',
      dataIndex: 'type',
      width: 110,
      valueType: 'select',
      valueEnum: {
        password: { text: '密码凭据' },
        ssh_key: { text: 'SSH 私钥' },
        snmp: { text: 'SNMP 凭据' },
      },
      render: (_, r) => {
        const meta = SECRET_TYPE_META[r.type] || { label: r.type, color: 'default' };
        return <Tag color={meta.color}>{meta.label}</Tag>;
      },
    },
    {
      title: '默认用户名',
      dataIndex: 'username',
      search: false,
      width: 140,
      render: (v) => v || <Typography.Text type="secondary">-</Typography.Text>,
    },
    {
      title: '密文状态',
      search: false,
      width: 160,
      render: (_, r) => (
        <Space size={4}>
          <Tag color={r.hasSecret ? 'green' : 'default'}>
            {r.hasSecret ? `信封加密 v${r.keyVersion || 1}` : '空'}
          </Tag>
          {r.hasPassphrase && <Tag color="geekblue">含口令</Tag>}
        </Space>
      ),
    },
    {
      title: '绑定账号数',
      dataIndex: 'boundAccounts',
      search: false,
      width: 100,
      render: (_, r) => <Tag>{r.boundAccounts || '0'}</Tag>,
    },
    {
      title: '最近轮换',
      dataIndex: 'rotatedAt',
      search: false,
      width: 160,
      render: (_, r) =>
        Number(r.rotatedAt) > 0 ? dayjs(Number(r.rotatedAt) * 1000).format('YYYY-MM-DD HH:mm') : '-',
    },
    {
      title: '描述',
      dataIndex: 'description',
      search: false,
      ellipsis: true,
    },
    {
      title: '操作',
      valueType: 'option',
      width: 240,
      render: (_, r) => {
        if (!access.isAdmin) {
          return <Typography.Text type="secondary">仅管理员可管理</Typography.Text>;
        }
        return (
          <Space size={8}>
            <a onClick={() => setEditing(r)}>编辑</a>
            <a onClick={() => setRotating(r)}>
              <ReloadOutlined /> 轮换
            </a>
            <a onClick={() => setRevealTarget(r)}>
              <EyeOutlined /> 揭示
            </a>
            <Popconfirm
              title="确定删除该凭据？"
              description="若已绑定资产账号将无法删除"
              onConfirm={async () => {
                await deleteVaultSecret(r.id);
                message.success('已删除');
                actionRef.current?.reload();
              }}
            >
              <a style={{ color: '#ff4d4f' }}>删除</a>
            </Popconfirm>
          </Space>
        );
      },
    },
  ];

  return (
    <PageContainer
      header={{
        title: '凭据保险库',
        subTitle: 'AES-256-GCM 信封加密存储；普通读取永不回传明文，揭示密码强制记录审计日志',
      }}
    >
      <ProTable<VaultSecret>
        rowKey="id"
        actionRef={actionRef}
        columns={columns}
        search={{ labelWidth: 'auto' }}
        request={async (params) => {
          const res = await listVaultSecrets({
            type: params.type,
            keyword: params.keyword,
          });
          return { data: res.items || [], success: true, total: (res.items || []).length };
        }}
        toolBarRender={() =>
          access.isAdmin
            ? [
                <Button key="migrate" icon={<SyncOutlined />} onClick={handleMigrateSNMP}>
                  同步历史 SNMP 凭据
                </Button>,
                <Button
                  key="new"
                  type="primary"
                  icon={<PlusOutlined />}
                  onClick={() => setCreateOpen(true)}
                >
                  新建凭据
                </Button>,
              ]
            : []
        }
      />

      <ModalForm
        title="新建保险库凭据"
        open={createOpen}
        onOpenChange={setCreateOpen}
        modalProps={{ destroyOnClose: true }}
        initialValues={{ type: 'password' }}
        onFinish={async (vals: any) => {
          await createVaultSecret(vals);
          message.success('凭据已加密保存');
          actionRef.current?.reload();
          return true;
        }}
      >
        <ProFormText name="name" label="凭据名称" rules={[{ required: true }]} placeholder="如：核心交换机 root 密码" />
        <ProFormSelect
          name="type"
          label="凭据类型"
          rules={[{ required: true }]}
          options={[
            { label: '密码凭据 (SSH / Telnet)', value: 'password' },
            { label: 'SSH 私钥 (PEM / OpenSSH)', value: 'ssh_key' },
            { label: 'SNMP 凭据', value: 'snmp' },
          ]}
        />
        <ProFormText name="username" label="默认用户名" placeholder="如：admin / root" />
        <ProFormTextArea
          name="secretValue"
          label="密码 / 私钥内容"
          rules={[{ required: true, message: '请输入密码或私钥内容' }]}
          fieldProps={{ rows: 4, placeholder: '输入登录密码或完整 PEM 私钥内容' }}
        />
        <ProFormText.Password name="passphrase" label="私钥口令 (可选)" placeholder="若 SSH 私钥加密则填写" />
        <ProFormText name="description" label="备注" />
      </ModalForm>

      <ModalForm
        title={`编辑凭据：${editing?.name || ''}`}
        open={!!editing}
        onOpenChange={(open) => !open && setEditing(null)}
        modalProps={{ destroyOnClose: true }}
        initialValues={editing || undefined}
        onFinish={async (vals: any) => {
          if (!editing) return false;
          await updateVaultSecret(editing.id, vals);
          message.success('已更新');
          setEditing(null);
          actionRef.current?.reload();
          return true;
        }}
      >
        <ProFormText name="name" label="凭据名称" rules={[{ required: true }]} />
        <ProFormSelect
          name="type"
          label="凭据类型"
          rules={[{ required: true }]}
          options={[
            { label: '密码凭据', value: 'password' },
            { label: 'SSH 私钥', value: 'ssh_key' },
            { label: 'SNMP 凭据', value: 'snmp' },
          ]}
        />
        <ProFormText name="username" label="默认用户名" />
        <ProFormTextArea
          name="secretValue"
          label="新密码 / 新私钥（留空保持不变）"
          fieldProps={{ rows: 3 }}
        />
        <ProFormText.Password name="passphrase" label="新私钥口令（留空保持不变）" />
        <ProFormText name="description" label="备注" />
      </ModalForm>

      <ModalForm
        title={`轮换凭据：${rotating?.name || ''}`}
        open={!!rotating}
        onOpenChange={(open) => !open && setRotating(null)}
        modalProps={{ destroyOnClose: true }}
        onFinish={async (vals: any) => {
          if (!rotating) return false;
          await rotateVaultSecret(rotating.id, vals);
          message.success('凭据轮换成功');
          setRotating(null);
          actionRef.current?.reload();
          return true;
        }}
      >
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          message="轮换将生成全新独立 DEK 重新封装密文，并记录轮换审计日志。"
        />
        <ProFormTextArea
          name="secretValue"
          label="新密码 / 新私钥"
          rules={[{ required: true }]}
          fieldProps={{ rows: 4 }}
        />
        <ProFormText.Password name="passphrase" label="新私钥口令（可选）" />
      </ModalForm>

      <Modal
        title={`揭示明文凭据：${revealTarget?.name || ''}`}
        open={!!revealTarget}
        onCancel={() => {
          setRevealTarget(null);
          setRevealReason('');
        }}
        onOk={handleReveal}
        confirmLoading={revealing}
        okText="确认查看（记审计）"
        okButtonProps={{ danger: true }}
      >
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          message="该操作会记录操作者、客户端 IP 与查看原因至审计日志。"
        />
        <Input.TextArea
          rows={3}
          placeholder="请输入查看原因（如：应急故障排查）"
          value={revealReason}
          onChange={(e) => setRevealReason(e.target.value)}
        />
      </Modal>

      <Modal
        title={`明文凭据：${revealed?.name || ''}`}
        open={!!revealed}
        onCancel={() => setRevealed(null)}
        footer={[
          <Button key="close" type="primary" onClick={() => setRevealed(null)}>
            关闭
          </Button>,
        ]}
      >
        {revealed && (
          <Descriptions column={1} bordered size="small">
            <Descriptions.Item label="类型">{revealed.type}</Descriptions.Item>
            <Descriptions.Item label="用户名">{revealed.username || '-'}</Descriptions.Item>
            <Descriptions.Item label="明文内容">
              <Typography.Paragraph copyable style={{ marginBottom: 0, whiteSpace: 'pre-wrap', wordBreak: 'break-all' }}>
                {revealed.secretValue}
              </Typography.Paragraph>
            </Descriptions.Item>
            {revealed.passphrase && (
              <Descriptions.Item label="私钥口令">
                <Typography.Paragraph copyable style={{ marginBottom: 0 }}>
                  {revealed.passphrase}
                </Typography.Paragraph>
              </Descriptions.Item>
            )}
          </Descriptions>
        )}
      </Modal>
    </PageContainer>
  );
};

export default VaultPage;
