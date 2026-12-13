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

const InviterInviteesModal = ({
  visible,
  inviter,
  onCancel,
  onApplySelectedBatch,
  t,
}) => {
  const loadUsers = async (page, pageSize) => {
    const res = await API.get(
      `/api/risk/inviters/${inviter?.inviter_id}/invitees`,
      {
        params: {
          p: page,
          page_size: pageSize,
        },
        skipErrorHandler: true,
      },
    );
    const { success, message, data } = res.data || {};
    if (!success) {
      throw new Error(message || t('加载被邀请人失败'));
    }
    return data;
  };

  return (
    <RiskUserBatchListModal
      visible={visible}
      title={t('被邀请人')}
      contextContent={
        inviter ? (
          <div className='flex flex-wrap items-center gap-2'>
            <Tag color='cyan' shape='circle'>
              #{inviter.inviter_id}
            </Tag>
            <Typography.Text strong>
              {inviter.display_name || inviter.username || '-'}
            </Typography.Text>
            <Typography.Text type='tertiary' size='small'>
              {t('直接邀请人数')}: {inviter.invitee_count ?? '-'}
            </Typography.Text>
            {Number(inviter.banned_invitee_count) > 0 ? (
              <Tag color='red' shape='circle' size='small'>
                {t('已封禁')} {inviter.banned_invitee_count}
              </Tag>
            ) : null}
          </div>
        ) : null
      }
      emptyText={t('该邀请人暂无被邀请用户')}
      loadErrorMessage={t('加载被邀请人失败')}
      loadUsers={loadUsers}
      onApplySelectedBatch={onApplySelectedBatch}
      onCancel={onCancel}
      t={t}
    />
  );
};

export default InviterInviteesModal;
