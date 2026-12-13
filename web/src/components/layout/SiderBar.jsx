/*
Copyright (C) 2025 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

import React, { useEffect, useMemo, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { ChevronLeft, Sparkles, Waves } from 'lucide-react';
import { Nav, Divider, Button } from '@douyinfe/semi-ui';
import { getLucideIcon } from '../../helpers/render';
import { can, isAdmin, isRoot, PERMISSIONS, showError } from '../../helpers';
import { useSidebarCollapsed } from '../../hooks/common/useSidebarCollapsed';
import { useSidebar } from '../../hooks/common/useSidebar';
import { useMinimumLoadingTime } from '../../hooks/common/useMinimumLoadingTime';
import SkeletonWrapper from './components/SkeletonWrapper';

const routerMap = {
  home: '/',
  channel: '/console/channel',
  analytics: '/console/analytics',
  token: '/console/token',
  redemption: '/console/redemption',
  topup: '/console/topup',
  agent_center: '/console/agent-center',
  agent_errors: '/console/agent-errors',
  user: '/console/user',
  agent: '/console/agent',
  subscription: '/console/subscription',
  log: '/console/log',
  midjourney: '/console/midjourney',
  setting: '/console/setting',
  about: '/about',
  detail: '/console',
  pricing: '/pricing',
  task: '/console/task',
  models: '/console/models',
  marketplace_permission: '/console/marketplace-permission',
  deployment: '/console/deployment',
  ai_console: '/console/ai',
  ai_image: '/console/ai-image',
  ai_video: '/console/ai-video',
  ai_ecommerce_template: '/console/ai-ecommerce-template',
  ai_image_logs: '/console/ai-image-logs',
  ai_video_logs: '/console/ai-video-logs',
  playground: '/console/playground',
  personal: '/console/personal',
  support: '/console/support',
  error_logs: '/console/error-logs',
  risk_control: '/console/risk-control',
};

const SiderBar = ({ onNavigate = () => {} }) => {
  const { t } = useTranslation();
  const [collapsed, toggleCollapsed] = useSidebarCollapsed();
  const {
    isModuleVisible,
    hasSectionVisibleModules,
    isAgent,
    loading: sidebarLoading,
  } = useSidebar();
  const showSkeleton = useMinimumLoadingTime(sidebarLoading, 200);
  const location = useLocation();

  const [selectedKeys, setSelectedKeys] = useState(['home']);
  const [openedKeys, setOpenedKeys] = useState([]);
  const [chatItems, setChatItems] = useState([]);
  const [routerMapState, setRouterMapState] = useState(routerMap);

  const workspaceItems = useMemo(() => {
    const items = [
      {
        text: t('数据看板'),
        itemKey: 'detail',
        to: '/detail',
        className:
          localStorage.getItem('enable_data_export') === 'true'
            ? ''
            : 'tableHiddle',
      },
      {
        text: t('令牌管理'),
        itemKey: 'token',
        to: '/token',
      },
      {
        text: t('使用日志'),
        itemKey: 'log',
        to: '/log',
      },
      {
        text: t('绘图日志'),
        itemKey: 'midjourney',
        to: '/midjourney',
        className:
          localStorage.getItem('enable_drawing') === 'true'
            ? ''
            : 'tableHiddle',
      },
      {
        text: t('任务日志'),
        itemKey: 'task',
        to: '/task',
        className:
          localStorage.getItem('enable_task') === 'true' ? '' : 'tableHiddle',
      },
    ];

    return items.filter((item) => isModuleVisible('console', item.itemKey));
  }, [
    isModuleVisible,
    t,
    localStorage.getItem('enable_data_export'),
    localStorage.getItem('enable_drawing'),
    localStorage.getItem('enable_task'),
  ]);

  const financeItems = useMemo(() => {
    const items = [
      {
        text: t('钱包管理'),
        itemKey: 'topup',
        to: '/topup',
      },
      {
        text: t('合作代理'),
        itemKey: 'agent_center',
        to: '/agent-center',
      },
      {
        text: t('代理错误'),
        itemKey: 'agent_errors',
        to: '/agent-errors',
        agentOnly: true,
      },
      {
        text: t('个人设置'),
        itemKey: 'personal',
        to: '/personal',
      },
    ];

    return items.filter(
      (item) =>
        isModuleVisible('personal', item.itemKey) &&
        (!item.agentOnly || isAgent),
    );
  }, [isAgent, isModuleVisible, t]);

  const adminItems = useMemo(() => {
    const items = [
      {
        text: t('渠道管理'),
        itemKey: 'channel',
        to: '/channel',
        className: isAdmin() ? '' : 'tableHiddle',
      },
      {
        text: t('数据分析'),
        itemKey: 'analytics',
        to: '/console/analytics',
        className: isAdmin() ? '' : 'tableHiddle',
      },
      {
        text: t('AI 绘图日志'),
        itemKey: 'ai_image_logs',
        to: '/console/ai-image-logs',
        className: isAdmin() ? '' : 'tableHiddle',
      },
      {
        text: t('AI 视频日志'),
        itemKey: 'ai_video_logs',
        to: '/console/ai-video-logs',
        className: isAdmin() ? '' : 'tableHiddle',
      },
      {
        text: t('订阅管理'),
        itemKey: 'subscription',
        to: '/subscription',
        className: isAdmin() ? '' : 'tableHiddle',
      },
      {
        text: t('代理管理'),
        itemKey: 'agent',
        to: '/agent',
        className: can(PERMISSIONS.AGENT_DOWNLINE_ASSIGN) ? '' : 'tableHiddle',
      },
      {
        text: t('模型管理'),
        itemKey: 'models',
        to: '/console/models',
        className: isAdmin() ? '' : 'tableHiddle',
      },
      {
        text: t('模型广场权限'),
        itemKey: 'marketplace_permission',
        to: '/console/marketplace-permission',
        className: isAdmin() ? '' : 'tableHiddle',
      },
      {
        text: t('模型部署'),
        itemKey: 'deployment',
        to: '/deployment',
        className: isAdmin() ? '' : 'tableHiddle',
      },
      {
        text: t('兑换码管理'),
        itemKey: 'redemption',
        to: '/redemption',
        className: can(PERMISSIONS.REDEMPTION_READ) ? '' : 'tableHiddle',
      },
      {
        text: t('用户管理'),
        itemKey: 'user',
        to: '/user',
        className: can(PERMISSIONS.USER_QUOTA_DECREASE) ? '' : 'tableHiddle',
      },
      {
        text: t('客服工作台'),
        itemKey: 'support',
        to: '/console/support',
        className: can(PERMISSIONS.SUPPORT_REPLY) ? '' : 'tableHiddle',
      },
      {
        text: t('错误处理'),
        itemKey: 'error_logs',
        to: '/error-logs',
        className: can(PERMISSIONS.ERROR_LOG_READ) ? '' : 'tableHiddle',
      },
      {
        text: t('风控管理'),
        itemKey: 'risk_control',
        to: '/risk-control',
        className: isRoot() ? '' : 'tableHiddle',
      },
      {
        text: t('系统设置'),
        itemKey: 'setting',
        to: '/setting',
        className: isRoot() ? '' : 'tableHiddle',
      },
    ];

    return items.filter((item) => {
      if (item.itemKey === 'redemption' && can(PERMISSIONS.REDEMPTION_READ)) {
        return true;
      }
      if (item.itemKey === 'user' && can(PERMISSIONS.USER_QUOTA_DECREASE)) {
        return true;
      }
      if (item.itemKey === 'agent' && can(PERMISSIONS.AGENT_DOWNLINE_ASSIGN)) {
        return true;
      }
      return isModuleVisible('admin', item.itemKey);
    });
  }, [isModuleVisible, t]);

  const chatMenuItems = useMemo(() => {
    const items = [
      {
        text: t('AI 控制台'),
        itemKey: 'ai_console',
        to: '/console/ai',
      },
      {
        text: t('操控板'),
        itemKey: 'playground',
        to: '/playground',
      },
      {
        text: t('聊天'),
        itemKey: 'chat',
        items: chatItems,
      },
    ];

    items.splice(1, 0, {
      text: t('AI 绘图'),
      itemKey: 'ai_image',
      to: '/console/ai-image',
    });

    items.splice(2, 0, {
      text: t('AI 视频'),
      itemKey: 'ai_video',
      to: '/console/ai-video',
    });

    items.splice(3, 0, {
      text: t('AI 电商绘图模板'),
      itemKey: 'ai_ecommerce_template',
      to: '/console/ai-ecommerce-template',
    });

    return items
      .map((item) =>
        item.itemKey === 'ai_console' ? { ...item, text: t('AI 对话') } : item,
      )
      .filter((item) => isModuleVisible('chat', item.itemKey));
  }, [chatItems, isModuleVisible, t]);

  useEffect(() => {
    let chats = localStorage.getItem('chats');
    if (!chats) {
      return;
    }

    try {
      chats = JSON.parse(chats);
      if (!Array.isArray(chats)) {
        return;
      }

      const nextChatItems = [];
      const nextRouterMap = { ...routerMap };

      chats.forEach((chat, index) => {
        let skip = false;
        let label = '';

        Object.entries(chat).forEach(([key, link]) => {
          if (typeof link !== 'string') {
            return;
          }

          if (link.startsWith('fluent') || link.startsWith('ccswitch')) {
            skip = true;
            return;
          }

          label = key;
        });

        if (skip || !label) {
          return;
        }

        const itemKey = `chat${index}`;
        nextChatItems.push({
          text: label,
          itemKey,
          to: `/console/chat/${index}`,
        });
        nextRouterMap[itemKey] = `/console/chat/${index}`;
      });

      setChatItems(nextChatItems);
      setRouterMapState(nextRouterMap);
    } catch (error) {
      showError('聊天数据解析失败');
    }
  }, []);

  useEffect(() => {
    const currentPath = location.pathname;
    let matchingKey = Object.keys(routerMapState).find(
      (key) => routerMapState[key] === currentPath,
    );

    if (!matchingKey && currentPath.startsWith('/console/chat/')) {
      const chatIndex = currentPath.split('/').pop();
      if (!Number.isNaN(Number(chatIndex))) {
        matchingKey = `chat${chatIndex}`;
      } else {
        matchingKey = 'chat';
      }
    }

    if (matchingKey) {
      setSelectedKeys([matchingKey]);
    }
  }, [location.pathname, routerMapState]);

  useEffect(() => {
    if (collapsed) {
      document.body.classList.add('sidebar-collapsed');
    } else {
      document.body.classList.remove('sidebar-collapsed');
    }
  }, [collapsed]);

  const selectedColor = 'var(--semi-color-primary)';

  const renderNavItem = (item) => {
    if (item.className === 'tableHiddle') {
      return null;
    }

    const isSelected = selectedKeys.includes(item.itemKey);

    return (
      <Nav.Item
        key={item.itemKey}
        itemKey={item.itemKey}
        text={
          <span
            className={`truncate font-medium text-sm ${
              item.itemKey === 'ai_console' ||
              item.itemKey === 'ai_image' ||
              item.itemKey === 'ai_video' ||
              item.itemKey === 'ai_ecommerce_template'
                ? 'sidebar-ai-nav-text'
                : ''
            }`}
            style={{ color: isSelected ? selectedColor : 'inherit' }}
          >
            {item.text}
          </span>
        }
        icon={
          <div className='sidebar-icon-container flex-shrink-0'>
            {getLucideIcon(item.itemKey, isSelected)}
          </div>
        }
        className={item.className}
      />
    );
  };

  const renderSubItem = (item) => {
    if (!item.items || item.items.length === 0) {
      return renderNavItem(item);
    }

    const isSelected = selectedKeys.includes(item.itemKey);

    return (
      <Nav.Sub
        key={item.itemKey}
        itemKey={item.itemKey}
        text={
          <span
            className='truncate font-medium text-sm'
            style={{ color: isSelected ? selectedColor : 'inherit' }}
          >
            {item.text}
          </span>
        }
        icon={
          <div className='sidebar-icon-container flex-shrink-0'>
            {getLucideIcon(item.itemKey, isSelected)}
          </div>
        }
      >
        {item.items.map((subItem) => {
          const isSubSelected = selectedKeys.includes(subItem.itemKey);
          return (
            <Nav.Item
              key={subItem.itemKey}
              itemKey={subItem.itemKey}
              text={
                <span
                  className='truncate font-medium text-sm'
                  style={{ color: isSubSelected ? selectedColor : 'inherit' }}
                >
                  {subItem.text}
                </span>
              }
            />
          );
        })}
      </Nav.Sub>
    );
  };

  return (
    <div
      className='sidebar-container'
      style={{ width: 'var(--sidebar-current-width)' }}
    >
      <SkeletonWrapper
        loading={showSkeleton}
        type='sidebar'
        className=''
        collapsed={collapsed}
        showAdmin={
          isAdmin() ||
          can(PERMISSIONS.REDEMPTION_READ) ||
          can(PERMISSIONS.USER_QUOTA_DECREASE) ||
          can(PERMISSIONS.AGENT_DOWNLINE_ASSIGN) ||
          can(PERMISSIONS.SUPPORT_REPLY)
        }
      >
        <Nav
          className='sidebar-nav'
          defaultIsCollapsed={collapsed}
          isCollapsed={collapsed}
          onCollapseChange={toggleCollapsed}
          selectedKeys={selectedKeys}
          itemStyle='sidebar-nav-item'
          hoverStyle='sidebar-nav-item:hover'
          selectedStyle='sidebar-nav-item-selected'
          renderWrapper={({ itemElement, props }) => {
            const to =
              routerMapState[props.itemKey] || routerMap[props.itemKey];
            if (!to) {
              return itemElement;
            }

            return (
              <Link
                style={{ textDecoration: 'none' }}
                to={to}
                onClick={onNavigate}
              >
                {itemElement}
              </Link>
            );
          }}
          onSelect={(key) => {
            if (openedKeys.includes(key.itemKey)) {
              setOpenedKeys((previous) =>
                previous.filter((itemKey) => itemKey !== key.itemKey),
              );
            }

            setSelectedKeys([key.itemKey]);
          }}
          openKeys={openedKeys}
          onOpenChange={(data) => {
            setOpenedKeys(data.openKeys);
          }}
        >
          {hasSectionVisibleModules('chat') && (
            <div className='sidebar-section'>
              {!collapsed && (
                <div className='sidebar-group-label'>{t('聊天')}</div>
              )}
              {chatMenuItems.map((item) => renderSubItem(item))}
            </div>
          )}

          {hasSectionVisibleModules('console') && (
            <>
              <Divider className='sidebar-divider' />
              <div>
                {!collapsed && (
                  <div className='sidebar-group-label'>{t('控制台')}</div>
                )}
                {workspaceItems.map((item) => renderNavItem(item))}
              </div>
            </>
          )}

          {hasSectionVisibleModules('personal') && (
            <>
              <Divider className='sidebar-divider' />
              <div>
                {!collapsed && (
                  <div className='sidebar-group-label'>{t('个人中心')}</div>
                )}
                {financeItems.map((item) => renderNavItem(item))}
              </div>
            </>
          )}

          {(isAdmin() ||
            can(PERMISSIONS.REDEMPTION_READ) ||
            can(PERMISSIONS.USER_QUOTA_DECREASE) ||
            can(PERMISSIONS.AGENT_DOWNLINE_ASSIGN) ||
            can(PERMISSIONS.SUPPORT_REPLY)) &&
            hasSectionVisibleModules('admin') && (
              <>
                <Divider className='sidebar-divider' />
                <div>
                  {!collapsed && (
                    <div className='sidebar-group-label'>{t('管理员')}</div>
                  )}
                  {adminItems.map((item) => renderNavItem(item))}
                </div>
              </>
            )}
        </Nav>
      </SkeletonWrapper>

      <div className='sidebar-collapse-button'>
        <SkeletonWrapper
          loading={showSkeleton}
          type='button'
          width={collapsed ? 36 : 156}
          height={24}
          className='w-full'
        >
          <Button
            theme='outline'
            type='tertiary'
            size='small'
            icon={
              <ChevronLeft
                size={16}
                strokeWidth={2.5}
                color='var(--semi-color-text-2)'
                style={{
                  transform: collapsed ? 'rotate(180deg)' : 'rotate(0deg)',
                }}
              />
            }
            onClick={toggleCollapsed}
            icononly={collapsed}
            style={
              collapsed
                ? { width: 36, height: 24, padding: 0 }
                : { padding: '4px 12px', width: '100%' }
            }
          >
            {!collapsed ? t('收起侧边栏') : null}
          </Button>
        </SkeletonWrapper>
      </div>
    </div>
  );
};

export default SiderBar;
