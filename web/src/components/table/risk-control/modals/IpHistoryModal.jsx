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
import { Empty, Modal, Table, Tag, Typography } from '@douyinfe/semi-ui';
import {
  IllustrationNoResult,
  IllustrationNoResultDark,
} from '@douyinfe/semi-illustrations';
import { useIsMobile } from '../../../../hooks/common/useIsMobile';
import { formatRiskTimestamp } from '../riskControlUtils';

const IpHistoryModal = ({
  visible,
  user,
  items,
  loading,
  onCancel,
  t,
}) => {
  const isMobile = useIsMobile();
  const columns = useMemo(
    () => [
      {
        key: 'ip',
        title: t('IP'),
        dataIndex: 'ip',
        render: (ip) => (
          <Tag color='light-blue' shape='circle' size='small'>
            {ip || '-'}
          </Tag>
        ),
      },
      {
        key: 'first_seen_at',
        title: t('首次出现'),
        dataIndex: 'first_seen_at',
        render: (value) => formatRiskTimestamp(value),
      },
      {
        key: 'last_seen_at',
        title: t('最近出现'),
        dataIndex: 'last_seen_at',
        render: (value) => formatRiskTimestamp(value),
      },
    ],
    [t],
  );

  return (
    <Modal
      title={t('IP历史')}
      visible={visible}
      onCancel={onCancel}
      footer={null}
      width={isMobile ? '94vw' : 680}
      centered={true}
    >
      <div className='mb-3 flex flex-wrap items-center gap-2'>
        <Typography.Text strong>
          {user?.display_name || user?.username || '-'}
        </Typography.Text>
        <Typography.Text type='tertiary' size='small'>
          {t('用户ID')}: {user?.id ?? '-'}
        </Typography.Text>
        <Tag color='white' shape='circle' size='small'>
          {t('IP数')}: {items.length}
        </Tag>
      </div>
      <Table
        columns={columns}
        dataSource={items}
        rowKey='key'
        loading={loading}
        pagination={false}
        size='small'
        scroll={{ x: 'max-content' }}
        empty={
          <Empty
            image={<IllustrationNoResult style={{ width: 120, height: 120 }} />}
            darkModeImage={
              <IllustrationNoResultDark
                style={{ width: 120, height: 120 }}
              />
            }
            description={t('该用户暂无IP记录')}
            style={{ padding: 24 }}
          />
        }
      />
    </Modal>
  );
};

export default IpHistoryModal;
