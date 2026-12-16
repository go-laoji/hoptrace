import { request as umiRequest } from '@umijs/max';

function toSnakeKey(k: string): string {
  return k.replace(/[A-Z]/g, (c) => `_${c.toLowerCase()}`).replace(/(\d+)/g, '_$1').replace(/__/g, '_');
}

function toCamelKey(k: string): string {
  return k.replace(/_([a-z0-9])/g, (_, c) => c.toUpperCase());
}

function mapKeys(val: any, fn: (k: string) => string): any {
  if (Array.isArray(val)) return val.map((v) => mapKeys(v, fn));
  if (val !== null && typeof val === 'object') {
    const out: Record<string, any> = {};
    for (const [k, v] of Object.entries(val)) {
      if (v === undefined) continue;
      out[fn(k)] = mapKeys(v, fn);
    }
    return out;
  }
  return val;
}

const TOKEN_KEY = 'hoptrace_token';

export const getToken = () => localStorage.getItem(TOKEN_KEY) || '';
export const setToken = (tok: string) => localStorage.setItem(TOKEN_KEY, tok);
export const clearToken = () => localStorage.removeItem(TOKEN_KEY);

async function request<T = any>(url: string, opts?: Record<string, any>): Promise<T> {
  const next: Record<string, any> = opts ? { ...opts } : {};
  if (next.params) next.params = mapKeys(next.params, toSnakeKey);
  if (next.data) next.data = mapKeys(next.data, toSnakeKey);
  const tok = getToken();
  if (tok) {
    next.headers = { ...(next.headers || {}), Authorization: `Bearer ${tok}` };
  }
  const res = await umiRequest(url, next);
  return mapKeys(res, toCamelKey) as T;
}

export interface KV {
  name: string;
  value: string | number;
}

export interface EndpointEvent {
  id: string;
  endpointId: string;
  mac: string;
  ip: string;
  name: string;
  type: string;
  detail: string;
  at: string;
}

export interface HotInterface {
  deviceId: string;
  deviceName: string;
  deviceIp: string;
  ifIndex: number;
  ifName: string;
  kind: string;
  speedMbps: string;
  inBps: string;
  outBps: string;
  totalBps: string;
  utilizationPct: number;
  inErrors: string;
  outErrors: string;
  peerKind: 'device' | 'endpoint' | 'neighbor' | '' | string;
  peerName: string;
  peerPort: string;
  peerId: string;
  level: 'critical' | 'warning' | 'normal' | string;
}

export interface DashboardData {
  devicesTotal: string;
  devicesOnline: string;
  devicesOffline: string;
  devicesUnmanaged: string;
  linksTotal: string;
  linksDown: string;
  linksStale: string;
  endpointsTotal: string;
  endpointsOnline: string;
  endpointsNew24h: string;
  endpointsUntrusted: string;
  devicesByRole: KV[];
  endpointsByType: KV[];
  recentEvents: EndpointEvent[];
  hotInterfaces?: HotInterface[];
}

export interface DeviceBoard {
  slot: number;
  subslot: number;
  name: string;
  prefix: string;
  portCount: number;
  startPort: number;
  uplinkPrefix: string;
  uplinkCount: number;
  uplinkStart: number;
}

export interface Device {
  id: string;
  name: string;
  mgmtIp: string;
  snmpPort: number;
  credentialId: string;
  managed: boolean;
  sysName: string;
  sysDescr: string;
  sysOid: string;
  vendor: string;
  family: string;
  model: string;
  osVersion: string;
  serial: string;
  role: string;
  roleManual: boolean;
  status: string;
  site: string;
  location: string;
  ips: string[];
  chassisMac: string;
  cpuUsage: number;
  memUsage: number;
  temperature: number;
  stackMembers: number;
  uptimeSeconds: string;
  lastPollAt: string;
  lastError: string;
  createdAt: string;
  interfaceCount: number;
  endpointCount: number;
  rackId?: string;
  rackUStart?: number;
  rackUHeight?: number;
  rackSide?: string;
  boards?: DeviceBoard[];
  writeCredentialId?: string;
  agentId?: string;
  poeBudgetW?: number;
  poeUsedW?: number;
  haRole?: string;
  haGroup?: string;
  pingRttMs?: number;
  pingLossPct?: number;
  pollPaused?: boolean;
}

export interface DeviceInterface {
  id: string;
  deviceId: string;
  ifIndex: number;
  name: string;
  descr: string;
  alias: string;
  speedMbps: string;
  adminStatus: string;
  operStatus: string;
  mac: string;
  kind: string;
  aggIfIndex: number;
  macCount: number;
  neighbor: string;
  inBps?: string;
  outBps?: string;
  utilizationPct?: number;
  inErrors?: string;
  outErrors?: string;
  stpState?: string;
  poeStatus?: string;
  poePowerW?: number;
  opticalPresent?: boolean;
  opticalRxDbm?: number;
  opticalTxDbm?: number;
  opticalTempC?: number;
  opticalBiasMa?: number;
  opticalSerial?: string;
  opticalModel?: string;
  pvid?: number;
  portMode?: string;
}

export interface InterfaceMetricPoint {
  at: string;
  inBps: string;
  outBps: string;
  utilizationPct: number;
  inErrors: string;
  outErrors: string;
}

export interface Credential {
  id: string;
  name: string;
  version: string;
  username: string;
  authProtocol: string;
  privProtocol: string;
  port: number;
  hasCommunity: boolean;
  hasAuthPassword: boolean;
  hasPrivPassword: boolean;
  createdAt: string;
}

export interface DiscoveryJob {
  id: string;
  status: string;
  seeds: string[];
  cidrs: string[];
  probed: number;
  total: number;
  found: number;
  log: string;
  startedAt: string;
  finishedAt: string;
}

export interface TopoNode {
  id: string;
  kind: 'device' | 'endpoint';
  refId: string;
  name: string;
  ip: string;
  role: string;
  family: string;
  status: string;
  vendor: string;
  model: string;
  type: string;
  managed: boolean;
  endpointCount: number;
  posX?: number;
  posY?: number;
  hasPos?: boolean;
}

export interface TopoLink {
  id: string;
  source: string;
  target: string;
  sourcePort: string;
  targetPort: string;
  kind: string;
  confidence: number;
  status: string;
  members: string[];
  inBps?: string;
  outBps?: string;
  utilizationPct?: number;
  manual?: boolean;
  rawId?: string;
  stpState?: string;
  note?: string;
}

