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

import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Button,
  Empty,
  Modal,
  Pagination,
  Table,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import {
  IllustrationNoResult,
  IllustrationNoResultDark,
} from '@douyinfe/semi-illustrations';
import { useIsMobile } from '../../../../hooks/common/useIsMobile';
import {
  USER_ROLES,
  renderQuota,
  showError,
} from '../../../../helpers';
import { formatRiskTimestamp } from '../riskControlUtils';
import RiskControlActions from '../RiskControlActions';
import BatchStatusModal from './BatchStatusModal';

const PAGE_SIZE = 10;

const EMPTY_BATCH_TARGET = {
  visible: false,
  action: 'disable',
  userIds: [],
};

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

const renderRole = (role, t) => {
  if (role >= USER_ROLES.ROOT) {
    return (
      <Tag color='violet' shape='circle' size='small'>
        {t('超级管理员')}
      </Tag>
    );
  }
  if (role >= USER_ROLES.ADMIN) {
    return (
      <Tag color='blue' shape='circle' size='small'>
        {t('管理员')}
      </Tag>
    );
  }
  if (role >= USER_ROLES.SUPPORT) {
    return (
      <Tag color='cyan' shape='circle' size='small'>
        {t('支持')}
      </Tag>
    );
  }
  return (
    <Tag color='grey' shape='circle' size='small'>
      {t('普通用户')}
    </Tag>
  );
};

const renderRecharge = (record, t) => {
  const count = Number(record.recharge_count) || 0;
  const hasRecharged = Boolean(record.has_recharged) || count > 0;
  const amount =
    record.recharge_amount != null
      ? Number(record.recharge_amount)
      : record.recharged_amount != null
        ? Number(record.recharged_amount)
        : null;
  return (
    <div className='flex flex-col items-start gap-1'>
      <Tag
        color={hasRecharged ? 'green' : 'grey'}
        shape='circle'
        size='small'
      >
        {hasRecharged ? t('已充值') : t('从未充值')}
      </Tag>
      {count > 0 ? (
        <Typography.Text type='tertiary' size='small'>
          {t('充值 {{count}} 次', { count })}
        </Typography.Text>
      ) : null}
      {amount != null ? (
        <Typography.Text type='tertiary' size='small'>
          {renderQuota(amount)}
        </Typography.Text>
      ) : null}
    </div>
  );
};

