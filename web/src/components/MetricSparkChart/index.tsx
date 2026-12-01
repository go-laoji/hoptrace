import { Empty, Space, Typography } from 'antd';
import dayjs from 'dayjs';
import React from 'react';

export interface SeriesConfig {
  key: string;
  label: string;
  color: string;
  unit?: string;
}

interface MetricSparkChartProps {
  data: Record<string, any>[];
  series: SeriesConfig[];
  height?: number;
  title?: string;
}

/** 轻量无外部依赖多曲线 SVG 时序趋势图，支持设备健康/Ping 延迟与接口流量/错包可视化。 */
const MetricSparkChart: React.FC<MetricSparkChartProps> = ({
  data,
  series,
  height = 170,
  title,
}) => {
  if (!data || data.length === 0) {
    return <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无历史采样数据" />;
  }

  const width = 640;
  const padL = 42;
  const padR = 16;
  const padT = 14;
  const padB = 26;
  const chartW = width - padL - padR;
  const chartH = height - padT - padB;

  let maxVal = 0;
  for (const row of data) {
    for (const s of series) {
      const v = Number(row[s.key] || 0);
      if (v > maxVal) maxVal = v;
    }
  }
  if (maxVal <= 0) maxVal = 10;

  const xAt = (i: number) =>
    data.length === 1 ? padL + chartW / 2 : padL + (i / (data.length - 1)) * chartW;
  const yAt = (v: number) => padT + chartH - (Math.max(0, v) / maxVal) * chartH;

  const firstAt = data[0]?.at ? dayjs(Number(data[0].at) * 1000).format('HH:mm') : '';
  const midAt =
    data.length > 2 && data[Math.floor(data.length / 2)]?.at
      ? dayjs(Number(data[Math.floor(data.length / 2)].at) * 1000).format('HH:mm')
      : '';
  const lastAt = data[data.length - 1]?.at
    ? dayjs(Number(data[data.length - 1].at) * 1000).format('HH:mm')
    : '';

  return (
    <div style={{ width: '100%' }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 6 }}>
        {title ? <Typography.Text strong>{title}</Typography.Text> : <span />}
        <Space size={12} wrap>
          {series.map((s) => {
            const latest = Number(data[data.length - 1]?.[s.key] || 0);
            return (
              <span key={s.key} style={{ fontSize: 12, color: '#595959' }}>
                <span
                  style={{
                    display: 'inline-block',
                    width: 8,
                    height: 8,
                    borderRadius: '50%',
                    background: s.color,
                    marginRight: 4,
                  }}
                />
                {s.label}: <b>{Number.isInteger(latest) ? latest : latest.toFixed(2)}</b>
                {s.unit || ''}
              </span>
            );
          })}
        </Space>
      </div>
      <svg viewBox={`0 0 ${width} ${height}`} style={{ width: '100%', height, display: 'block' }}>
        {[0, 0.5, 1].map((r) => {
          const y = padT + chartH * (1 - r);
          const lbl = maxVal * r;
          return (
            <g key={r}>
              <line x1={padL} y1={y} x2={width - padR} y2={y} stroke="#f0f0f0" strokeDasharray="3 3" />
              <text x={padL - 6} y={y + 4} textAnchor="end" fontSize="10" fill="#8c8c8c">
                {lbl >= 100 ? Math.round(lbl) : lbl.toFixed(1)}
              </text>
            </g>
          );
        })}
        {series.map((s) => {
          const pts = data.map((row, i) => `${xAt(i).toFixed(1)},${yAt(Number(row[s.key] || 0)).toFixed(1)}`).join(' ');
          return (
            <g key={s.key}>
              <polyline fill="none" stroke={s.color} strokeWidth={2} points={pts} />
              {data.length <= 40 &&
                data.map((row, i) => {
                  const val = Number(row[s.key] || 0);
                  const ts = row.at ? dayjs(Number(row.at) * 1000).format('MM-DD HH:mm:ss') : '';
                  return (
                    <circle key={`${s.key}-${i}`} cx={xAt(i)} cy={yAt(val)} r={2.5} fill={s.color}>
                      <title>{`${s.label}: ${val}${s.unit || ''} (${ts})`}</title>
                    </circle>
                  );
                })}
            </g>
          );
        })}
        <text x={padL} y={height - 6} fontSize="10" fill="#8c8c8c">{firstAt}</text>
        {midAt && (
          <text x={padL + chartW / 2} y={height - 6} textAnchor="middle" fontSize="10" fill="#8c8c8c">
            {midAt}
          </text>
        )}
        <text x={width - padR} y={height - 6} textAnchor="end" fontSize="10" fill="#8c8c8c">
          {lastAt}
        </text>
      </svg>
    </div>
  );
};

export default MetricSparkChart;
