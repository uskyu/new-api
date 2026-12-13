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
import { Tag, Typography } from '@douyinfe/semi-ui';
import { API } from '../../../../helpers';
import RiskUserBatchListModal from './RiskUserBatchListModal';

const SharedIpUsersModal = ({
  visible,
  group,
  onCancel,
  onApplySelectedBatch,
  t,
}) => {
  const loadUsers = async (page, pageSize) => {
    const res = await API.get('/api/risk/users', {
      params: {
        p: page,
        page_size: pageSize,
        ip: group?.ip || '',
      },
      skipErrorHandler: true,
    });
    const { success, message, data } = res.data || {};
    if (!success) {
      throw new Error(message || t('加载IP关联用户失败'));
    }
    return data;
  };

  return (
    <RiskUserBatchListModal
      visible={visible}
      title={
        group?.ip
          ? `${t('管理账号')} · ${group.ip}`
          : t('管理账号')
      }
      contextContent={
        group ? (
          <div className='flex flex-wrap items-center gap-2'>
            <Tag color='light-blue' shape='circle'>
              IP: {group.ip}
            </Tag>
            <Typography.Text type='tertiary' size='small'>
              {t('关联用户数')}: {group.user_count ?? '-'}
            </Typography.Text>
            {Number(group.banned_count) > 0 ? (
              <Tag color='red' shape='circle' size='small'>
                {t('已封禁')} {group.banned_count}
              </Tag>
            ) : null}
          </div>
        ) : null
      }
      emptyText={t('该IP暂无关联用户')}
      loadErrorMessage={t('加载IP关联用户失败')}
      loadUsers={loadUsers}
      onApplySelectedBatch={onApplySelectedBatch}
      onCancel={onCancel}
      t={t}
    />
  );
};

export default SharedIpUsersModal;
