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

import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Empty, Spin, Typography } from '@douyinfe/semi-ui';
import { API } from '../../helpers';
import SupportErrorWorkbench from '../../components/support/SupportErrorWorkbench';

const { Title, Text } = Typography;

const AgentErrors = () => {
  const { t } = useTranslation();
  const [agentState, setAgentState] = useState({
    loading: true,
    isAgent: false,
    error: '',
  });

  useEffect(() => {
    let cancelled = false;
    const loadAgentStatus = async () => {
      try {
        const res = await API.get('/api/agent/self', {
          skipErrorHandler: true,
        });
        if (!res.data?.success) {
          throw new Error(res.data?.message || t('无法确认代理身份'));
        }
        if (!cancelled) {
          setAgentState({
            loading: false,
            isAgent: Boolean(res.data?.data?.is_agent),
            error: '',
          });
        }
      } catch (error) {
        if (!cancelled) {
          setAgentState({
            loading: false,
            isAgent: false,
            error:
              error?.response?.data?.message ||
              error?.message ||
              t('无法确认代理身份'),
          });
        }
      }
    };
    loadAgentStatus();
    return () => {
      cancelled = true;
    };
  }, [t]);

  return (
    <div className='mt-[60px] px-2 pb-6'>
      <div className='flex items-center gap-2 flex-wrap mb-3'>
        <Title heading={4} style={{ margin: 0 }}>
          {t('代理错误')}
        </Title>
        {agentState.isAgent && (
          <Text type='secondary'>
            {t('仅显示您旗下用户最近 24 小时的错误')}
          </Text>
        )}
      </div>
      {agentState.loading ? (
        <div className='flex justify-center py-10'>
          <Spin />
        </div>
      ) : agentState.isAgent ? (
        <SupportErrorWorkbench mode='agent' height='calc(100vh - 180px)' />
      ) : (
        <Empty
          title={agentState.error ? t('无法确认代理身份') : t('仅代理可访问')}
          description={agentState.error || t('该页面只对合作代理开放。')}
        />
      )}
    </div>
  );
};

export default AgentErrors;
