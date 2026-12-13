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
import {
  IllustrationNoResult,
  IllustrationNoResultDark,
} from '@douyinfe/semi-illustrations';
import CardTable from '../../common/ui/CardTable';
import { renderQuota } from '../../../helpers';
import { formatRiskTimestamp } from './riskControlUtils';
import RiskUserTags from './RiskUserTags';

const getDirectInviteCount = (record) =>
  Number(record?.direct_invite_count ?? record?.invitee_count) || 0;

const getSharedGroupCount = (record) =>
  record?.shared_ip_group_count ?? record?.shared_ip_groups;

const getInviteeList = (record) => {
  if (Array.isArray(record?.invitees)) return record.invitees;
  if (Array.isArray(record?.users)) return record.users;
  return null;
};

const renderStatus = (record, t) => {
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
        {t('已封禁')}
      </Tag>
    );
  }
  return (
    <Tag color='grey' shape='circle' size='small'>
      {record.status ?? '-'}
    </Tag>
  );
};

const InviterTable = ({
  inviters,
  loading,
  onViewInvitees,
  onOpenBatch,
  t,
}) => {
  const showSharedGroupCount = useMemo(
    () => (inviters || []).some((item) => getSharedGroupCount(item) != null),
    [inviters],
  );
  const showInvitees = useMemo(
    () => (inviters || []).some((item) => getInviteeList(item) !== null),
    [inviters],
  );

  const columns = useMemo(() => {
    const baseColumns = [
      {
        key: 'inviter',
        title: t('邀请人'),
        dataIndex: 'inviter_id',
        width: 260,
        fixed: 'left',
        render: (inviterId, record) => (
          <div className='flex min-w-0 flex-col gap-0.5'>
            <div className='flex min-w-0 items-center gap-2'>
              <span className='truncate font-medium'>
                {record.display_name || record.username || `#${inviterId}`}
              </span>
              <Tag color='cyan' shape='circle' size='small'>
                #{inviterId}
              </Tag>
            </div>
            {record.username ? (
              <Typography.Text
                type='tertiary'
                size='small'
                ellipsis={{ showTooltip: true }}
              >
                {record.username}
              </Typography.Text>
            ) : null}
            {record.email ? (
              <Typography.Text
                type='tertiary'
                size='small'
                ellipsis={{ showTooltip: true }}
              >
                {record.email}
              </Typography.Text>
            ) : null}
          </div>
        ),
      },
      {
        key: 'invitee_count',
        title: t('直接邀请人数'),
        dataIndex: 'invitee_count',
        width: 130,
        render: (count, record) => {
          const directCount = getDirectInviteCount(record);
          const bannedInvitees = Number(record.banned_invitee_count) || 0;
          return (
            <div className='flex flex-col items-start gap-1'>
              <Typography.Text strong>{directCount}</Typography.Text>
              {bannedInvitees > 0 ? (
                <Tag color='red' shape='circle' size='small'>
                  {t('已封禁')} {bannedInvitees}
                </Tag>
              ) : null}
            </div>
          );
        },
      },
    ];

    if (showSharedGroupCount) {
      baseColumns.push({
        key: 'shared_ip_group_count',
        title: t('同IP组数'),
        dataIndex: 'shared_ip_group_count',
        width: 110,
        render: (count, record) => getSharedGroupCount(record) ?? '-',
      });
    }

    baseColumns.push({
      key: 'quota',
      title: t('额度'),
      dataIndex: 'quota',
      width: 120,
      render: (quota) => renderQuota(Number(quota) || 0),
    });

    if (showInvitees) {
      baseColumns.push({
        key: 'invitees',
        title: t('被邀请用户'),
        dataIndex: 'invitees',
        width: 320,
        render: (value, record) => (
          <RiskUserTags
            users={getInviteeList(record) || []}
            onOpenMore={() => onViewInvitees(record)}
          />
        ),
      });
    }

    baseColumns.push(
      {
        key: 'status',
        title: t('状态'),
        dataIndex: 'status',
        width: 100,
        render: (value, record) => renderStatus(record, t),
      },
      {
        key: 'created_at',
        title: t('注册时间'),
        dataIndex: 'created_at',
        width: 170,
        render: (value) => formatRiskTimestamp(value),
      },
      {
        key: 'last_invite_at',
        title: t('最近邀请时间'),
        dataIndex: 'last_invite_at',
        width: 170,
        render: (value) => formatRiskTimestamp(value),
      },
      {
        key: 'operate',
        title: t('操作'),
        width: 300,
        fixed: 'right',
        render: (text, record) => {
          const directCount = getDirectInviteCount(record);
          const bannedInvitees = Number(record.banned_invitee_count) || 0;
          return (
            <Space spacing={6} wrap>
              <Button
                size='small'
                theme='light'
                type='primary'
                onClick={() => onViewInvitees(record)}
              >
                {t('查看被邀请人')}
              </Button>
              <Button
                size='small'
                theme='light'
                type='danger'
                disabled={directCount === 0}
                onClick={() => onOpenBatch(record, 'disable')}
              >
                {t('封禁全部')}
              </Button>
              <Button
                size='small'
                theme='light'
                type='primary'
                disabled={bannedInvitees === 0 && record.status !== 2}
                onClick={() => onOpenBatch(record, 'enable')}
              >
                {t('解封全部')}
              </Button>
            </Space>
          );
        },
      },
    );

    return baseColumns;
  }, [onOpenBatch, onViewInvitees, showInvitees, showSharedGroupCount, t]);

  return (
    <CardTable
      columns={columns}
      dataSource={inviters}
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
          description={t('未找到邀请人记录')}
          style={{ padding: 30 }}
        />
      }
      className='overflow-hidden'
      size='middle'
    />
  );
};

export default InviterTable;
