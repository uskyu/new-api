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

import React from 'react';
import { Button, Space, Tag, Tooltip, Typography } from '@douyinfe/semi-ui';
import { renderQuota } from '../../../helpers';
import { formatRiskTimestamp } from './riskControlUtils';

const renderUserStatus = (record, t) => {
  if (record.status === 1) {
    return (
      <Tag color='green' shape='circle' size='small'>
        {t('正常')}
      </Tag>
    );
  }
  if (record.status === 2) {
    return (
      <Tag color='red' shape='circle' size='small'>
        {t('已禁用')}
      </Tag>
    );
  }
  return (
    <Tag color='grey' shape='circle' size='small'>
      {record.status ?? '-'}
    </Tag>
  );
};

const renderRechargeStatus = (record, t) => {
  const count = Number(record.recharge_count) || 0;
  if (record.has_recharged || count > 0) {
    return (
      <Tag color='green' shape='circle' size='small'>
        {t('已充值')}
        {count > 0 ? ` ${count}` : ''}
      </Tag>
    );
  }
  return (
    <Tag color='grey' shape='circle' size='small'>
      {t('从未充值')}
    </Tag>
  );
};

export const getRiskControlColumns = ({
  t,
  onOpenIpHistory,
  onOpenUserAction,
}) => {
  return [
    {
      key: 'id',
      title: t('用户ID'),
      dataIndex: 'id',
      width: 90,
      fixed: 'left',
      render: (id) => <Typography.Text>{id ?? '-'}</Typography.Text>,
    },
    {
      key: 'username',
      title: t('用户名'),
      dataIndex: 'display_name',
      width: 170,
      render: (displayName, record) => {
        const primary = displayName || record.username || '-';
        return (
          <div className='min-w-0'>
            <div className='truncate font-medium'>{primary}</div>
            {record.username && record.username !== primary ? (
              <Typography.Text
                type='tertiary'
                size='small'
                ellipsis={{ showTooltip: true }}
              >
                {record.username}
              </Typography.Text>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'email',
      title: t('邮箱'),
      dataIndex: 'email',
      width: 210,
      render: (email) => (
        <Typography.Text ellipsis={{ showTooltip: true }}>
          {email || '-'}
        </Typography.Text>
      ),
    },
    {
      key: 'last_ip',
      title: t('最近IP'),
      dataIndex: 'last_ip',
      width: 150,
      render: (ip) =>
        ip ? (
          <Tooltip content={ip}>
            <Tag color='light-blue' shape='circle' size='small'>
              <span className='whitespace-nowrap'>{ip}</span>
            </Tag>
          </Tooltip>
        ) : (
          '-'
        ),
    },
    {
      key: 'ip_count',
      title: t('IP数'),
      dataIndex: 'ip_count',
      width: 80,
      render: (count, record) => (
        <Button
          theme='borderless'
          type='primary'
          size='small'
          onClick={() => onOpenIpHistory(record)}
        >
          {Number(count) || 0}
        </Button>
      ),
    },
    {
      key: 'last_ip_at',
      title: t('最近IP变更'),
      dataIndex: 'last_ip_at',
      width: 170,
      render: (value) => formatRiskTimestamp(value),
    },
    {
      key: 'last_api_activity_at',
      title: t('最近调用'),
      dataIndex: 'last_api_activity_at',
      width: 170,
      render: (value) => formatRiskTimestamp(value),
    },
    {
      key: 'status',
      title: t('状态'),
      dataIndex: 'status',
      width: 90,
      render: (status, record) => renderUserStatus(record, t),
    },
    {
      key: 'quota',
      title: t('余额'),
      dataIndex: 'quota',
      width: 120,
      render: (quota) => renderQuota(Number(quota) || 0),
    },
    {
      key: 'recharge',
      title: t('充值状态'),
      dataIndex: 'has_recharged',
      width: 120,
      render: (hasRecharged, record) => renderRechargeStatus(record, t),
    },
    {
      key: 'created_at',
      title: t('注册时间'),
      dataIndex: 'created_at',
      width: 170,
      render: (value) => formatRiskTimestamp(value),
    },
    {
      key: 'inviter_id',
      title: t('上级代理'),
      dataIndex: 'inviter_id',
      width: 110,
      render: (inviterId) =>
        inviterId ? (
          <Tag color='cyan' shape='circle' size='small'>
            #{inviterId}
          </Tag>
        ) : (
          '-'
        ),
    },
    {
      key: 'operate',
      title: t('操作'),
      width: 170,
      fixed: 'right',
      render: (text, record) => (
        <Space spacing={6} wrap>
          <Button
            size='small'
            theme='light'
            type={record.status === 1 ? 'danger' : 'primary'}
            onClick={() => onOpenUserAction(record)}
          >
            {record.status === 1 ? t('封禁') : t('解封')}
          </Button>
          <Button
            size='small'
            theme='borderless'
            type='tertiary'
            onClick={() => onOpenIpHistory(record)}
          >
            {t('查看IP')}
          </Button>
        </Space>
      ),
    },
  ];
};
