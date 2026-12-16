import {
  ApiOutlined,
  CodeOutlined,
  DeleteOutlined,
  ImportOutlined,
  PlusOutlined,
  SafetyOutlined,
  SyncOutlined,
} from '@ant-design/icons';
import {
  type ActionType,
  ModalForm,
  PageContainer,
  type ProColumns,
  ProFormList,
  ProFormSelect,
  ProFormSwitch,
  ProFormText,
  ProFormTextArea,
  ProTable,
} from '@ant-design/pro-components';
import { history, useAccess } from '@umijs/max';
import {
  Alert,
  Badge,
  Button,
  Descriptions,
  Drawer,
  message,
  Popconfirm,
  Space,
  Table,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import dayjs from 'dayjs';
import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  type BastionAsset,
  createAsset,
  deleteAsset,
  getAsset,
  importAssetsCSV,
  listAssets,
  listVaultSecrets,
  resetAssetKnownHost,
  syncAssetsFromDevices,
  testAssetConnectivity,
  updateAsset,
  type VaultSecret,
} from '@/services/hoptrace';

const PROTOCOL_COLORS: Record<string, string> = {
  ssh: 'blue',
  telnet: 'orange',
  sftp: 'green',
  rdp: 'purple',
  vnc: 'magenta',
};

const OS_OPTIONS = [
  { label: '交换机 (Switch)', value: 'switch', color: 'blue' },
  { label: '路由器 (Router)', value: 'router', color: 'cyan' },
  { label: '防火墙 (Firewall)', value: 'firewall', color: 'volcano' },
  { label: '无线控制器 (WLAN-AC)', value: 'wlan-ac', color: 'magenta' },
  { label: 'Linux', value: 'linux', color: 'green' },
  { label: 'Windows', value: 'windows', color: 'geekblue' },
  { label: '华为 (VRP)', value: 'huawei', color: 'red' },
  { label: '思科 (IOS/NX-OS)', value: 'cisco', color: 'blue' },
  { label: '华三 (Comware)', value: 'h3c', color: 'purple' },
  { label: '锐捷', value: 'ruijie', color: 'cyan' },
  { label: '通用网络设备', value: 'network', color: 'default' },
  { label: '其他', value: 'other', color: 'default' },
];

const OS_META: Record<string, { label: string; color: string }> = Object.fromEntries(
  OS_OPTIONS.map((o) => [o.value, { label: o.label, color: o.color }]),
);

