import { KeyOutlined, LogoutOutlined } from '@ant-design/icons';
import type { Settings as LayoutSettings } from '@ant-design/pro-components';
import type { RequestConfig, RunTimeLayoutConfig } from '@umijs/max';
import { history, Link } from '@umijs/max';
import { Dropdown, Form, Input, Modal, message } from 'antd';
import dayjs from 'dayjs';
import 'dayjs/locale/zh-cn';
import relativeTime from 'dayjs/plugin/relativeTime';
import React, { useState } from 'react';
import {
  type AuthUser,
  changePassword,
  clearToken,
  getCurrentUser,
  logout,
} from '@/services/hoptrace';
import defaultSettings from '../config/defaultSettings';

dayjs.extend(relativeTime);
dayjs.locale('zh-cn');

export async function getInitialState(): Promise<{
  settings?: Partial<LayoutSettings>;
  authEnabled?: boolean;
  currentUser?: AuthUser;
}> {
  try {
    const res = await getCurrentUser();
    if (res.authEnabled && !res.user && history.location.pathname !== '/login') {
      history.replace('/login');
    }
    return {
      authEnabled: res.authEnabled,
      currentUser: res.user,
      settings: defaultSettings as Partial<LayoutSettings>,
    };
  } catch {
    // 禁止异常时静默伪装管理员，统一降级为未认证态并跳转登录页
    clearToken();
    if (history.location.pathname !== '/login') {
      history.replace('/login');
    }
    return {
      authEnabled: true,
      currentUser: undefined,
      settings: defaultSettings as Partial<LayoutSettings>,
    };
  }
}

const AvatarMenu: React.FC<{
  authEnabled?: boolean;
  onLogout: () => void;
  children: React.ReactNode;
}> = ({ authEnabled, onLogout, children }) => {
  const [pwdOpen, setPwdOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [form] = Form.useForm();

  if (!authEnabled) return <>{children}</>;

  return (
    <>
      <Dropdown
        menu={{
          items: [
            {
              key: 'password',
              icon: <KeyOutlined />,
              label: '修改密码',
              onClick: () => {
                form.resetFields();
                setPwdOpen(true);
              },
            },
            {
              key: 'logout',
              icon: <LogoutOutlined />,
              label: '退出登录',
              onClick: onLogout,
            },
          ],
        }}
      >
        <span>{children}</span>
      </Dropdown>
      <Modal
        title="修改登录密码"
        open={pwdOpen}
        confirmLoading={submitting}
        onCancel={() => setPwdOpen(false)}
        onOk={async () => {
          try {
            const v = await form.validateFields();
            if (v.newPassword !== v.confirmPassword) {
              message.error('两次输入的新密码不一致');
              return;
            }
            setSubmitting(true);
            await changePassword({ oldPassword: v.oldPassword, newPassword: v.newPassword });
            message.success('密码已修改，请使用新密码重新登录');
            setPwdOpen(false);
            onLogout();
          } catch {
            // handled by form or global errorHandler
          } finally {
            setSubmitting(false);
          }
        }}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="oldPassword" label="当前密码" rules={[{ required: true, message: '请输入当前密码' }]}>
            <Input.Password />
          </Form.Item>
          <Form.Item
            name="newPassword"
            label="新密码（至少 8 位）"
            rules={[
              { required: true, message: '请输入新密码' },
              { min: 8, message: '新密码长度不能少于 8 位' },
            ]}
          >
            <Input.Password />
          </Form.Item>
          <Form.Item name="confirmPassword" label="确认新密码" rules={[{ required: true, message: '请再次输入新密码' }]}>
            <Input.Password />
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
};

export const layout: RunTimeLayoutConfig = ({ initialState, setInitialState }) => {
  const handleLogout = async () => {
    try {
      await logout();
    } catch {
      // ignore
    }
    clearToken();
    setInitialState((s) => ({ ...s, currentUser: undefined }));
    history.replace('/login');
  };

  return {
    menuItemRender: (item, dom) => {
      if (item.path) {
        return <Link to={item.path}>{dom}</Link>;
      }
      return dom;
    },
    onPageChange: () => {
      if (initialState?.authEnabled && !initialState?.currentUser && history.location.pathname !== '/login') {
        history.replace('/login');
      }
    },
    avatarProps: {
      title: initialState?.currentUser?.displayName || initialState?.currentUser?.username || '网络运维',
      render: (_, dom) => (
        <AvatarMenu authEnabled={initialState?.authEnabled} onLogout={handleLogout}>
          {dom}
        </AvatarMenu>
      ),
    },
    footerRender: () => (
      <div style={{ textAlign: 'center', padding: '12px 0', color: '#8c8c8c', fontSize: 12 }}>
        HopTrace · 网络拓扑自动发现与终端管理平台
      </div>
    ),
    ...initialState?.settings,
  };
};

export const request: RequestConfig = {
  baseURL: '',
  timeout: 30000,
  errorConfig: {
    errorHandler: (error: any, opts: any) => {
      if (opts?.skipErrorHandler) throw error;
      if (error?.response?.status === 401) {
        clearToken();
        if (history.location.pathname !== '/login') {
          history.replace('/login');
        }
        return;
      }
      const msg =
        error?.response?.data?.message ||
        error?.info?.message ||
        error?.message ||
        '请求失败';
      message.error(msg);
    },
  },
};