export interface TopologyData {
  nodes: TopoNode[];
  links: TopoLink[];
}

export interface Endpoint {
  id: string;
  mac: string;
  ip: string;
  ips: string[];
  vendor: string;
  type: string;
  typeManual: boolean;
  name: string;
  owner: string;
  tags: string[];
  status: string;
  trust: string;
  deviceId: string;
  deviceName: string;
  ifIndex: number;
  ifName: string;
  vlan: number;
  firstSeen: string;
  lastSeen: string;
  remark: string;
  accessType?: 'wired' | 'wireless';
  ssid?: string;
  apName?: string;
  rssi?: number;
  rackable?: boolean;
  rackId?: string;
  rackUStart?: number;
  rackUHeight?: number;
  rackSide?: string;
  site?: string;
  portSpeedMbps?: string | number;
}

export interface EndpointLocation {
  id: string;
  deviceId: string;
  deviceName: string;
  ifIndex: number;
  ifName: string;
  vlan: number;
  since: string;
  until: string;
}

export interface EndpointDetail {
  endpoint: Endpoint;
  locations: EndpointLocation[];
  events: EndpointEvent[];
}

// ---------- API 调用 ----------

export const getDashboard = () => request<DashboardData>('/api/v1/dashboard');

export const listDevices = (params: {
  keyword?: string;
  status?: string;
  family?: string;
  role?: string;
  site?: string;
  page?: number;
  pageSize?: number;
}) => request<{ items: Device[]; total: string }>('/api/v1/devices', { params });

export const getDevice = (id: string) => request<Device>(`/api/v1/devices/${id}`);

export const createDevice = (data: {
  name?: string;
  mgmtIp: string;
  snmpPort?: number;
  credentialId: string | number;
  site?: string;
  location?: string;
  writeCredentialId?: string | number;
  agentId?: string | number;
}) =>
  request<Device>('/api/v1/devices', {
    method: 'POST',
    data: {
      ...data,
      credentialId: Number(data.credentialId || 0),
      writeCredentialId: Number(data.writeCredentialId || 0),
      agentId: Number(data.agentId || 0),
    },
  });

export const updateDevice = (
  id: string,
  data: {
    name?: string;
    credentialId?: string | number;
    role?: string;
    site?: string;
    location?: string;
    writeCredentialId?: string | number;
    writeCredentialSpecified?: boolean;
    agentId?: string | number;
    agentSpecified?: boolean;
    pollPaused?: boolean;
    pollPausedSpecified?: boolean;
  },
) =>
  request<Device>(`/api/v1/devices/${id}`, {
    method: 'PUT',
    data: {
      ...data,
      credentialId: data.credentialId !== undefined ? Number(data.credentialId || 0) : undefined,
      writeCredentialId: data.writeCredentialId !== undefined ? Number(data.writeCredentialId || 0) : undefined,
      agentId: data.agentId !== undefined ? Number(data.agentId || 0) : undefined,
    },
  });

export const deleteDevice = (id: string) =>
  request(`/api/v1/devices/${id}`, { method: 'DELETE' });

export const pollDevice = (id: string) =>
  request<Device>(`/api/v1/devices/${id}/poll`, { method: 'POST', data: {} });

export const listInterfaces = (deviceId: string) =>
  request<{ items: DeviceInterface[] }>(`/api/v1/devices/${deviceId}/interfaces`);

export const listCredentials = () => request<{ items: Credential[] }>('/api/v1/credentials');

export const createCredential = (data: Record<string, any>) =>
  request<Credential>('/api/v1/credentials', { method: 'POST', data });

export const updateCredential = (id: string, data: Record<string, any>) =>
  request<Credential>(`/api/v1/credentials/${id}`, { method: 'PUT', data });

export const deleteCredential = (id: string) =>
  request(`/api/v1/credentials/${id}`, { method: 'DELETE' });

export const startDiscovery = (data: {
  seeds: string[];
  cidrs: string[];
  credentialIds?: string[];
  expandNeighbors: boolean;
  maxDevices?: number;
  site?: string;
}) => request<DiscoveryJob>('/api/v1/discovery/jobs', { method: 'POST', data });

export const listDiscoveryJobs = (limit = 20) =>
  request<{ items: DiscoveryJob[] }>('/api/v1/discovery/jobs', { params: { limit } });

export const getTopology = (params: {
  expandDeviceIds?: string[];
  includeAllEndpoints?: boolean;
  site?: string;
}) => request<TopologyData>('/api/v1/topology', { params });

export const rebuildTopology = () =>
  request('/api/v1/topology/rebuild', { method: 'POST', data: {} });

export const listEndpoints = (params: {
  keyword?: string;
  status?: string;
  trust?: string;
  type?: string;
  deviceId?: string;
  accessType?: string;
  rackable?: string;
  site?: string;
  page?: number;
  pageSize?: number;
}) => request<{ items: Endpoint[]; total: string }>('/api/v1/endpoints', { params });

export const getEndpointDetail = (id: string) =>
  request<EndpointDetail>(`/api/v1/endpoints/${id}`);

export const updateEndpoint = (
  id: string,
  data: {
    name?: string;
    owner?: string;
    tags?: string[];
    trust?: string;
    type?: string;
    remark?: string;
    rackable?: boolean;
    rackableSpecified?: boolean;
    site?: string;
    siteSpecified?: boolean;
  },
) => request<Endpoint>(`/api/v1/endpoints/${id}`, { method: 'PUT', data });

export const deleteEndpoint = (id: string) =>
  request(`/api/v1/endpoints/${id}`, { method: 'DELETE' });

export const listEvents = (params: {
  endpointId?: string;
  type?: string;
  page?: number;
  pageSize?: number;
}) => request<{ items: EndpointEvent[]; total: string }>('/api/v1/events', { params });

// ---------- 鉴权与用户 ----------

export interface AuthUser {
  id: string;
  username: string;
  displayName: string;
  role: 'admin' | 'operator' | 'viewer';
  allowedSites?: string[];
  authSource?: string;
  createdAt: string;
}

export const logout = async () => {
  clearToken();
};

export const getOidcConfig = () =>
  request<{ enabled: boolean; providerName: string; authUrl: string }>('/api/v1/auth/oidc/config', {
    skipErrorHandler: true,
  });