const AssetsPage: React.FC = () => {
  const access = useAccess();
  const actionRef = useRef<ActionType>(null);
  const [secrets, setSecrets] = useState<VaultSecret[]>([]);
  const [createOpen, setCreateOpen] = useState(false);
  const [editing, setEditing] = useState<BastionAsset | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [detailAsset, setDetailAsset] = useState<BastionAsset | null>(null);
  const [testingId, setTestingId] = useState<string>('');

  const loadSecrets = useCallback(async () => {
    try {
      const res = await listVaultSecrets();
      setSecrets((res.items || []).filter((s) => s.type !== 'snmp'));
    } catch {
      // viewer may not have access to vault
    }
  }, []);

  useEffect(() => {
    loadSecrets();
  }, [loadSecrets]);

  const handleSyncDevices = async () => {
    const res = await syncAssetsFromDevices();
    message.success(`已从网络设备表同步资产：新增 ${res.created} 台，跳过 ${res.skipped} 台`);
    actionRef.current?.reload();
  };

  const handleTest = async (asset: BastionAsset) => {
    setTestingId(asset.id);
    try {
      const res = await testAssetConnectivity(asset.id);
      if (res.ok) {
        message.success(`${res.address}:${res.port} 连通成功 (${res.latencyMs}ms)`);
      } else {
        message.error(`${res.address}:${res.port} 连通失败：${res.message}`);
      }
    } finally {
      setTestingId('');
    }
  };

  const openDetail = async (id: string) => {
    const a = await getAsset(id);
    setDetailAsset(a);
  };

  const secretOptions = secrets.map((s) => ({
    label: `${s.name} (${s.type}${s.username ? ` / ${s.username}` : ''})`,
    value: s.id,
  }));

  const columns: ProColumns<BastionAsset>[] = [
    {
      title: '关键词',
      dataIndex: 'keyword',
      hideInTable: true,
      fieldProps: { placeholder: '资产名 / IP / 厂商' },
    },
    {
      title: '资产名称',
      dataIndex: 'name',
      search: false,
      render: (_, r) => (
        <Space>
          <Badge status={r.enabled ? 'success' : 'default'} />
          <a onClick={() => openDetail(r.id)} style={{ fontWeight: 500 }}>
            {r.name}
          </a>
        </Space>
      ),
    },
    {
      title: '地址',
      dataIndex: 'address',
      search: false,
      copyable: true,
      width: 150,
    },
    {
      title: '站点',
      dataIndex: 'site',
      width: 110,
      render: (v) => v || '-',
    },
    {
      title: '系统类型',
      dataIndex: 'osType',
      width: 150,
      valueType: 'select',
      fieldProps: { options: OS_OPTIONS },
      render: (_, r) => {
        const meta = OS_META[r.osType];
        return <Tag color={meta?.color}>{meta?.label || r.osType || '-'}</Tag>;
      },
    },
    {
      title: '接入协议',
      dataIndex: 'protocol',
      width: 180,
      valueType: 'select',
      valueEnum: {
        ssh: { text: 'SSH' },
        telnet: { text: 'Telnet' },
        sftp: { text: 'SFTP' },
      },
      render: (_, r) => (
        <Space size={4} wrap>
          {(r.protocols || []).map((p) => (
            <Tooltip
              key={`${p.protocol}:${p.port}`}
              title={p.protocol === 'telnet' ? 'Telnet 为明文协议，仅建议在内网使用' : undefined}
            >
              <Tag color={PROTOCOL_COLORS[p.protocol] || 'default'}>
                {p.protocol.toUpperCase()}:{p.port}
              </Tag>
            </Tooltip>
          ))}
        </Space>
      ),
    },
    {
      title: '绑定账号',
      search: false,
      width: 180,
      render: (_, r) =>
        (r.accounts || []).length > 0 ? (
          <Space size={4} wrap>
            {r.accounts.map((ac, idx) => (
              <Tag key={`${ac.accountName}-${idx}`} color={ac.mode === 'managed' ? 'geekblue' : 'default'}>
                {ac.accountName}
                {ac.privileged ? ' ★' : ''}
              </Tag>
            ))}
          </Space>
        ) : (
          <Typography.Text type="secondary">手输登录</Typography.Text>
        ),
    },
    {
      title: '标签',
      dataIndex: 'tag',
      width: 140,
      render: (_, r) => (
        <Space size={4} wrap>
          {(r.tags || []).map((t) => (
            <Tag key={t}>{t}</Tag>
          ))}
        </Space>
      ),
    },
    {
      title: '操作',
      valueType: 'option',
      width: 240,
      render: (_, r) => (
        <Space size={8}>
          <Button
            type="link"
            size="small"
            icon={<CodeOutlined />}
            style={{ padding: 0 }}
            disabled={!r.enabled}
            onClick={() => history.push(`/bastion/terminal?assetId=${r.id}`)}
          >
            连接
          </Button>
          <a onClick={() => handleTest(r)}>
            <ApiOutlined spin={testingId === r.id} /> 测试
          </a>
          {access.canWrite && <a onClick={() => setEditing(r)}>编辑</a>}
          {access.isAdmin && (
            <Popconfirm
              title="确定删除该资产？"
              onConfirm={async () => {
                await deleteAsset(r.id);
                message.success('已删除');
                actionRef.current?.reload();
              }}
            >
              <a style={{ color: '#ff4d4f' }}>删除</a>
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];

  const renderAssetFormFields = () => (
    <>
      <Space style={{ display: 'flex' }} size={16}>
        <ProFormText name="name" label="资产名称" rules={[{ required: true }]} width="md" placeholder="如：CORE-SW-01" />
        <ProFormText name="address" label="主机地址 (IP / 域名)" rules={[{ required: true }]} width="md" placeholder="10.0.0.1" />
      </Space>
      <Space style={{ display: 'flex' }} size={16}>
        <ProFormText name="site" label="站点 / 机房" width="sm" placeholder="如：HQ-DC1" />
        <ProFormSelect name="osType" label="系统类型" width="sm" options={OS_OPTIONS} />
        <ProFormText name="vendor" label="厂商" width="sm" placeholder="如：Huawei / Linux" />
        <ProFormSwitch name="enabled" label="启用" />
      </Space>
      <ProFormSelect
        name="tags"
        label="标签"
        mode="tags"
        placeholder="输入后回车添加标签"
      />
      <ProFormList
        name="protocols"
        label="接入协议"
        creatorButtonProps={{ creatorButtonText: '添加协议' }}
        copyIconProps={false}
      >
        <Space align="baseline">
          <ProFormSelect
            name="protocol"
            label="协议"
            width="xs"
            rules={[{ required: true }]}
            options={[
              { label: 'SSH', value: 'ssh' },
              { label: 'Telnet', value: 'telnet' },
              { label: 'SFTP', value: 'sftp' },
            ]}
          />
          <ProFormText
            name="port"
            label="端口"
            width="xs"
            rules={[{ required: true }]}
            fieldProps={{ type: 'number' }}
          />
          <ProFormText
            name="paramsJson"
            label="高级参数 JSON (可选)"
            width="md"
            placeholder='如 {"legacy_kex":true}'
          />
        </Space>
      </ProFormList>
      <ProFormList
        name="accounts"
        label="登录账号"
        creatorButtonProps={{ creatorButtonText: '添加账号' }}
        copyIconProps={false}
      >
        <Space align="baseline" wrap>
          <ProFormText name="accountName" label="账号别名" width="xs" placeholder="如：ops-admin" />
          <ProFormSelect
            name="mode"
            label="模式"
            width="xs"
            options={[
              { label: '托管凭据', value: 'managed' },
              { label: '手动输入', value: 'manual' },
            ]}
          />
          <ProFormSelect
            name="secretId"
            label="绑定保险库凭据"
            width="sm"
            options={secretOptions}
            placeholder="托管模式必选"
          />
          <ProFormText name="username" label="用户名覆盖" width="xs" placeholder="可选" />
          <ProFormSwitch name="privileged" label="特权" />
        </Space>
      </ProFormList>
      <ProFormTextArea name="description" label="备注" fieldProps={{ rows: 2 }} />
    </>
  );

  const normalizePayload = (vals: any) => ({
    name: vals.name,
    address: vals.address,
    site: vals.site,
    osType: vals.osType,
    vendor: vals.vendor,
    tags: vals.tags,
    deviceId: vals.deviceId,
    agentId: vals.agentId,
    enabled: vals.enabled,
    description: vals.description,
    protocols: (vals.protocols || []).map((p: any) => ({
      id: p.id,
      protocol: p.protocol,
      port: Number(p.port) || (p.protocol === 'telnet' ? 23 : 22),
      paramsJson: p.paramsJson,
    })),
    accounts: (vals.accounts || []).map((a: any) => {
      const mode = a.mode || (a.secretId ? 'managed' : 'manual');
      return {
        id: a.id,
        accountName: a.accountName,
        username: a.username,
        mode,
        secretId: mode === 'manual' ? 0 : Number(a.secretId || 0),
        privileged: Boolean(a.privileged),
      };
    }),
  });

  return (
    <PageContainer
      header={{
        title: '堡垒机资产',
        subTitle: '统一纳管 SSH / Telnet 主机与网络设备，支持一键同步网络设备与凭据托管登录',
      }}
    >
      <ProTable<BastionAsset>
        rowKey="id"
        actionRef={actionRef}
        columns={columns}
        search={{ labelWidth: 'auto' }}
        request={async (params) => {
          const res = await listAssets({
            keyword: params.keyword,
            site: params.site,
            osType: params.osType,
            protocol: params.protocol,
            tag: params.tag,
          });
          return { data: res.items || [], success: true, total: (res.items || []).length };
        }}
        toolBarRender={() =>
          access.canWrite
            ? [
                <Button key="sync" icon={<SyncOutlined />} onClick={handleSyncDevices}>
                  从网络设备同步
                </Button>,
                <Button key="csv" icon={<ImportOutlined />} onClick={() => setImportOpen(true)}>
                  CSV 导入
                </Button>,
                <Button
                  key="new"
                  type="primary"
                  icon={<PlusOutlined />}
                  onClick={() => setCreateOpen(true)}
                >
                  新建资产
                </Button>,
              ]
            : []
        }
      />

      <ModalForm
        title="新建堡垒机资产"
        width={760}
        open={createOpen}
        onOpenChange={setCreateOpen}
        modalProps={{ destroyOnClose: true }}
        initialValues={{
          osType: 'linux',
          enabled: true,
          protocols: [{ protocol: 'ssh', port: 22 }],
          accounts: [],
        }}
        onFinish={async (vals) => {
          await createAsset(normalizePayload(vals));
          message.success('资产创建成功');
          actionRef.current?.reload();
          return true;
        }}
      >
        {renderAssetFormFields()}
      </ModalForm>

      <ModalForm
        title={`编辑资产：${editing?.name || ''}`}
        width={760}
        open={!!editing}
        onOpenChange={(open) => !open && setEditing(null)}
        modalProps={{ destroyOnClose: true }}
        initialValues={
          editing
            ? {
                ...editing,
                accounts: (editing.accounts || []).map((a) => ({
                  ...a,
                  secretId: a.secretId && a.secretId !== '0' ? a.secretId : undefined,
                })),
              }
            : undefined
        }
        onFinish={async (vals) => {
          if (!editing) return false;
          await updateAsset(editing.id, normalizePayload(vals));
          message.success('资产已更新');
          setEditing(null);
          actionRef.current?.reload();
          return true;
        }}
      >
        {renderAssetFormFields()}
      </ModalForm>

      <ModalForm
        title="批量 CSV 导入资产"
        open={importOpen}
        onOpenChange={setImportOpen}
        modalProps={{ destroyOnClose: true }}
        onFinish={async (vals) => {
          const res = await importAssetsCSV(vals.csvContent);
          message.success(`导入完成：成功 ${res.created} 条，跳过 ${res.skipped} 条`);
          if (res.errors && res.errors.length > 0) {
            message.warning(`部分行失败：${res.errors.slice(0, 3).join('；')}`);
          }
          actionRef.current?.reload();
          return true;
        }}
      >
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          message="格式：name,address,site,os_type,protocol,port,tags（多标签用分号 ; 分隔）"
        />
        <ProFormTextArea
          name="csvContent"
          label="CSV 内容"
          rules={[{ required: true }]}
          fieldProps={{
            rows: 8,
            placeholder:
              'name,address,site,os_type,protocol,port,tags\nCORE-SW-01,10.0.0.1,HQ,huawei,ssh,22,core;prod\nOLD-SW-02,10.0.0.2,HQ,cisco,telnet,23,legacy',
          }}
        />
      </ModalForm>

      <Drawer
        title={`资产详情：${detailAsset?.name || ''}`}
        width={640}
        open={!!detailAsset}
        onClose={() => setDetailAsset(null)}
      >
        {detailAsset && (
          <Space direction="vertical" style={{ width: '100%' }} size={16}>
            <Descriptions bordered size="small" column={2}>
              <Descriptions.Item label="地址">{detailAsset.address}</Descriptions.Item>
              <Descriptions.Item label="站点">{detailAsset.site || '-'}</Descriptions.Item>
              <Descriptions.Item label="系统类型">
                {OS_META[detailAsset.osType]?.label || detailAsset.osType || '-'}
              </Descriptions.Item>
              <Descriptions.Item label="厂商">{detailAsset.vendor || '-'}</Descriptions.Item>
              <Descriptions.Item label="描述" span={2}>
                {detailAsset.description || '-'}
              </Descriptions.Item>
            </Descriptions>

            <div>
              <Typography.Title level={5}>
                <SafetyOutlined /> SSH 主机公钥信任列表 (TOFU)
              </Typography.Title>
              <Table
                size="small"
                rowKey="id"
                pagination={false}
                dataSource={detailAsset.knownHosts || []}
                locale={{ emptyText: '尚未建立 SSH 主机指纹记录（首次连接时自动信任并落库）' }}
                columns={[
                  { title: '主机端口', dataIndex: 'hostPort', width: 140 },
                  { title: '算法', dataIndex: 'keyType', width: 110 },
                  { title: '指纹', dataIndex: 'fingerprint', ellipsis: true },
                  {
                    title: '最近验证',
                    dataIndex: 'lastSeenAt',
                    width: 140,
                    render: (v) => (Number(v) > 0 ? dayjs(Number(v) * 1000).format('MM-DD HH:mm') : '-'),
                  },
                  {
                    title: '操作',
                    width: 70,
                    render: (_, kh) =>
                      access.isAdmin ? (
                        <Popconfirm
                          title="重置该主机指纹？"
                          onConfirm={async () => {
                            await resetAssetKnownHost(detailAsset.id, kh.id);
                            message.success('已重置指纹');
                            openDetail(detailAsset.id);
                          }}
                        >
                          <a style={{ color: '#ff4d4f' }}>
                            <DeleteOutlined />
                          </a>
                        </Popconfirm>
                      ) : null,
                  },
                ]}
              />
            </div>
          </Space>
        )}
      </Drawer>
    </PageContainer>
  );
};

export default AssetsPage;
