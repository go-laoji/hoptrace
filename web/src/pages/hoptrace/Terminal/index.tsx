import {
  CodeOutlined,
  DesktopOutlined,
  DisconnectOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
} from '@ant-design/icons';
import { PageContainer } from '@ant-design/pro-components';
import { useSearchParams } from '@umijs/max';
import { FitAddon } from '@xterm/addon-fit';
import { Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';
import {
  Alert,
  Badge,
  Button,
  Card,
  Empty,
  Form,
  Input,
  InputNumber,
  List,
  Modal,
  message,
  Radio,
  Select,
  Space,
  Tabs,
  Tag,
  Typography,
} from 'antd';
import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  type BastionAsset,
  buildTermWebSocketURL,
  createBastionSession,
  listAssets,
} from '@/services/hoptrace';

interface TermTab {
  key: string;
  sessionId: string;
  title: string;
  asset: BastionAsset;
  protocol: string;
  port: number;
  wsPath: string;
  status: 'connecting' | 'connected' | 'closed';
}

const QUICK_COMMANDS = [
  { label: 'uname -a', cmd: 'uname -a\n' },
  { label: 'display version', cmd: 'display version\n' },
  { label: 'display int brief', cmd: 'display interface brief\n' },
  { label: 'show version', cmd: 'show version\n' },
];

const TerminalPane: React.FC<{
  tab: TermTab;
  active: boolean;
  onStatusChange: (key: string, status: TermTab['status']) => void;
  registerSender: (key: string, fn: ((data: string) => void) | null) => void;
}> = ({ tab, active, onStatusChange, registerSender }) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const termRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const wsRef = useRef<WebSocket | null>(null);

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const term = new Terminal({
      cursorBlink: true,
      fontSize: 14,
      fontFamily: 'Menlo, Monaco, "Courier New", monospace',
      theme: {
        background: '#0d1117',
        foreground: '#e6edf3',
        cursor: '#58a6ff',
      },
      scrollback: 5000,
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(el);
    try {
      fit.fit();
    } catch {
      // ignore initial layout race
    }
    termRef.current = term;
    fitRef.current = fit;

    const ws = new WebSocket(buildTermWebSocketURL(tab.wsPath));
    ws.binaryType = 'arraybuffer';
    wsRef.current = ws;

    const sendInput = (data: string) => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: 'input', data }));
      }
    };
    const sendResize = () => {
      try {
        fit.fit();
      } catch {
        return;
      }
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }));
      }
    };

    registerSender(tab.key, sendInput);

    ws.onopen = () => {
      onStatusChange(tab.key, 'connected');
      sendResize();
      term.focus();
    };
    ws.onmessage = (ev) => {
      if (typeof ev.data === 'string') {
        try {
          const parsed = JSON.parse(ev.data);
          if (parsed && parsed.type === 'pong') return;
        } catch {
          // plain text notice
        }
        term.write(ev.data);
      } else if (ev.data instanceof ArrayBuffer) {
        term.write(new Uint8Array(ev.data));
      }
    };
    ws.onerror = () => {
      term.write('\r\n\x1b[31m[WebSocket error]\x1b[0m\r\n');
    };
    ws.onclose = () => {
      onStatusChange(tab.key, 'closed');
      term.write('\r\n\x1b[33m[Connection closed]\x1b[0m\r\n');
    };

    const dataDisp = term.onData((data) => sendInput(data));
    const pingTimer = window.setInterval(() => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: 'ping' }));
      }
    }, 25000);

    const ro = new ResizeObserver(() => sendResize());
    ro.observe(el);

    return () => {
      registerSender(tab.key, null);
      window.clearInterval(pingTimer);
      ro.disconnect();
      dataDisp.dispose();
      ws.close();
      term.dispose();
    };
  }, [tab.key, tab.wsPath]);

  useEffect(() => {
    if (!active || !fitRef.current || !termRef.current) return;
    const t = window.setTimeout(() => {
      try {
        const term = termRef.current;
        fitRef.current?.fit();
        term?.focus();
        if (term && wsRef.current?.readyState === WebSocket.OPEN) {
          wsRef.current.send(
            JSON.stringify({
              type: 'resize',
              cols: term.cols,
              rows: term.rows,
            }),
          );
        }
      } catch {
        // ignore
      }
    }, 60);
    return () => window.clearTimeout(t);
  }, [active]);

  return (
    <div
      ref={containerRef}
      style={{
        width: '100%',
        height: 'calc(100vh - 285px)',
        minHeight: 420,
        background: '#0d1117',
        borderRadius: 6,
        padding: 8,
        overflow: 'hidden',
      }}
    />
  );
};