export const updateUserRole = (id: string, data: { role: string; displayName?: string }) =>
  request<AuthUser>(`/api/v1/users/${id}`, { method: 'PUT', data });

export const resetUserPassword = (id: string, newPassword: string) =>
  request(`/api/v1/users/${id}/reset-password`, { method: 'POST', data: { newPassword } });

export const updateUserSites = (id: string, allowedSites: string[]) =>
  request<AuthUser>(`/api/v1/users/${id}`, {
    method: 'PUT',
    data: { allowedSites, allowedSitesSpecified: true },
  });

export interface AuditLogEntry {
  id: string;
  username: string;
  role: string;
  method: string;
  path: string;
  action: string;
  resourceType: string;
  resourceId: string;
  clientIp: string;
  statusCode: number;
  detail: string;
  createdAt: string;
}

export const listAuditLogs = (params: {
  username?: string;
  action?: string;
  resourceType?: string;
  page?: number;
  pageSize?: number;
}) => request<{ items: AuditLogEntry[]; total: string }>('/api/v1/audit-logs', { params });

export const login = (data: { username: string; password: string }) =>
  request<{ token: string; expiresAt: string; user: AuthUser }>('/api/v1/auth/login', {
    method: 'POST',
    data,
  });

export const getCurrentUser = () =>
  request<{ authEnabled: boolean; user?: AuthUser }>('/api/v1/auth/me', {
    skipErrorHandler: true,
  });

export const changePassword = (data: { oldPassword: string; newPassword: string }) =>
  request('/api/v1/auth/password', { method: 'POST', data });

export const listUsers = () => request<{ items: AuthUser[] }>('/api/v1/users');

export const createUser = (data: {
  username: string;
  password: string;
  displayName?: string;
  role: string;
}) => request<AuthUser>('/api/v1/users', { method: 'POST', data });

export const deleteUser = (id: string) =>
  request(`/api/v1/users/${id}`, { method: 'DELETE' });

// ---------- M2 端口管控、审批与写凭据 ----------

export interface ControlAction {
  id: string;
  action: string;
  deviceId: string;
  deviceName: string;
  ifIndex: number;
  ifName: string;
  endpointId: string;
  endpointMac: string;
  paramValue: string;
  prevValue: string;
  protocol: string;
  dryRunPreview: string;
  rollbackPreview: string;
  status: string;
  reason: string;
  requestedBy: string;
  approvedBy: string;
  resultLog: string;
  createdAt: string;
  executedAt: string;
  rolledBackAt: string;
}

export interface WriteCredential {
  id: string;
  name: string;
  protocol: string;
  username: string;
  port: number;
  hasPassword: boolean;
  nacWebhookUrl: string;
  createdAt: string;
}

export const listControlActions = (params: {
  status?: string;
  deviceId?: string;
  page?: number;
  pageSize?: number;
}) => request<{ items: ControlAction[]; total: string }>('/api/v1/control/actions', { params });

export const createControlAction = (data: {
  action: string;
  deviceId?: string;
  ifIndex?: number;
  endpointId?: string;
  paramValue?: string;
  protocol?: string;
  reason?: string;
  dryRunOnly?: boolean;
}) => request<ControlAction>('/api/v1/control/actions', { method: 'POST', data });

export const approveControlAction = (id: string, autoExecute = true) =>
  request<ControlAction>(`/api/v1/control/actions/${id}/approve`, {
    method: 'POST',
    data: { autoExecute },
  });

export const rejectControlAction = (id: string, reason = '') =>
  request<ControlAction>(`/api/v1/control/actions/${id}/reject`, {
    method: 'POST',
    data: { reason },
  });

export const executeControlAction = (id: string) =>
  request<ControlAction>(`/api/v1/control/actions/${id}/execute`, {
    method: 'POST',
    data: {},
  });

export const rollbackControlAction = (id: string) =>
  request<ControlAction>(`/api/v1/control/actions/${id}/rollback`, {
    method: 'POST',
    data: {},
  });

export const listWriteCredentials = () =>
  request<{ items: WriteCredential[] }>('/api/v1/control/credentials');

export const saveWriteCredential = (data: Record<string, any>) =>
  request<WriteCredential>('/api/v1/control/credentials', { method: 'POST', data });

export const deleteWriteCredential = (id: string) =>
  request(`/api/v1/control/credentials/${id}`, { method: 'DELETE' });

// ---------- SSE 实时事件订阅 ----------

export interface LiveEvent {
  type: string;
  source?: string;
  device?: string;
  message?: string;
  at: number;
}

export function subscribeLiveEvents(
  onUpdate: (ev: LiveEvent) => void,
  onStatus?: (connected: boolean) => void,
): () => void {
  const tok = getToken();
  const url = tok
    ? `/api/v1/events/stream?token=${encodeURIComponent(tok)}`
    : '/api/v1/events/stream';
  const es = new EventSource(url);
  es.addEventListener('connected', () => onStatus?.(true));
  es.onopen = () => onStatus?.(true);
  es.onerror = () => onStatus?.(false);
  es.addEventListener('topology_updated', (e: MessageEvent) => {
    try {
      onUpdate(JSON.parse(e.data) as LiveEvent);
    } catch {
      onUpdate({ type: 'topology_updated', at: Math.floor(Date.now() / 1000) });
    }
  });
  return () => es.close();
}

// ---------- M3: 路径追踪 / 布局保存 / 接口速率 / 批量导入 / 告警 / Syslog / IPAM / 配置备份 ----------

export interface PathHop {
  nodeId: string;
  kind: string;
  name: string;
  ip: string;
  role: string;
  inPort: string;
  outPort: string;
  linkId: string;
}

export interface TracePathReply {
  found: boolean;
  message: string;
  hops: PathHop[];
  nodeIds: string[];
  linkIds: string[];
}

export const tracePath = (source: string, target = '') =>
  request<TracePathReply>('/api/v1/topology/trace', { params: { source, target } });

export const saveTopologyLayout = (
  positions: { deviceId: string; x: number; y: number }[],
  site = '',
) => request('/api/v1/topology/layout', { method: 'POST', data: { positions, site } });

export const resetTopologyLayout = (site = '') =>
  request('/api/v1/topology/layout', { method: 'DELETE', params: site ? { site } : undefined });

export const listInterfaceMetrics = (deviceId: string, ifIndex: number, limit = 30) =>
  request<{ items: InterfaceMetricPoint[] }>(`/api/v1/devices/${deviceId}/interfaces/${ifIndex}/metrics`, {
    params: { limit },
  });

