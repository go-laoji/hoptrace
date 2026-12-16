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
        path: '/topology',
        name: '网络拓扑',
        icon: 'ApartmentOutlined',
        component: './hoptrace/Topology',
      },
      {
        path: '/sites',
        name: '机房与办公区',
        icon: 'BankOutlined',
        component: './hoptrace/Sites',
      },
      {
        path: '/racks',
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
        path: '/devices',
        name: '网络设备',
        icon: 'ClusterOutlined',
        component: './hoptrace/Devices',
      },
      {
        path: '/endpoints',
        name: '接入终端',
        icon: 'LaptopOutlined',
        component: './hoptrace/Endpoints',
      },
      {
        path: '/ipam',
        name: 'IPAM 与异常',
        icon: 'GlobalOutlined',
        component: './hoptrace/Ipam',
      },
      {
        path: '/discovery',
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
        path: '/assets',
        name: '堡垒机资产',
        icon: 'DesktopOutlined',
        component: './hoptrace/Assets',
      },
      {
        path: '/terminal',
        name: 'Web 终端',
        icon: 'CodeOutlined',
        component: './hoptrace/Terminal',
      },
      {
        path: '/vault',
        name: '凭据保险库',
        icon: 'KeyOutlined',
        component: './hoptrace/Vault',
      },
      {
        path: '/sessions',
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
        path: '/alerts',
        name: '告警与日志',
        icon: 'BellOutlined',
        component: './hoptrace/Alerts',
      },
      {
        path: '/backups',
        name: '配置备份',
        icon: 'FileTextOutlined',
        component: './hoptrace/Backups',
      },
      {
        path: '/control',
        name: '管控与审批',
        icon: 'SafetyCertificateOutlined',
        component: './hoptrace/Control',
      },
      {
        path: '/reports',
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
        path: '/agents',
        name: '远程采集器',
        icon: 'CloudServerOutlined',
        component: './hoptrace/Agents',
      },
      {
        path: '/users',
        name: '用户与权限',
        icon: 'TeamOutlined',
        access: 'isAdmin',
        component: './hoptrace/Users',
      },
    ],
  },
  {
    path: '/',
    redirect: '/dashboard',
  },
  {
    path: '*',
    component: './exception/404',
  },
];
