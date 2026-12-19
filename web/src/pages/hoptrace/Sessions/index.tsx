import {
  DownloadOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
  StopOutlined,
} from '@ant-design/icons';
import {
  type ActionType,
  PageContainer,
  type ProColumns,
  ProTable,
  StatisticCard,
} from '@ant-design/pro-components';
import { useAccess } from '@umijs/max';
import { FitAddon } from '@xterm/addon-fit';
import { Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';
import {
  Badge,
  Button,
  Descriptions,
  Input,
  Modal,
  message,
  Select,
  Slider,
  Space,
  Tag,
  Typography,
} from 'antd';
import dayjs from 'dayjs';
import React, { useEffect, useRef, useState } from 'react';
import {
  type BastionSession,
  fetchSessionRecordingText,
  listBastionSessions,
  terminateBastionSession,
} from '@/services/hoptrace';

const STATUS_META: Record<string, { label: string; status: 'processing' | 'success' | 'default' | 'error' | 'warning' }> = {
  pending: { label: '连接中', status: 'processing' },
  active: { label: '在线', status: 'success' },
  closed: { label: '已结束', status: 'default' },
  terminated: { label: '强制断开', status: 'warning' },
  failed: { label: '失败', status: 'error' },
};

interface CastFrame {
  time: number;
  data: string;
}

function parseAsciicast(raw: string): { width: number; height: number; frames: CastFrame[]; duration: number } {
  const lines = raw.split(/\r?\n/).filter((l) => l.trim().length > 0);
  let width = 120;
  let height = 36;
  const frames: CastFrame[] = [];
  for (let i = 0; i < lines.length; i++) {
    try {
      const parsed = JSON.parse(lines[i]);
      if (i === 0 && !Array.isArray(parsed)) {
        if (parsed.width) width = Number(parsed.width);
        if (parsed.height) height = Number(parsed.height);
      } else if (Array.isArray(parsed) && parsed.length >= 3 && parsed[1] === 'o') {
        frames.push({ time: Number(parsed[0]) || 0, data: String(parsed[2]) });
      }
    } catch {
      // ignore malformed line
    }
  }
  const duration = frames.length > 0 ? frames[frames.length - 1].time : 0;
  return { width, height, frames, duration };
}

const CastPlayerModal: React.FC<{
  session: BastionSession | null;
  onClose: () => void;
}> = ({ session, onClose }) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const termRef = useRef<Terminal | null>(null);
  const [loading, setLoading] = useState(false);
  const [rawCast, setRawCast] = useState('');
  const [frames, setFrames] = useState<CastFrame[]>([]);
  const [duration, setDuration] = useState(0);
  const [currentTime, setCurrentTime] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [speed, setSpeed] = useState(1);

  const frameIdxRef = useRef(0);
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    if (!session) return;
    let cancelled = false;
    let initTimer: number | null = null;
    setLoading(true);
    setPlaying(false);
    setCurrentTime(0);
    frameIdxRef.current = 0;

    fetchSessionRecordingText(session.id)
      .then((text) => {
        if (cancelled) return;
        setRawCast(text);
        const parsed = parseAsciicast(text);
        setFrames(parsed.frames);
        setDuration(parsed.duration);

        initTimer = window.setTimeout(() => {
          if (cancelled || !containerRef.current) return;
          termRef.current?.dispose();
          const term = new Terminal({
            cols: parsed.width,
            rows: parsed.height,
            disableStdin: true,
            fontSize: 13,
            fontFamily: 'Menlo, Monaco, "Courier New", monospace',
            theme: { background: '#0d1117', foreground: '#e6edf3' },
            scrollback: 5000,
          });
          const fit = new FitAddon();
          term.loadAddon(fit);
          term.open(containerRef.current);
          try {
            fit.fit();
          } catch {
            // ignore
          }
          termRef.current = term;
          setPlaying(true);
        }, 80);
      })
      .catch((e) => {
        if (!cancelled) {
          message.error(e?.message || '录像加载失败');
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });

    return () => {
      cancelled = true;
      if (initTimer !== null) window.clearTimeout(initTimer);
      if (timerRef.current) window.clearTimeout(timerRef.current);
      termRef.current?.dispose();
      termRef.current = null;
    };
  }, [session]);

  useEffect(() => {
    if (!playing || frames.length === 0) {
      if (timerRef.current) window.clearTimeout(timerRef.current);
      return;
    }

    const step = () => {
      const idx = frameIdxRef.current;
      if (idx >= frames.length) {
        setPlaying(false);
        return;
      }
      const cur = frames[idx];
      termRef.current?.write(cur.data);
      setCurrentTime(cur.time);
      frameIdxRef.current = idx + 1;

      if (idx + 1 < frames.length) {
        const deltaMs = Math.max(0, ((frames[idx + 1].time - cur.time) * 1000) / speed);
        timerRef.current = window.setTimeout(step, Math.min(deltaMs, 2000));
      } else {
        setPlaying(false);
      }
    };

    timerRef.current = window.setTimeout(step, 20);
    return () => {
      if (timerRef.current) window.clearTimeout(timerRef.current);
    };
  }, [playing, frames, speed]);

  const handleSeek = (val: number) => {
    if (timerRef.current) window.clearTimeout(timerRef.current);
    const term = termRef.current;
    if (!term) return;
    term.reset();
    let nextIdx = 0;
    for (let i = 0; i < frames.length; i++) {
      if (frames[i].time <= val) {
        term.write(frames[i].data);
        nextIdx = i + 1;
      } else {
        break;
      }
    }
    frameIdxRef.current = nextIdx;
    setCurrentTime(val);
  };

  const handleDownload = () => {
    if (!session || !rawCast) return;
    const blob = new Blob([rawCast], { type: 'application/x-asciicast;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${session.assetName || session.id}-${session.id.slice(0, 8)}.cast`;
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <Modal
      title={`会话录像回放：${session?.assetName || ''} (${session?.protocol?.toUpperCase() || ''})`}
      open={!!session}
      onCancel={onClose}
      width={980}
      destroyOnClose
      footer={[
        <Button key="dl" icon={<DownloadOutlined />} onClick={handleDownload} disabled={!rawCast}>
          下载 .cast 录像
        </Button>,
        <Button key="close" type="primary" onClick={onClose}>
          关闭
        </Button>,
      ]}
    >
      {session && (
        <Space direction="vertical" style={{ width: '100%' }} size={12}>
          <Descriptions size="small" bordered column={3}>
            <Descriptions.Item label="操作用户">{session.username}</Descriptions.Item>
            <Descriptions.Item label="目标设备">
              {session.assetAddress}:{session.port}
            </Descriptions.Item>
            <Descriptions.Item label="远端账号">{session.remoteUsername || session.accountName}</Descriptions.Item>
            <Descriptions.Item label="SHA-256 校验" span={3}>
              <Typography.Text code copyable style={{ fontSize: 12 }}>
                {session.recordingSha256 || '-'}
              </Typography.Text>
            </Descriptions.Item>
          </Descriptions>

          <div
            ref={containerRef}
            style={{
              width: '100%',
              height: 440,
              background: '#0d1117',
              borderRadius: 6,
              padding: 8,
              overflow: 'hidden',
            }}
          />

          <Space style={{ width: '100%', justifyContent: 'space-between' }}>
            <Space>
              <Button
                type="primary"
                icon={playing ? <PauseCircleOutlined /> : <PlayCircleOutlined />}
                loading={loading}
                onClick={() => {
                  if (!playing && frameIdxRef.current >= frames.length) {
                    handleSeek(0);
                  }
                  setPlaying((p) => !p);
                }}
              >
                {playing ? '暂停' : '播放'}
              </Button>
              <Select
                size="small"
                value={speed}
                onChange={setSpeed}
                style={{ width: 84 }}
                options={[
                  { label: '1.0x', value: 1 },
                  { label: '2.0x', value: 2 },
                  { label: '4.0x', value: 4 },
                ]}
              />
              <Typography.Text type="secondary">
                {currentTime.toFixed(1)}s / {duration.toFixed(1)}s
              </Typography.Text>
            </Space>
            <div style={{ width: 520 }}>
              <Slider
                min={0}
                max={Math.max(duration, 0.1)}
                step={0.1}
                value={currentTime}
                onChange={handleSeek}
                tooltip={{ formatter: (v) => `${Number(v || 0).toFixed(1)}s` }}
              />
            </div>
          </Space>
        </Space>
      )}
    </Modal>
  );
};

const SessionsPage: React.FC = () => {
  const access = useAccess();
  const actionRef = useRef<ActionType>(null);
  const [activeCount, setActiveCount] = useState(0);
  const [totalCount, setTotalCount] = useState(0);
  const [replaySession, setReplaySession] = useState<BastionSession | null>(null);
  const [termTarget, setTermTarget] = useState<BastionSession | null>(null);
  const [termReason, setTermReason] = useState('');
  const [terminating, setTerminating] = useState(false);

  const handleTerminate = async () => {
    if (!termTarget) return;
    setTerminating(true);
    try {
      await terminateBastionSession(termTarget.id, termReason || '管理员强制断开');
      message.success('已强制断开该会话');
      setTermTarget(null);
      setTermReason('');
      actionRef.current?.reload();
    } finally {
      setTerminating(false);
    }
  };

  const columns: ProColumns<BastionSession>[] = [
    {
      title: '状态',
      dataIndex: 'status',
      width: 110,
      valueType: 'select',
      valueEnum: {
        active: { text: '在线' },
        closed: { text: '已结束' },
        terminated: { text: '强制断开' },
        failed: { text: '失败' },
      },
      render: (_, r) => {
        const meta = STATUS_META[r.status] || { label: r.status, status: 'default' };
        return <Badge status={meta.status} text={meta.label} />;
      },
    },
    {
      title: '操作人',
      dataIndex: 'username',
      width: 120,
    },
    {
      title: '目标资产',
      dataIndex: 'assetName',
      search: false,
      render: (_, r) => (
        <Space direction="vertical" size={0}>
          <span style={{ fontWeight: 500 }}>{r.assetName}</span>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {r.assetAddress}:{r.port}
          </Typography.Text>
        </Space>
      ),
    },
    {
      title: '协议',
      dataIndex: 'protocol',
      width: 90,
      valueType: 'select',
      valueEnum: {
        ssh: { text: 'SSH' },
        telnet: { text: 'Telnet' },
      },
      render: (_, r) => (
        <Tag color={r.protocol === 'telnet' ? 'orange' : 'blue'}>{r.protocol.toUpperCase()}</Tag>
      ),
    },
    {
      title: '远端账号',
      dataIndex: 'remoteUsername',
      search: false,
      width: 120,
      render: (_, r) => r.remoteUsername || r.accountName || '-',
    },
    {
      title: '来源 IP',
      dataIndex: 'clientIp',
      search: false,
      width: 130,
    },
    {
      title: '开始时间',
      dataIndex: 'startedAt',
      search: false,
      width: 160,
      render: (_, r) =>
        Number(r.startedAt) > 0 ? dayjs(Number(r.startedAt) * 1000).format('YYYY-MM-DD HH:mm:ss') : '-',
    },
    {
      title: '结束 / 原因',
      search: false,
      ellipsis: true,
      render: (_, r) =>
        r.status === 'active'
          ? '运行中'
          : `${Number(r.endedAt) > 0 ? dayjs(Number(r.endedAt) * 1000).format('HH:mm:ss') : '-'} ${r.closeReason ? `(${r.closeReason})` : ''}`,
    },
    {
      title: '操作',
      valueType: 'option',
      width: 180,
      render: (_, r) => (
        <Space size={8}>
          {r.hasRecording && (
            <a onClick={() => setReplaySession(r)}>
              <PlayCircleOutlined /> 回放录像
            </a>
          )}
          {r.status === 'active' && access.isAdmin && (
            <a style={{ color: '#ff4d4f' }} onClick={() => setTermTarget(r)}>
              <StopOutlined /> 强制断开
            </a>
          )}
        </Space>
      ),
    },
  ];

  return (
    <PageContainer
      header={{
        title: '会话监控与录像',
        subTitle: '实时查看堡垒机在线会话、支持管理员强制断开与 asciicast v2 终端录像回放',
      }}
    >
      <StatisticCard.Group direction="row" style={{ marginBottom: 16 }}>
        <StatisticCard statistic={{ title: '当前在线会话', value: activeCount, status: 'processing' }} />
        <StatisticCard statistic={{ title: '历史会话总数', value: totalCount }} />
      </StatisticCard.Group>

      <ProTable<BastionSession>
        rowKey="id"
        actionRef={actionRef}
        columns={columns}
        search={{ labelWidth: 'auto' }}
        polling={15000}
        request={async (params) => {
          const res = await listBastionSessions({
            status: params.status,
            username: params.username,
            protocol: params.protocol,
            page: params.current || 1,
            pageSize: params.pageSize || 20,
          });
          setActiveCount(res.activeCount || 0);
          setTotalCount(Number(res.total || 0));
          return {
            data: res.items || [],
            success: true,
            total: Number(res.total || 0),
          };
        }}
      />

      <CastPlayerModal session={replaySession} onClose={() => setReplaySession(null)} />

      <Modal
        title={`强制断开会话：${termTarget?.assetName || ''}`}
        open={!!termTarget}
        onCancel={() => {
          setTermTarget(null);
          setTermReason('');
        }}
        onOk={handleTerminate}
        confirmLoading={terminating}
        okText="确认断开"
        okButtonProps={{ danger: true }}
      >
        <Input.TextArea
          rows={3}
          placeholder="请输入断开原因（记入审计日志）"
          value={termReason}
          onChange={(e) => setTermReason(e.target.value)}
        />
      </Modal>
    </PageContainer>
  );
};

export default SessionsPage;
