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

import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Card, Empty, Table, Tag, Typography } from '@douyinfe/semi-ui';
import {
  API,
  getCurrentUserRole,
  USER_ROLES,
  timestamp2string,
} from '../../helpers';

const { Title, Text } = Typography;

const AgentOverview = () => {
  const { t } = useTranslation();
  const isRootUser = getCurrentUserRole() === USER_ROLES.ROOT;
  const [items, setItems] = useState([]);
  const [total, setTotal] = useState(0);
  const [truncated, setTruncated] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const loadSummary = useCallback(async () => {
    if (!isRootUser) {
      return;
    }
    setLoading(true);
    setError('');
    try {
      const res = await API.get('/api/log/errors/agent-summary', {
        skipErrorHandler: true,
        timeout: 30000,
      });
      if (!res.data?.success) {
        throw new Error(res.data?.message || t('加载代理处理概况失败'));
      }
      const data = res.data?.data || {};
      setItems(Array.isArray(data.items) ? data.items : []);
      setTotal(Number(data.total) || 0);
      setTruncated(Boolean(data.truncated));
    } catch (requestError) {
      setItems([]);
      setTotal(0);
      setTruncated(false);
      setError(
        requestError?.response?.data?.message ||
          requestError?.message ||
          t('加载代理处理概况失败'),
      );
    } finally {
      setLoading(false);
    }
  }, [isRootUser, t]);

  useEffect(() => {
    loadSummary();
  }, [loadSummary]);

  const columns = [
    {
      title: t('代理'),
      dataIndex: 'username',
      render: (_, record) => (
        <div className='flex flex-col'>
          <Text strong>{record.username || record.display_name || '-'}</Text>
          <Text type='secondary' size='small'>
            {record.display_name ? `${record.display_name} · ` : ''}#
            {record.agent_user_id}
          </Text>
        </div>
      ),
    },
    {
      title: t('层级'),
      dataIndex: 'level',
      render: (_, record) => {
        const isPrimary = record.level === 'primary';
        return (
          <div className='flex flex-col items-start gap-1'>
            <Tag color={isPrimary ? 'blue' : 'grey'} size='small'>
              {isPrimary ? t('一级') : t('二级')}
            </Tag>
            <Text type='secondary' size='small'>
              {isPrimary ? t('含下级代理') : t('仅直属')}
            </Text>
          </div>
        );
      },
    },
    {
      title: t('有错误用户数'),
      dataIndex: 'error_user_count',
      render: (value) => Number(value) || 0,
    },
    {
      title: t('错误数'),
      dataIndex: 'error_count',
      render: (value) => Number(value) || 0,
    },
    {
      title: t('待处理'),
      dataIndex: 'pending_count',
      render: (value) => Number(value) || 0,
    },
    {
      title: t('有新错误'),
      dataIndex: 'reopened_count',
      render: (value) => Number(value) || 0,
    },
    {
      title: t('已完成'),
      dataIndex: 'completed_count',
      render: (value) => Number(value) || 0,
    },
    {
      title: t('最近处理人'),
      dataIndex: 'last_handler_name',
      render: (value) => value || '-',
    },
    {
      title: t('最近处理时间'),
      dataIndex: 'last_handled_at',
      render: (value) =>
        Number(value) > 0 ? timestamp2string(Number(value)) : '-',
    },
  ];

  return (
    <div className='mt-[60px] px-2 pb-6'>
      <div className='flex items-center justify-between gap-2 flex-wrap mb-3'>
        <div>
          <Title heading={4} style={{ margin: 0 }}>
            {t('代理处理概况')}
          </Title>
          <Text type='secondary'>{t('最近24小时全平台代理处理情况')}</Text>
        </div>
        {isRootUser && (
          <Button onClick={loadSummary} loading={loading}>
            {t('刷新')}
          </Button>
        )}
      </div>

      {!isRootUser ? (
        <Card>
          <Empty
            title={t('仅全平台管理员可访问')}
            description={t('该页面仅对全平台管理员开放。')}
          />
        </Card>
      ) : (
        <Card bodyStyle={{ padding: 0 }}>
          {!error && (
            <div className='flex items-center justify-end gap-2 flex-wrap px-4 py-3'>
              <Text type='secondary' size='small'>
                {loading
                  ? t('加载中...')
                  : t('共 {{count}} 个代理', { count: total })}
              </Text>
              {truncated && (
                <Tag color='orange' size='small'>
                  {t('仅显示部分代理数据')}
                </Tag>
              )}
            </div>
          )}
          {error ? (
            <div className='py-8'>
              <Empty title={t('加载代理处理概况失败')} description={error} />
              <div className='flex justify-center mt-3'>
                <Button onClick={loadSummary}>{t('重试')}</Button>
              </div>
            </div>
          ) : (
            <Table
              rowKey='agent_user_id'
              columns={columns}
              dataSource={items}
              loading={loading}
              pagination={false}
              empty={
                <Empty
                  title={t('暂无代理处理数据')}
                  description={t('最近24小时内暂无代理处理记录')}
                />
              }
            />
          )}
        </Card>
      )}
    </div>
  );
};

export default AgentOverview;