export const saveDeviceBoards = (deviceId: string, boards: DeviceBoard[]) =>
  request<Device>(`/api/v1/devices/${deviceId}/boards`, { method: 'PUT', data: { boards } });

export const batchImportEndpoints = (items: {
  mac: string;
  name?: string;
  owner?: string;
  tags?: string[];
  trust?: string;
  type?: string;
  remark?: string;
}[]) =>
  request<{ updated: number; skipped: number; errors: string[] }>('/api/v1/endpoints/import', {
    method: 'POST',
    data: { items },
  });

export interface AlertItem {
  id: string;
  kind: string;
  severity: string;
  title: string;
  message: string;
  targetKey: string;
  deviceId: string;
  endpointId: string;
  status: string;
  ackedBy: string;
  site?: string;
  suppressed?: boolean;
  suppressedBy?: string;
  resolvedAt?: string;
  createdAt: string;
  updatedAt: string;
}

export interface AlertChannel {
  id: string;
  name: string;
  kind: string;
  webhookUrl: string;
  enabled: boolean;
  kinds: string[];
  hasSecret?: boolean;
  smtpHost?: string;
  smtpPort?: number;
  smtpUsername?: string;
  smtpFrom?: string;
  smtpTo?: string[];
  smtpTls?: boolean;
  createdAt: string;
}

export interface MaintenanceWindow {
  id: string;
  name: string;
  site: string;
  deviceIds: string[];
  startAt: string;
  endAt: string;
  reason: string;
  createdBy: string;
  enabled: boolean;
  createdAt: string;
}

export const listMaintenanceWindows = () =>
  request<{ items: MaintenanceWindow[] }>('/api/v1/alerts/maintenance-windows');

export const saveMaintenanceWindow = (data: Record<string, any>) =>
  request<MaintenanceWindow>('/api/v1/alerts/maintenance-windows', { method: 'POST', data });

export const deleteMaintenanceWindow = (id: string) =>
  request(`/api/v1/alerts/maintenance-windows/${id}`, { method: 'DELETE' });

export interface SyslogEntry {
  id: string;
  sourceIp: string;
  deviceId: string;
  deviceName: string;
  severity: number;
  facility: string;
  tag: string;
  message: string;
  receivedAt: string;
}

export const listAlerts = (params: { status?: string; severity?: string; kind?: string; page?: number; pageSize?: number }) =>
  request<{ items: AlertItem[]; total: string }>('/api/v1/alerts', { params });

export const ackAlert = (id: string) =>
  request<AlertItem>(`/api/v1/alerts/${id}/ack`, { method: 'POST', data: {} });

export const resolveAlert = (id: string) =>
  request<AlertItem>(`/api/v1/alerts/${id}/resolve`, { method: 'POST', data: {} });

export const listAlertChannels = () => request<{ items: AlertChannel[] }>('/api/v1/alerts/channels');

export const saveAlertChannel = (data: Record<string, any>) =>
  request<AlertChannel>('/api/v1/alerts/channels', { method: 'POST', data });

export const deleteAlertChannel = (id: string) =>
  request(`/api/v1/alerts/channels/${id}`, { method: 'DELETE' });

export const testAlertChannel = (id: string) =>
  request<{ ok: boolean; detail: string }>(`/api/v1/alerts/channels/${id}/test`, { method: 'POST', data: {} });

export const listSyslogs = (params: { keyword?: string; sourceIp?: string; maxSeverity?: number; page?: number; pageSize?: number }) =>
  request<{ items: SyslogEntry[]; total: string }>('/api/v1/syslogs', { params });

export interface SubnetSummary {
  id?: string;
  cidr: string;
  name?: string;
  vlan?: number;
  site?: string;
  gateway?: string;
  dhcpStart?: string;
  dhcpEnd?: string;
  description?: string;
  managed?: boolean;
  reservedHosts?: number;
  totalHosts: number;
  usedHosts: number;
  freeHosts: number;
  usagePct: number;
  conflictCount: number;
  gatewayDevice: string;
}

export interface IpLease {
  ip: string;
  used: boolean;
  mac: string;
  macs: string[];
  conflict: boolean;
  vendor: string;
  endpointName: string;
  deviceName: string;
  ifName: string;
  reserved?: boolean;
  reservationKind?: string;
  reservationNote?: string;
  pingAlive?: boolean;
  compliance?: string;
}

export interface NetworkAnomaly {
  kind: string;
  severity: string;
  target: string;
  detail: string;
  deviceId: string;
  deviceName: string;
  ifName: string;
}

export const listSubnets = () => request<{ items: SubnetSummary[] }>('/api/v1/ipam/subnets');

export const getSubnetDetail = (cidr: string) =>
  request<{ summary: SubnetSummary; leases: IpLease[] }>('/api/v1/ipam/subnet', { params: { cidr } });

export const listAnomalies = () => request<{ items: NetworkAnomaly[] }>('/api/v1/ipam/anomalies');

export interface ConfigBackup {
  id: string;
  deviceId: string;
  deviceName: string;
  sha256: string;
  sizeBytes: number;
  changed: boolean;
  trigger: string;
  status: string;
  error: string;
  createdAt: string;
}

export interface DiffLine {
  kind: 'context' | 'add' | 'del';
  oldLine: number;
  newLine: number;
  text: string;
}

export const listBackups = (params: { deviceId?: string; page?: number; pageSize?: number }) =>
  request<{ items: ConfigBackup[]; total: string }>('/api/v1/backups', { params });

export const runBackup = (deviceId: string) =>
  request<ConfigBackup>('/api/v1/backups/run', { method: 'POST', data: { deviceId } });

export const getBackupDetail = (id: string) =>
  request<{ meta: ConfigBackup; content: string }>(`/api/v1/backups/${id}`);

export const diffBackups = (fromId: string, toId: string) =>
  request<{ from: ConfigBackup; to: ConfigBackup; added: number; removed: number; lines: DiffLine[] }>(
    '/api/v1/backups/diff',
    { params: { fromId, toId } },
  );

// ---------- 机房 / 办公区管理 ----------

export interface Site {
  id: string;
  name: string;
  code: string;
  type: 'datacenter' | 'office' | 'branch' | 'campus' | string;
  address: string;
  contact: string;
  cidrs: string[];
  description: string;
  deviceCount: number;
  onlineDeviceCount: number;
  endpointCount: number;
  createdAt: string;
}

