export default [
  {
    path: '/login',
    layout: false,
    component: './hoptrace/Login',
  },
  {
    path: '/dashboard',
    name: '总览仪表盘',
    icon: 'DashboardOutlined',
    component: './hoptrace/Dashboard',
  },
  {
    path: '/network-view',
    name: '网络可视',
    icon: 'ApartmentOutlined',
    routes: [
      {
        path: '/network-view',
        redirect: '/network-view/topology',
      },
      {
        path: '/network-view/topology',
        name: '网络拓扑',
        icon: 'ApartmentOutlined',
        component: './hoptrace/Topology',
      },
      {
        path: '/network-view/sites',
        name: '机房与办公区',
        icon: 'BankOutlined',
        component: './hoptrace/Sites',
      },
      {
        path: '/network-view/racks',
        name: '机柜与 3D 视图',
        icon: 'DatabaseOutlined',
        component: './hoptrace/Racks',
      },
    ],
  },
  {
    path: '/inventory',
    name: '资产与终端',
    icon: 'ClusterOutlined',
    routes: [
      {
        path: '/inventory',
        redirect: '/inventory/devices',
      },
      {
        path: '/inventory/devices',
        name: '网络设备',
        icon: 'ClusterOutlined',
        component: './hoptrace/Devices',
      },
      {
        path: '/inventory/endpoints',
        name: '接入终端',
        icon: 'LaptopOutlined',
        component: './hoptrace/Endpoints',
      },
      {
        path: '/inventory/ipam',
        name: 'IPAM 与异常',
        icon: 'GlobalOutlined',
        component: './hoptrace/Ipam',
      },
      {
        path: '/inventory/discovery',
        name: '发现与凭据',
        icon: 'RadarChartOutlined',
        component: './hoptrace/Discovery',
      },
    ],
  },
  {
    path: '/bastion',
    name: '堡垒机运维',
    icon: 'DesktopOutlined',
    routes: [
      {
        path: '/bastion',
        redirect: '/bastion/assets',
      },
      {
        path: '/bastion/assets',
        name: '堡垒机资产',
        icon: 'DesktopOutlined',
        component: './hoptrace/Assets',
      },
      {
        path: '/bastion/terminal',
        name: 'Web 终端',
        icon: 'CodeOutlined',
        component: './hoptrace/Terminal',
      },
      {
        path: '/bastion/vault',
        name: '凭据保险库',
        icon: 'KeyOutlined',
        component: './hoptrace/Vault',
      },
      {
        path: '/bastion/sessions',
        name: '会话与录像',
        icon: 'PlaySquareOutlined',
        component: './hoptrace/Sessions',
      },
    ],
  },
  {
    path: '/ops',
    name: '运维与管控',
    icon: 'SafetyCertificateOutlined',
    routes: [
      {
        path: '/ops',
        redirect: '/ops/alerts',
      },
      {
        path: '/ops/alerts',
        name: '告警与日志',
        icon: 'BellOutlined',
        component: './hoptrace/Alerts',
      },
      {
        path: '/ops/backups',
        name: '配置备份',
        icon: 'FileTextOutlined',
        component: './hoptrace/Backups',
      },
      {
        path: '/ops/control',
        name: '管控与审批',
        icon: 'SafetyCertificateOutlined',
        component: './hoptrace/Control',
      },
      {
        path: '/ops/reports',
        name: '健康巡检报告',
        icon: 'FileDoneOutlined',
        component: './hoptrace/Reports',
      },
    ],
  },
  {
    path: '/system',
    name: '系统管理',
    icon: 'SettingOutlined',
    routes: [
      {
        path: '/system',
        redirect: '/system/agents',
      },
      {
        path: '/system/agents',
        name: '远程采集器',
        icon: 'CloudServerOutlined',
        component: './hoptrace/Agents',
      },
      {
        path: '/system/users',
        name: '用户与权限',
        icon: 'TeamOutlined',
        access: 'isAdmin',
        component: './hoptrace/Users',
      },
    ],
  },
  // 兼容旧版一级路由书签
  { path: '/topology', redirect: '/network-view/topology', hideInMenu: true },
  { path: '/sites', redirect: '/network-view/sites', hideInMenu: true },
  { path: '/racks', redirect: '/network-view/racks', hideInMenu: true },
  { path: '/devices', redirect: '/inventory/devices', hideInMenu: true },
  { path: '/endpoints', redirect: '/inventory/endpoints', hideInMenu: true },
  { path: '/ipam', redirect: '/inventory/ipam', hideInMenu: true },
  { path: '/discovery', redirect: '/inventory/discovery', hideInMenu: true },
  { path: '/assets', redirect: '/bastion/assets', hideInMenu: true },
  { path: '/terminal', redirect: '/bastion/terminal', hideInMenu: true },
  { path: '/vault', redirect: '/bastion/vault', hideInMenu: true },
  { path: '/sessions', redirect: '/bastion/sessions', hideInMenu: true },
  { path: '/alerts', redirect: '/ops/alerts', hideInMenu: true },
  { path: '/backups', redirect: '/ops/backups', hideInMenu: true },
  { path: '/control', redirect: '/ops/control', hideInMenu: true },
  { path: '/reports', redirect: '/ops/reports', hideInMenu: true },
  { path: '/agents', redirect: '/system/agents', hideInMenu: true },
  { path: '/users', redirect: '/system/users', hideInMenu: true },
  {
    path: '/',
    redirect: '/dashboard',
  },
  {
    path: '*',
    component: './exception/404',
  },
];
