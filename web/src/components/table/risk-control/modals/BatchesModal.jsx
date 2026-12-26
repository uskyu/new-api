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
import {
  Button,
  Empty,
  Modal,
  Pagination,
  Popconfirm,
  Table,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import {
  IllustrationNoResult,
  IllustrationNoResultDark,
} from '@douyinfe/semi-illustrations';
import { useIsMobile } from '../../../../hooks/common/useIsMobile';
import { formatRiskTimestamp } from '../riskControlUtils';

const BatchesModal = ({
  visible,
  onCancel,
  batches,
  loading,
  total,
  page,
  pageSize,
  onPageChange,
  onRevoke,
  t,
}) => {
  const isMobile = useIsMobile();

  const columns = useMemo(
    () => [
      {
        key: 'id',
        title: t('批次ID'),
        dataIndex: 'id',
        width: 90,
        render: (id) => `#${id}`,
      },
      {
        key: 'action',
        title: t('动作'),
        dataIndex: 'action',
        width: 90,
        render: (action) =>
          action === 'disable' ? t('封禁') : action === 'enable' ? t('解封') : action,
      },
      {
        key: 'matched_count',
        title: t('匹配数'),
        dataIndex: 'matched_count',
        width: 90,
      },
      {
        key: 'affected_count',
        title: t('影响数'),
        dataIndex: 'affected_count',
        width: 90,
      },
      {
        key: 'reason',
        title: t('原因'),
        dataIndex: 'reason',
        width: 220,
        render: (reason) => (
          <Typography.Text ellipsis={{ showTooltip: true }}>
            {reason || '-'}
          </Typography.Text>
        ),
      },
      {
        key: 'status',
        title: t('状态'),
        dataIndex: 'status',
        width: 100,
        render: (status, record) => {
          if (status === 'applied' && record.revoked_at > 0) {
            return (
              <Tag color='orange' shape='circle' size='small'>
                {t('处理中')}
              </Tag>
            );
          }
          if (status === 'applied') {
            return (
              <Tag color='green' shape='circle' size='small'>
                {t('已生效')}
              </Tag>
            );
          }
          if (status === 'revoked') {
            return (
              <Tag color='grey' shape='circle' size='small'>
                {t('已撤销')}
              </Tag>
            );
          }
          return (
            <Tag color='white' shape='circle' size='small'>
              {status || '-'}
            </Tag>
          );
        },
      },
      {
        key: 'created_at',
        title: t('时间'),
        dataIndex: 'created_at',
        width: 170,
        render: (value) => formatRiskTimestamp(value),
      },
      {
        key: 'operate',
        title: t('操作'),
        width: 100,
        fixed: 'right',
        render: (text, record) =>
          record.status === 'applied' && record.action === 'disable' ? (
            <Popconfirm
              title={t('确定撤销该批次？')}
              content={t('撤销将恢复本次操作影响的用户状态')}
              okText={t('确认')}
              cancelText={t('取消')}
              onConfirm={() => onRevoke(record.id)}
            >
              <Button size='small' type='warning' theme='light'>
                {t('撤销')}
              </Button>
            </Popconfirm>
          ) : null,
      },
    ],
    [onRevoke, t],
  );

  return (
    <Modal
      title={t('批次记录')}
      visible={visible}
      onCancel={onCancel}
      footer={
        <div className='flex justify-end'>
          <Button onClick={onCancel}>{t('关闭')}</Button>
        </div>
      }
      width={isMobile ? '94vw' : 1000}
      centered={true}
      bodyStyle={{ maxHeight: '70vh', overflowY: 'auto' }}
    >
      <Table
        columns={columns}
        dataSource={batches}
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
            description={t('搜索无结果')}
            style={{ padding: 24 }}
          />
        }
      />
      {total > 0 ? (
        <div className='mt-3 flex justify-center sm:justify-end'>
          <Pagination
            currentPage={page}
            pageSize={pageSize}
            total={total}
            showSizeChanger={false}
            onPageChange={onPageChange}
            size={isMobile ? 'small' : 'default'}
          />
        </div>
      ) : null}
    </Modal>
  );
};

export default BatchesModal;