export const listSites = (params?: { keyword?: string; type?: string }) =>
  request<{ items: Site[] }>('/api/v1/sites', { params });

export const getSite = (id: string) => request<Site>(`/api/v1/sites/${id}`);

export const createSite = (data: {
  name: string;
  code?: string;
  type?: string;
  address?: string;
  contact?: string;
  cidrs?: string[];
  description?: string;
}) => request<Site>('/api/v1/sites', { method: 'POST', data });

export const updateSite = (
  id: string,
  data: {
    name: string;
    code?: string;
    type?: string;
    address?: string;
    contact?: string;
    cidrs?: string[];
    description?: string;
  },
) => request<Site>(`/api/v1/sites/${id}`, { method: 'PUT', data });

export const deleteSite = (id: string) =>
  request(`/api/v1/sites/${id}`, { method: 'DELETE' });

export const assignSiteDevices = (id: string, deviceIds: string[]) =>
  request(`/api/v1/sites/${id}/devices`, { method: 'POST', data: { deviceIds } });

// ---------- 机柜与 3D 可视化管理 ----------

export interface Rack {
  id: string;
  siteId: string;
  siteName: string;
  name: string;
  code: string;
  row: number;
  col: number;
  uHeight: number;
  widthMm: number;
  depthMm: number;
  maxPowerW: number;
  status: 'normal' | 'warning' | 'offline' | string;
  description: string;
  usedU: number;
  freeU: number;
  deviceCount: number;
  onlineDeviceCount: number;
  createdAt: string;
}

export interface RackLink {
  id: string;
  key: string;
  aDeviceId: string;
  aDeviceName: string;
  aRackId: string;
  aIfName: string;
  bDeviceId: string;
  bDeviceName: string;
  bRackId: string;
  bIfName: string;
  kind: string;
  status: 'up' | 'down' | 'stale' | string;
  members: string[];
  aIsEndpoint?: boolean;
  bIsEndpoint?: boolean;
}

export interface RackScene {
  racks: Rack[];
  devices: Device[];
  links: RackLink[];
  interfaces?: DeviceInterface[];
  endpoints?: Endpoint[];
}

export const listRacks = (params?: { siteId?: string; keyword?: string; status?: string }) =>
  request<{ items: Rack[] }>('/api/v1/racks', { params });

export const getRack = (id: string) => request<Rack>(`/api/v1/racks/${id}`);

export const createRack = (data: {
  siteId?: string | number;
  name: string;
  code?: string;
  row?: number;
  col?: number;
  uHeight?: number;
  widthMm?: number;
  depthMm?: number;
  maxPowerW?: number;
  status?: string;
  description?: string;
}) =>
  request<Rack>('/api/v1/racks', {
    method: 'POST',
    data: { ...data, siteId: Number(data.siteId || 0) },
  });

export const updateRack = (
  id: string,
  data: {
    siteId?: string | number;
    name: string;
    code?: string;
    row?: number;
    col?: number;
    uHeight?: number;
    widthMm?: number;
    depthMm?: number;
    maxPowerW?: number;
    status?: string;
    description?: string;
  },
) =>
  request<Rack>(`/api/v1/racks/${id}`, {
    method: 'PUT',
    data: { ...data, siteId: Number(data.siteId || 0) },
  });

export const deleteRack = (id: string) =>
  request(`/api/v1/racks/${id}`, { method: 'DELETE' });

export const mountRackDevice = (
  rackId: string,
  data: { deviceId: string | number; uStart: number; uHeight: number; side?: 'front' | 'rear' },
) =>
  request<Device>(`/api/v1/racks/${rackId}/mount`, {
    method: 'POST',
    data: { ...data, deviceId: Number(data.deviceId || 0) },
  });

export const unmountRackDevice = (rackId: string, deviceId: string) =>
  request(`/api/v1/racks/${rackId}/devices/${deviceId}`, { method: 'DELETE' });

export const mountRackEndpoint = (
  rackId: string,
  data: { endpointId: string | number; uStart: number; uHeight: number; side?: 'front' | 'rear' },
) =>
  request<Endpoint>(`/api/v1/racks/${rackId}/mount-endpoint`, {
    method: 'POST',
    data: { ...data, endpointId: Number(data.endpointId || 0) },
  });

export const unmountRackEndpoint = (rackId: string, endpointId: string) =>
  request(`/api/v1/racks/${rackId}/endpoints/${endpointId}`, { method: 'DELETE' });

export const getRackScene = (params?: { siteId?: string; rackId?: string }) =>
  request<RackScene>('/api/v1/rack-scene', { params });

// ---------- 办公区 3D 工位与房间布局管理 ----------

export interface OfficeZone {
  id: string;
  siteId: string;
  siteName: string;
  name: string;
  code: string;
  kind: 'open_zone' | 'room' | 'closet' | string;
  rows: number;
  cols: number;
  posX: number;
  posZ: number;
  rotationDeg?: number;
  widthM: number;
  depthM: number;
  color: string;
  description: string;
  seatCount: number;
  assignedCount: number;
  createdAt: string;
}

export interface OfficeSeat {
  id: string;
  siteId: string;
  zoneId: string;
  row: number;
  col: number;
  label: string;
  endpointId: string;
  deviceId: string;
  remark: string;
}

export interface OfficeScene {
  zones: OfficeZone[];
  seats: OfficeSeat[];
  endpoints: Endpoint[];
  devices: Device[];
}

export const listOfficeZones = (siteId: string) =>
  request<{ items: OfficeZone[] }>('/api/v1/office-zones', { params: { siteId } });

export const createOfficeZone = (data: {
  siteId: string | number;
  name: string;
  code?: string;
  kind?: 'open_zone' | 'room' | 'closet' | string;
  rows?: number;
  cols?: number;
  posX?: number;
  posZ?: number;
  rotationDeg?: number;
  widthM?: number;
  depthM?: number;
  color?: string;
  description?: string;
}) =>
  request<OfficeZone>('/api/v1/office-zones', {
    method: 'POST',
    data: { ...data, siteId: Number(data.siteId || 0) },
  });

export const updateOfficeZone = (
  id: string,
  data: {
    name: string;
    code?: string;
    kind?: 'open_zone' | 'room' | 'closet' | string;
    rows?: number;
    cols?: number;
    posX?: number;
    posZ?: number;
    rotationDeg?: number;
    widthM?: number;
    depthM?: number;
    color?: string;
    description?: string;
  },
) => request<OfficeZone>(`/api/v1/office-zones/${id}`, { method: 'PUT', data });