const TerminalPage: React.FC = () => {
  const [searchParams, setSearchParams] = useSearchParams();
  const [assets, setAssets] = useState<BastionAsset[]>([]);
  const [keyword, setKeyword] = useState('');
  const [loadingAssets, setLoadingAssets] = useState(false);

  const [tabs, setTabs] = useState<TermTab[]>([]);
  const [activeKey, setActiveKey] = useState<string>('');
  const sendersRef = useRef<Record<string, (data: string) => void>>({});

  const [connectAsset, setConnectAsset] = useState<BastionAsset | null>(null);
  const [connecting, setConnecting] = useState(false);
  const [form] = Form.useForm();
  const selectedAccountId = Form.useWatch('accountId', form);
  const selectedProtocol = Form.useWatch('protocol', form);

  const loadAssets = useCallback(async () => {
    setLoadingAssets(true);
    try {
      const res = await listAssets();
      setAssets((res.items || []).filter((a) => a.enabled));
    } finally {
      setLoadingAssets(false);
    }
  }, []);

  useEffect(() => {
    loadAssets();
  }, [loadAssets]);

  const openConnectModal = useCallback(
    (asset: BastionAsset) => {
      const firstProto =
        (asset.protocols || []).find((p) => p.protocol === 'ssh' || p.protocol === 'telnet') || {
          protocol: 'ssh',
          port: 22,
        };
      const firstAcc = (asset.accounts || [])[0];
      setConnectAsset(asset);
      form.setFieldsValue({
        protocol: firstProto.protocol,
        port: firstProto.port,
        accountId: firstAcc ? firstAcc.id : 'manual',
        username: firstAcc?.username || '',
        password: '',
      });
    },
    [form],
  );

  // 支持从资产页 / 设备页通过 ?assetId= 自动弹出连接对话框
  useEffect(() => {
    const qAssetId = searchParams.get('assetId');
    if (qAssetId && assets.length > 0) {
      const found = assets.find((a) => String(a.id) === qAssetId);
      if (found) {
        openConnectModal(found);
        searchParams.delete('assetId');
        setSearchParams(searchParams, { replace: true });
      }
    }
  }, [assets, searchParams, setSearchParams, openConnectModal]);

  const handleConnect = async () => {
    if (!connectAsset) return;
    const vals = await form.validateFields();
    setConnecting(true);
    try {
      const isManual = !vals.accountId || vals.accountId === 'manual';
      const reply = await createBastionSession({
        assetId: connectAsset.id,
        protocol: vals.protocol,
        port: Number(vals.port),
        accountId: isManual ? undefined : String(vals.accountId),
        username: vals.username,
        password: vals.password,
        cols: 120,
        rows: 36,
      });
      const newTab: TermTab = {
        key: reply.sessionId,
        sessionId: reply.sessionId,
        title: `${connectAsset.name} (${String(vals.protocol).toUpperCase()})`,
        asset: connectAsset,
        protocol: vals.protocol,
        port: Number(vals.port),
        wsPath: reply.wsPath,
        status: 'connecting',
      };
      setTabs((prev) => [...prev, newTab]);
      setActiveKey(newTab.key);
      setConnectAsset(null);
      form.resetFields();
    } finally {
      setConnecting(false);
    }
  };

  const handleStatusChange = useCallback((key: string, status: TermTab['status']) => {
    setTabs((prev) => prev.map((t) => (t.key === key ? { ...t, status } : t)));
  }, []);

  const registerSender = useCallback((key: string, fn: ((data: string) => void) | null) => {
    if (fn) {
      sendersRef.current[key] = fn;
    } else {
      delete sendersRef.current[key];
    }
  }, []);

  const handleCloseTab = (targetKey: string) => {
    setTabs((prev) => {
      const next = prev.filter((t) => t.key !== targetKey);
      if (activeKey === targetKey) {
        setActiveKey(next.length > 0 ? next[next.length - 1].key : '');
      }
      return next;
    });
  };

  const sendQuickCmd = (cmd: string) => {
    const fn = sendersRef.current[activeKey];
    if (!fn) {
      message.warning('当前没有已连接的活跃终端');
      return;
    }
    fn(cmd);
  };

  const filteredAssets = assets.filter((a) => {
    const kw = keyword.trim().toLowerCase();
    if (!kw) return true;
    return (
      a.name.toLowerCase().includes(kw) ||
      a.address.toLowerCase().includes(kw) ||
      (a.site || '').toLowerCase().includes(kw)
    );
  });

  const selectedAccount = connectAsset?.accounts?.find((a) => String(a.id) === String(selectedAccountId));
  const needManualPassword = !selectedAccount || selectedAccount.mode === 'manual';

  return (
    <PageContainer
      header={{
        title: 'Web 终端工作台',
        subTitle: '支持 SSH / Telnet 多标签远程运维，托管凭据在服务端注入，会话自动录像审计',
      }}
    >
      <div style={{ display: 'flex', gap: 16, alignItems: 'stretch' }}>
        <Card
          size="small"
          title={
            <Space>
              <DesktopOutlined />
              <span>资产列表 ({filteredAssets.length})</span>
            </Space>
          }
          extra={<Button type="text" size="small" icon={<ReloadOutlined />} onClick={loadAssets} />}
          style={{ width: 290, flexShrink: 0 }}
          styles={{ body: { padding: 10, maxHeight: 'calc(100vh - 220px)', overflowY: 'auto' } }}
        >
          <Input
            prefix={<SearchOutlined />}
            placeholder="搜索名称 / IP / 站点"
            allowClear
            size="small"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            style={{ marginBottom: 10 }}
          />
          <List
            size="small"
            loading={loadingAssets}
            dataSource={filteredAssets}
            locale={{ emptyText: '暂无启用资产，请先在「堡垒机资产」添加或同步' }}
            renderItem={(item) => (
              <List.Item
                style={{ padding: '8px 6px', cursor: 'pointer' }}
                onClick={() => openConnectModal(item)}
                actions={[
                  <Button key="conn" type="link" size="small" icon={<CodeOutlined />} style={{ padding: 0 }}>
                    连接
                  </Button>,
                ]}
              >
                <List.Item.Meta
                  title={<span style={{ fontSize: 13 }}>{item.name}</span>}
                  description={
                    <Space size={4} wrap>
                      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                        {item.address}
                      </Typography.Text>
                      {(item.protocols || [])
                        .filter((p) => p.protocol === 'ssh' || p.protocol === 'telnet')
                        .map((p) => (
                          <Tag
                            key={`${p.protocol}:${p.port}`}
                            color={p.protocol === 'telnet' ? 'orange' : 'blue'}
                            style={{ margin: 0, fontSize: 11, lineHeight: '16px' }}
                          >
                            {p.protocol.toUpperCase()}
                          </Tag>
                        ))}
                    </Space>
                  }
                />
              </List.Item>
            )}
          />
        </Card>

        <Card
          size="small"
          style={{ flex: 1, minWidth: 0 }}
          title={
            <Space wrap>
              <span>终端会话</span>
              {activeKey && (
                <Space size={4}>
                  {QUICK_COMMANDS.map((q) => (
                    <Button key={q.label} size="small" onClick={() => sendQuickCmd(q.cmd)}>
                      {q.label}
                    </Button>
                  ))}
                </Space>
              )}
            </Space>
          }
          extra={
            activeKey && (
              <Button
                size="small"
                danger
                icon={<DisconnectOutlined />}
                onClick={() => handleCloseTab(activeKey)}
              >
                关闭当前标签
              </Button>
            )
          }
        >
          {tabs.length === 0 ? (
            <Empty
              style={{ padding: '80px 0' }}
              description="从左侧选择一台资产，发起 SSH 或 Telnet 远程连接"
            >
              {assets.length > 0 && (
                <Button type="primary" icon={<PlusOutlined />} onClick={() => openConnectModal(assets[0])}>
                  连接首台资产 ({assets[0].name})
                </Button>
              )}
            </Empty>
          ) : (
            <Tabs
              type="editable-card"
              hideAdd
              activeKey={activeKey}
              onChange={setActiveKey}
              onEdit={(targetKey, action) => {
                if (action === 'remove' && typeof targetKey === 'string') {
                  handleCloseTab(targetKey);
                }
              }}
              items={tabs.map((tab) => ({
                key: tab.key,
                label: (
                  <Space size={6}>
                    <Badge
                      status={
                        tab.status === 'connected'
                          ? 'success'
                          : tab.status === 'connecting'
                            ? 'processing'
                            : 'default'
                      }
                    />
                    <span>{tab.title}</span>
                  </Space>
                ),
                children: (
                  <TerminalPane
                    tab={tab}
                    active={activeKey === tab.key}
                    onStatusChange={handleStatusChange}
                    registerSender={registerSender}
                  />
                ),
              }))}
            />
          )}
        </Card>
      </div>

      <Modal
        title={`连接到资产：${connectAsset?.name || ''} (${connectAsset?.address || ''})`}
        open={!!connectAsset}
        onCancel={() => setConnectAsset(null)}
        onOk={handleConnect}
        confirmLoading={connecting}
        okText="打开终端"
        destroyOnClose
      >
        <Form form={form} layout="vertical">
          <Space style={{ display: 'flex' }} size={16}>
            <Form.Item name="protocol" label="协议" rules={[{ required: true }]}>
              <Radio.Group
                onChange={(e) => {
                  const p = e.target.value;
                  const found = connectAsset?.protocols?.find((x) => x.protocol === p);
                  form.setFieldValue('port', found?.port || (p === 'telnet' ? 23 : 22));
                }}
              >
                <Radio.Button value="ssh">SSH</Radio.Button>
                <Radio.Button value="telnet">Telnet</Radio.Button>
              </Radio.Group>
            </Form.Item>
            <Form.Item name="port" label="端口" rules={[{ required: true }]}>
              <InputNumber min={1} max={65535} style={{ width: 120 }} />
            </Form.Item>
          </Space>

          {selectedProtocol === 'telnet' && (
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 12 }}
              message="Telnet 为明文传输协议，仅限内网运维使用，本次会话将强制全程录像。"
            />
          )}

          <Form.Item name="accountId" label="登录账号">
            <Select
              options={[
                ...(connectAsset?.accounts || []).map((a) => ({
                  label: `${a.accountName} (${a.mode === 'managed' ? `托管凭据: ${a.secretName || a.secretId}` : '手动输入'}${a.username ? ` / ${a.username}` : ''})`,
                  value: a.id,
                })),
                { label: '临时手动输入账号密码', value: 'manual' },
              ]}
            />
          </Form.Item>

          {needManualPassword ? (
            <>
              <Form.Item
                name="username"
                label="用户名"
                rules={[{ required: selectedProtocol === 'ssh', message: 'SSH 连接必须填写用户名' }]}
              >
                <Input placeholder="如：admin / root" />
              </Form.Item>
              <Form.Item name="password" label="密码（仅通过内存短效票据使用，不落盘）">
                <Input.Password placeholder="输入远程设备登录密码" />
              </Form.Item>
            </>
          ) : (
            <Alert
              type="info"
              showIcon
              message="已选择托管凭据：密码/私钥将在服务端解密并完成握手，浏览器不会接触明文。"
            />
          )}
        </Form>
      </Modal>
    </PageContainer>
  );
};

export default TerminalPage;