const RiskUserBatchListModal = ({
  visible,
  title,
  contextContent,
  emptyText,
  loadErrorMessage,
  loadUsers,
  onApplySelectedBatch,
  onCancel,
  t,
}) => {
  const isMobile = useIsMobile();
  const [items, setItems] = useState([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [selectedRowKeys, setSelectedRowKeys] = useState([]);
  const [batchTarget, setBatchTarget] = useState(EMPTY_BATCH_TARGET);

  const loadUsersRef = useRef(loadUsers);
  loadUsersRef.current = loadUsers;

  const fetchPage = async (nextPage) => {
    setLoading(true);
    try {
      const data = await loadUsersRef.current(nextPage, PAGE_SIZE);
      setItems(
        (data?.items || []).map((item) => ({
          ...item,
          key: item.id,
        })),
      );
      setTotal(Number(data?.total) || 0);
      setPage(Number(data?.page) || nextPage);
    } catch (error) {
      showError(error?.message || loadErrorMessage || t('加载关联用户失败'));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (visible) {
      setItems([]);
      setSelectedRowKeys([]);
      setPage(1);
      setTotal(0);
      setBatchTarget(EMPTY_BATCH_TARGET);
      fetchPage(1);
    } else {
      setBatchTarget(EMPTY_BATCH_TARGET);
    }
  }, [visible]);

  const openSelectedBatch = (action) => {
    if (selectedRowKeys.length === 0) {
      showError(t('请先选择用户'));
      return;
    }
    setBatchTarget({
      visible: true,
      action,
      userIds: selectedRowKeys,
    });
  };

  const openUserBatch = (record) => {
    setBatchTarget({
      visible: true,
      action: record.status === 1 ? 'disable' : 'enable',
      userIds: [record.id],
    });
  };

  const handleSelectPage = () => {
    const pageIds = items.map((item) => item.id);
    setSelectedRowKeys((previous) => {
      const merged = new Set(previous);
      pageIds.forEach((id) => merged.add(id));
      return Array.from(merged);
    });
  };

  const handleBatchConfirm = async (reason) => {
    const data = await onApplySelectedBatch(
      batchTarget.action,
      batchTarget.userIds,
      reason,
    );
    setSelectedRowKeys([]);
    await fetchPage(page);
    return data;
  };

  const columns = useMemo(
    () => [
      {
        key: 'id',
        title: t('用户ID'),
        dataIndex: 'id',
        width: 90,
        fixed: 'left',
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
        key: 'status',
        title: t('状态'),
        dataIndex: 'status',
        width: 90,
        render: (value, record) => renderUserStatus(record, t),
      },
      {
        key: 'recharge',
        title: t('充值'),
        dataIndex: 'recharge_count',
        width: 150,
        render: (value, record) => renderRecharge(record, t),
      },
      {
        key: 'quota',
        title: t('额度'),
        dataIndex: 'quota',
        width: 120,
        render: (quota) => renderQuota(Number(quota) || 0),
      },
      {
        key: 'role',
        title: t('角色'),
        dataIndex: 'role',
        width: 100,
        render: (role) => renderRole(Number(role) || 0, t),
      },
      {
        key: 'last_seen_at',
        title: t('最近出现'),
        dataIndex: 'last_api_activity_at',
        width: 170,
        render: (value, record) =>
          formatRiskTimestamp(
            value || record.last_ip_at || record.last_seen_at,
          ),
      },
      {
        key: 'operate',
        title: t('操作'),
        width: 100,
        fixed: 'right',
        render: (value, record) => (
          <Button
            size='small'
            theme='light'
            type={record.status === 1 ? 'danger' : 'primary'}
            onClick={() => openUserBatch(record)}
          >
            {record.status === 1 ? t('封禁') : t('解封')}
          </Button>
        ),
      },
    ],
    [t],
  );

  return (
    <>
      <Modal
        title={title}
        visible={visible}
        onCancel={onCancel}
        footer={
          <div className='flex justify-end'>
            <Button onClick={onCancel}>{t('关闭')}</Button>
          </div>
        }
        width={isMobile ? '96vw' : 1120}
        centered={true}
        bodyStyle={{ maxHeight: '72vh', overflowY: 'auto' }}
        className='!rounded-xl'
      >
        {contextContent ? <div className='mb-3'>{contextContent}</div> : null}
        <RiskControlActions
          selectedCount={selectedRowKeys.length}
          onDisableSelected={() => openSelectedBatch('disable')}
          onEnableSelected={() => openSelectedBatch('enable')}
          onClearSelection={() => setSelectedRowKeys([])}
          onSelectPage={handleSelectPage}
          showFilterButton={false}
          t={t}
        />
        <div className='mt-3'>
          <Table
            columns={columns}
            dataSource={items}
            rowKey='key'
            loading={loading}
            rowSelection={{
              selectedRowKeys,
              onChange: (keys) => setSelectedRowKeys(keys),
            }}
            pagination={false}
            size='small'
            scroll={{ x: 'max-content' }}
            empty={
              <Empty
                image={
                  <IllustrationNoResult style={{ width: 120, height: 120 }} />
                }
                darkModeImage={
                  <IllustrationNoResultDark
                    style={{ width: 120, height: 120 }}
                  />
                }
                description={emptyText || t('暂无关联用户')}
                style={{ padding: 24 }}
              />
            }
          />
        </div>
        {total > 0 ? (
          <div className='mt-3 flex justify-center sm:justify-end'>
            <Pagination
              currentPage={page}
              pageSize={PAGE_SIZE}
              total={total}
              showSizeChanger={false}
              onPageChange={fetchPage}
              size={isMobile ? 'small' : 'default'}
            />
          </div>
        ) : null}
      </Modal>

      <BatchStatusModal
        visible={batchTarget.visible}
        mode='users'
        action={batchTarget.action}
        ip=''
        targetCount={batchTarget.userIds.length}
        onSubmit={handleBatchConfirm}
        onCancel={() => setBatchTarget(EMPTY_BATCH_TARGET)}
        t={t}
      />
    </>
  );
};

export default RiskUserBatchListModal;