export const deleteOfficeZone = (id: string) =>
  request(`/api/v1/office-zones/${id}`, { method: 'DELETE' });

export const assignOfficeSeat = (
  zoneId: string,
  data: {
    row: number;
    col: number;
    label?: string;
    endpointId?: string | number;
    deviceId?: string | number;
    remark?: string;
  },
) =>
  request<OfficeSeat>(`/api/v1/office-zones/${zoneId}/seats/assign`, {
    method: 'POST',
    data: {
      ...data,
      endpointId: Number(data.endpointId || 0),
      deviceId: Number(data.deviceId || 0),
    },
  });

export const clearOfficeSeat = (zoneId: string, row: number, col: number) =>
  request(`/api/v1/office-zones/${zoneId}/seats/${row}/${col}`, { method: 'DELETE' });

export const getOfficeScene = (siteId: string) =>
  request<OfficeScene>('/api/v1/office-scene', { params: { siteId } });

// ---------- M4: 设备时序/路由/VRRP/无线AP / 拓扑快照与手工链路 / IPAM 增强 / 远程 Agent / 巡检报告 ----------

export interface DeviceMetricPoint {
  at: string;
  cpuUsage: number;
  memUsage: number;
  temperature: number;
  pingRttMs: number;
  pingLossPct: number;
  poeUsedW: number;
}

export interface RouteEntry {
  destCidr: string;
  nextHop: string;
  ifIndex: number;
  ifName: string;
  protocol: string;
  metric: number;
}

export interface VrrpGroup {
  vrid: number;
  ifIndex: number;
  ifName: string;
  state: string;
  virtualIp: string;
  priority: number;
}

export interface WirelessAP {
  id: string;
  acDeviceId: string;
  acName: string;
  name: string;
  mac: string;
  ip: string;
  model: string;
  serial: string;
  status: string;
  clientCount: number;
  channel2g: number;
  channel5g: number;
  utilPct: number;
  groupName: string;
  site: string;
  uptimeSecs: string;
  lastSeen: string;
}

export const listDeviceMetrics = (deviceId: string, limit = 60) =>
  request<{ items: DeviceMetricPoint[] }>(`/api/v1/devices/${deviceId}/metrics`, { params: { limit } });

export const listDeviceRoutes = (deviceId: string) =>
  request<{ routes: RouteEntry[]; vrrpGroups: VrrpGroup[]; haRole?: string; haGroup?: string }>(
    `/api/v1/devices/${deviceId}/routes`,
  );

export const listWirelessAPs = (params?: { acDeviceId?: string; site?: string; status?: string; keyword?: string }) =>
  request<{ items: WirelessAP[]; total?: string }>('/api/v1/wireless-aps', { params });

export const createManualLink = (data: {
  aDeviceId: number | string;
  aIfIndex?: number;
  aIfName?: string;
  bDeviceId: number | string;
  bIfIndex?: number;
  bIfName?: string;
  kind?: string;
  status?: string;
  note?: string;
}) =>
  request<TopoLink>('/api/v1/topology/links', {
    method: 'POST',
    data: { ...data, aDeviceId: Number(data.aDeviceId), bDeviceId: Number(data.bDeviceId) },
  });

export const deleteManualLink = (id: string) =>
  request(`/api/v1/topology/links/${id}`, { method: 'DELETE' });

export interface TopologySnapshot {
  id: string;
  name: string;
  site: string;
  nodeCount: number;
  linkCount: number;
  createdBy: string;
  createdAt: string;
}

export interface TopologyDiffItem {
  change: 'added' | 'removed' | 'changed' | string;
  targetType: 'node' | 'link' | string;
  key: string;
  name: string;
  before: string;
  after: string;
}

export interface TopologyDiffReply {
  from: TopologySnapshot;
  to: TopologySnapshot;
  addedNodes: number;
  removedNodes: number;
  changedNodes: number;
  addedLinks: number;
  removedLinks: number;
  changedLinks: number;
  items: TopologyDiffItem[];
}

export const listTopologySnapshots = (params?: { site?: string; limit?: number }) =>
  request<{ items: TopologySnapshot[] }>('/api/v1/topology/snapshots', { params });

export const createTopologySnapshot = (data: { name?: string; site?: string }) =>
  request<TopologySnapshot>('/api/v1/topology/snapshots', { method: 'POST', data });

export const deleteTopologySnapshot = (id: string) =>
  request(`/api/v1/topology/snapshots/${id}`, { method: 'DELETE' });

export const diffTopologySnapshots = (params: { fromId: string; toId?: string; site?: string }) =>
  request<TopologyDiffReply>('/api/v1/topology/snapshots/diff', { params });

export interface IpReservation {
  id: string;
  cidr: string;
  ip: string;
  kind: string;
  hostname: string;
  mac: string;
  owner: string;
  remark: string;
  createdAt: string;
}

export interface IpBinding {
  id: string;
  ip: string;
  mac: string;
  deviceId: string;
  deviceName: string;
  ifIndex: number;
  ifName: string;
  site: string;
  owner: string;
  remark: string;
  autoBlock: boolean;
  status: 'compliant' | 'violated' | 'offline' | string;
  violationDetail: string;
  createdAt: string;
}

export interface IpHistoryEntry {
  id: string;
  ip: string;
  mac: string;
  endpointName: string;
  deviceId: string;
  deviceName: string;
  ifName: string;
  firstSeen: string;
  lastSeen: string;
}

export const saveSubnet = (data: Record<string, any>) =>
  request<SubnetSummary>('/api/v1/ipam/subnets', { method: 'POST', data });

export const deleteSubnet = (id: string) =>
  request(`/api/v1/ipam/subnets/${id}`, { method: 'DELETE' });

export const listIpReservations = (cidr = '') =>
  request<{ items: IpReservation[] }>('/api/v1/ipam/reservations', { params: cidr ? { cidr } : undefined });

export const saveIpReservation = (data: Record<string, any>) =>
  request<IpReservation>('/api/v1/ipam/reservations', { method: 'POST', data });

export const deleteIpReservation = (id: string) =>
  request(`/api/v1/ipam/reservations/${id}`, { method: 'DELETE' });

