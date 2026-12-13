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

import React, { useMemo } from 'react';
import { Button, Empty, Space, Tag, Typography } from '@douyinfe/semi-ui';
import { IconCopy } from '@douyinfe/semi-icons';
import {
  IllustrationNoResult,
  IllustrationNoResultDark,
} from '@douyinfe/semi-illustrations';
import CardTable from '../../common/ui/CardTable';
import { copy, showError, showSuccess } from '../../../helpers';
import { formatRiskTimestamp } from './riskControlUtils';
import RiskUserTags from './RiskUserTags';

const SharedIpTable = ({
  groups,
  loading,
  onManageUsers,
  onOpenBatch,
  t,
}) => {
  const handleCopyIp = async (ip) => {
    const okay = await copy(ip);
    if (okay) {
      showSuccess(t('已复制到剪贴板'));
    } else {
      showError(t('复制失败'));
    }
  };

  const columns = useMemo(
    () => [
      {
        key: 'ip',
        title: t('IP'),
        dataIndex: 'ip',
        width: 180,
        fixed: 'left',
        render: (ip) => (
          <div className='flex items-center gap-1'>
            <Tag color='light-blue' shape='circle' size='small'>
              <span className='whitespace-nowrap'>{ip || '-'}</span>
            </Tag>
            {ip ? (
              <Button
                theme='borderless'
                type='tertiary'
                size='small'
                icon={<IconCopy size={13} />}
                onClick={() => handleCopyIp(ip)}
                aria-label={t('复制')}
              />
            ) : null}
          </div>
        ),
      },
      {
        key: 'users',
        title: t('关联用户'),
        dataIndex: 'users',
        width: 380,
        render: (users, record) => (
          <div
            className='cursor-pointer'
            onClick={() => onManageUsers(record)}
          >
            <RiskUserTags
              users={users}
              onOpenMore={() => onManageUsers(record)}
            />
          </div>
        ),
      },
      {
        key: 'user_count',
        title: t('用户数'),
        dataIndex: 'user_count',
        width: 120,
        render: (count, record) => {
          const banned = Number(record.banned_count) || 0;
          return (
            <div className='flex flex-col items-start gap-1'>
              <Typography.Text strong>{Number(count) || 0}</Typography.Text>
              {banned > 0 ? (
                <Tag color='red' shape='circle' size='small'>
                  {t('已封禁')} {banned}
                </Tag>
              ) : null}
            </div>
          );
        },
      },
      {
        key: 'last_seen_at',
        title: t('最近出现'),
        dataIndex: 'last_seen_at',
        width: 170,
        render: (value) => formatRiskTimestamp(value),
      },
      {
        key: 'operate',
        title: t('操作'),
        width: 300,
        fixed: 'right',
        render: (text, record) => {
          const userCount = Number(record.user_count) || 0;
          const bannedCount = Number(record.banned_count) || 0;
          return (
            <Space spacing={6} wrap>
              <Button
                size='small'
                theme='light'
                type='primary'
                onClick={() => onManageUsers(record)}
              >
                {t('管理账号')}
              </Button>
              <Button
                size='small'
                theme='light'
                type='danger'
                disabled={userCount === 0 || bannedCount >= userCount}
                onClick={() => onOpenBatch(record, 'disable')}
              >
                {t('封禁全部')}
              </Button>
              <Button
                size='small'
                theme='light'
                type='primary'
                disabled={bannedCount === 0}
                onClick={() => onOpenBatch(record, 'enable')}
              >
                {t('解封全部')}
              </Button>
            </Space>
          );
        },
      },
    ],
    [onManageUsers, onOpenBatch, t],
  );

  return (
    <CardTable
      columns={columns}
      dataSource={groups}
      rowKey='key'
      loading={loading}
      scroll={{ x: 'max-content' }}
      hidePagination={true}
      empty={
        <Empty
          image={<IllustrationNoResult style={{ width: 150, height: 150 }} />}
          darkModeImage={
            <IllustrationNoResultDark style={{ width: 150, height: 150 }} />
          }
          description={t('未找到同IP用户分组')}
          style={{ padding: 30 }}
        />
      }
      className='overflow-hidden'
      size='middle'
    />
  );
};

export default SharedIpTable;