export const listIpBindings = (params?: { site?: string; status?: string; keyword?: string }) =>
  request<{ items: IpBinding[] }>('/api/v1/ipam/bindings', { params });

export const saveIpBinding = (data: Record<string, any>) =>
  request<IpBinding>('/api/v1/ipam/bindings', { method: 'POST', data });

export const deleteIpBinding = (id: string) =>
  request(`/api/v1/ipam/bindings/${id}`, { method: 'DELETE' });

export const getIpHistory = (ip: string) =>
  request<{ items: IpHistoryEntry[] }>('/api/v1/ipam/history', { params: { ip } });

export const scanSubnet = (cidr: string) =>
  request<{ cidr: string; probed: number; alive: number; aliveIps: string[]; newlySeenIps: string[]; scannedAt: string }>(
    '/api/v1/ipam/subnets/scan',
    { method: 'POST', data: { cidr } },
  );

export interface AgentItem {
  id: string;
  name: string;
  site: string;
  tokenPrefix: string;
  status: 'online' | 'offline' | 'disabled' | string;
  version: string;
  hostname: string;
  ip: string;
  description: string;
  deviceCount: number;
  lastHeartbeatAt: string;
  createdAt: string;
}

export interface AgentTaskItem {
  id: string;
  agentId: string;
  agentName: string;
  kind: string;
  deviceId: string;
  deviceIp: string;
  status: string;
  error: string;
  createdAt: string;
  startedAt: string;
  finishedAt: string;
}

export const listAgents = (params?: { site?: string; status?: string }) =>
  request<{ items: AgentItem[] }>('/api/v1/agents', { params });

export const createAgent = (data: { name: string; site?: string; description?: string }) =>
  request<{ agent: AgentItem; token: string }>('/api/v1/agents', { method: 'POST', data });

export const updateAgent = (id: string, data: { name: string; site?: string; description?: string; enabled?: boolean }) =>
  request<AgentItem>(`/api/v1/agents/${id}`, { method: 'PUT', data });

export const deleteAgent = (id: string) =>
  request(`/api/v1/agents/${id}`, { method: 'DELETE' });

export const rotateAgentToken = (id: string) =>
  request<{ agent: AgentItem; token: string }>(`/api/v1/agents/${id}/rotate-token`, { method: 'POST', data: {} });

export const listAgentTasks = (params?: { agentId?: string; status?: string; limit?: number }) =>
  request<{ items: AgentTaskItem[] }>('/api/v1/agents/tasks', { params });

export interface ReportRiskItem {
  category: string;
  severity: string;
  target: string;
  detail: string;
  suggestion: string;
}

export interface InspectionReport {
  id: string;
  title: string;
  site: string;
  period: string;
  healthScore: number;
  summary: string;
  devicesTotal: string;
  devicesOnline: string;
  devicesOffline: string;
  endpointsTotal: string;
  endpointsOnline: string;
  openAlerts: string;
  criticalAlerts: string;
  ipConflicts: string;
  bindingViolations: string;
  opticalWarnings: string;
  backupChanges7d: string;
  risks: ReportRiskItem[];
  topInterfaces: HotInterface[];
  contentMarkdown: string;
  createdBy: string;
  createdAt: string;
}

export const listReports = (params?: { site?: string; page?: number; pageSize?: number }) =>
  request<{ items: InspectionReport[]; total: string }>('/api/v1/reports', { params });

export const generateReport = (data: { title?: string; site?: string; period?: string }) =>
  request<InspectionReport>('/api/v1/reports/generate', { method: 'POST', data });

export const getReport = (id: string) => request<InspectionReport>(`/api/v1/reports/${id}`);

export const deleteReport = (id: string) =>
  request(`/api/v1/reports/${id}`, { method: 'DELETE' });

/** 通用全量分页拉取助手，消除前端 pageSize: 500 硬编码截断。 */
export async function fetchAllPages<T>(
  fetcher: (page: number, pageSize: number) => Promise<{ items?: T[]; total?: string | number }>,
  pageSize = 200,
  maxPages = 50,
): Promise<T[]> {
  const all: T[] = [];
  for (let page = 1; page <= maxPages; page++) {
    const res = await fetcher(page, pageSize);
    const chunk = res.items || [];
    all.push(...chunk);
    const total = Number(res.total || 0);
    if (chunk.length < pageSize || (total > 0 && all.length >= total)) {
      break;
    }
  }
  return all;
}

// ==================== Bastion: Vault & Assets ====================

export interface VaultSecret {
  id: string;
  name: string;
  type: 'password' | 'ssh_key' | 'snmp' | string;
  username: string;
  description: string;
  hasSecret: boolean;
  hasPassphrase: boolean;
  keyVersion: number;
  sourceCredId: string;
  boundAccounts: string;
  createdBy: string;
  rotatedAt: string;
  createdAt: string;
  updatedAt: string;
}

export interface SaveVaultSecretPayload {
  name: string;
  type: string;
  username?: string;
  secretValue?: string;
  passphrase?: string;
  description?: string;
}

export interface RevealSecretReply {
  id: string;
  name: string;
  type: string;
  username: string;
  secretValue: string;
  passphrase: string;
}

export const listVaultSecrets = (params?: { type?: string; keyword?: string }) =>
  request<{ items: VaultSecret[] }>('/api/v1/vault/secrets', { params });

export const getVaultSecret = (id: string) =>
  request<VaultSecret>(`/api/v1/vault/secrets/${id}`);

export const createVaultSecret = (data: SaveVaultSecretPayload) =>
  request<VaultSecret>('/api/v1/vault/secrets', { method: 'POST', data });

export const updateVaultSecret = (id: string, data: SaveVaultSecretPayload) =>
  request<VaultSecret>(`/api/v1/vault/secrets/${id}`, { method: 'PUT', data });

export const deleteVaultSecret = (id: string) =>
  request(`/api/v1/vault/secrets/${id}`, { method: 'DELETE' });

export const revealVaultSecret = (id: string, reason: string) =>
  request<RevealSecretReply>(`/api/v1/vault/secrets/${id}/reveal`, { method: 'POST', data: { reason } });

export const rotateVaultSecret = (id: string, data: { secretValue: string; passphrase?: string }) =>
  request<VaultSecret>(`/api/v1/vault/secrets/${id}/rotate`, { method: 'POST', data });

export const migrateSNMPCredentials = () =>
  request<{ migrated: number; skipped: number }>('/api/v1/vault/migrate-snmp', { method: 'POST', data: {} });

export interface AssetProtocol {
  id?: string | number;
  protocol: 'ssh' | 'telnet' | 'sftp' | 'rdp' | 'vnc' | string;
  port: number;
  paramsJson?: string;
}

export interface AssetAccount {
  id?: string | number;
  accountName: string;
  username?: string;
  mode: 'managed' | 'manual' | string;
  secretId?: string | number;
  secretName?: string;
  privileged?: boolean;
}

export interface SSHKnownHost {
  id: string;
  hostPort: string;
  keyType: string;
  fingerprint: string;
  firstSeenAt: string;
  lastSeenAt: string;
}

export interface BastionAsset {
  id: string;
  name: string;
  address: string;
  site: string;
  osType: string;
  vendor: string;
  tags: string[];
  deviceId: string;
  agentId: string;
  enabled: boolean;
  description: string;
  protocols: AssetProtocol[];
  accounts: AssetAccount[];
  knownHosts: SSHKnownHost[];
  createdAt: string;
  updatedAt: string;
}

export interface SaveAssetPayload {
  name: string;
  address: string;
  site?: string;
  osType?: string;
  vendor?: string;
  tags?: string[];
  deviceId?: string | number;
  agentId?: string | number;
  enabled?: boolean;
  description?: string;
  protocols: AssetProtocol[];
  accounts: AssetAccount[];
}

function serializeAssetPayload(data: SaveAssetPayload) {
  return {
    name: data.name,
    address: data.address,
    site: data.site || '',
    osType: data.osType || 'linux',
    vendor: data.vendor || '',
    tags: data.tags || [],
    deviceId: Number(data.deviceId || 0),
    agentId: Number(data.agentId || 0),
    enabled: data.enabled !== false,
    description: data.description || '',
    protocols: (data.protocols || []).map((p) => ({
      id: Number(p.id || 0),
      protocol: p.protocol,
      port: Number(p.port) || (p.protocol === 'telnet' ? 23 : 22),
      paramsJson: p.paramsJson || '',
    })),
    accounts: (data.accounts || []).map((a) => {
      const mode = a.mode || (a.secretId ? 'managed' : 'manual');
      return {
        id: Number(a.id || 0),
        accountName: a.accountName || '',
        username: a.username || '',
        mode,
        secretId: mode === 'manual' ? 0 : Number(a.secretId || 0),
        privileged: Boolean(a.privileged),
      };
    }),
  };
}

export const listAssets = (params?: {
  keyword?: string;
  site?: string;
  osType?: string;
  protocol?: string;
  tag?: string;
}) => request<{ items: BastionAsset[] }>('/api/v1/assets', { params });

export const getAsset = (id: string) => request<BastionAsset>(`/api/v1/assets/${id}`);

export const createAsset = (data: SaveAssetPayload) =>
  request<BastionAsset>('/api/v1/assets', { method: 'POST', data: serializeAssetPayload(data) });

export const updateAsset = (id: string, data: SaveAssetPayload) =>
  request<BastionAsset>(`/api/v1/assets/${id}`, { method: 'PUT', data: serializeAssetPayload(data) });

export const deleteAsset = (id: string) =>
  request(`/api/v1/assets/${id}`, { method: 'DELETE' });

export const syncAssetsFromDevices = () =>
  request<{ created: number; skipped: number }>('/api/v1/assets/sync-devices', { method: 'POST', data: {} });

export const importAssetsCSV = (csvContent: string) =>
  request<{ created: number; skipped: number; errors?: string[] }>('/api/v1/assets/import-csv', {
    method: 'POST',
    data: { csvContent },
  });

export const testAssetConnectivity = (id: string, protocol?: string) =>
  request<{ ok: boolean; address: string; port: number; latencyMs: string; message: string }>(
    `/api/v1/assets/${id}/test`,
    { method: 'POST', data: { protocol } },
  );

export const resetAssetKnownHost = (assetId: string, hostId: string) =>
  request(`/api/v1/assets/${assetId}/known-hosts/${hostId}`, { method: 'DELETE' });

// ==================== Bastion: Sessions & Terminal ====================

export interface BastionSession {
  id: string;
  username: string;
  role: string;
  assetId: string;
  assetName: string;
  assetAddress: string;
  accountName: string;
  remoteUsername: string;
  protocol: string;
  port: number;
  clientIp: string;
  status: 'pending' | 'active' | 'closed' | 'terminated' | 'failed' | string;
  closeReason: string;
  hasRecording: boolean;
  recordingSize: string;
  recordingSha256: string;
  startedAt: string;
  endedAt: string;
}

export interface CreateSessionPayload {
  assetId: string | number;
  protocol?: string;
  port?: number;
  accountId?: string | number;
  username?: string;
  password?: string;
  cols?: number;
  rows?: number;
}

export interface CreateSessionReply {
  sessionId: string;
  ticket: string;
  wsPath: string;
  expiresAt: string;
}

export const createBastionSession = (data: CreateSessionPayload) =>
  request<CreateSessionReply>('/api/v1/sessions', {
    method: 'POST',
    data: {
      assetId: Number(data.assetId),
      protocol: data.protocol || '',
      port: Number(data.port || 0),
      accountId: Number(data.accountId || 0),
      username: data.username || '',
      password: data.password || '',
      cols: Number(data.cols || 120),
      rows: Number(data.rows || 36),
    },
  });

export const listBastionSessions = (params?: {
  status?: string;
  assetId?: string;
  username?: string;
  protocol?: string;
  page?: number;
  pageSize?: number;
}) => request<{ items: BastionSession[]; total: string; activeCount: number }>('/api/v1/sessions', { params });

export const getBastionSession = (id: string) =>
  request<BastionSession>(`/api/v1/sessions/${id}`);

export const terminateBastionSession = (id: string, reason?: string) =>
  request(`/api/v1/sessions/${id}/terminate`, { method: 'POST', data: { reason } });

export async function fetchSessionRecordingText(id: string): Promise<string> {
  const tok = getToken();
  const headers: Record<string, string> = {};
  if (tok) headers.Authorization = `Bearer ${tok}`;
  const resp = await fetch(`/api/v1/sessions/${id}/recording`, { headers });
  if (!resp.ok) {
    throw new Error(`录像加载失败 (HTTP ${resp.status})`);
  }
  return resp.text();
}

export function buildTermWebSocketURL(wsPath: string): string {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${window.location.host}${wsPath}`;
}
