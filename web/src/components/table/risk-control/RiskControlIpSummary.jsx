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
import { Button, Tag, Typography } from '@douyinfe/semi-ui';
import { IconAlertTriangle } from '@douyinfe/semi-icons';
import { formatRiskTimestamp } from './riskControlUtils';

const RiskControlIpSummary = ({
  ip,
  summary,
  loading,
  onDisableAll,
  t,
}) => {
  if (!ip) {
    return null;
  }

  return (
    <div className='mb-3 rounded-xl border border-amber-200 bg-amber-50/70 px-3 py-3'>
      <div className='flex flex-col lg:flex-row lg:items-center lg:justify-between gap-3'>
        <div className='flex flex-col sm:flex-row sm:flex-wrap sm:items-center gap-2 min-w-0'>
          <Tag color='amber' shape='circle'>
            IP: {ip}
          </Tag>
          <Typography.Text size='small'>
            {t('该IP关联账号')}: {summary?.user_count ?? '-'}
          </Typography.Text>
          <Typography.Text size='small'>
            {t('最近出现')}:{' '}
            {loading
              ? t('处理中')
              : formatRiskTimestamp(summary?.last_seen_at)}
          </Typography.Text>
          <span className='inline-flex items-center gap-1 text-xs text-amber-700'>
            <IconAlertTriangle size={14} />
            {t('共用IP可能包含正常用户')}
          </span>
        </div>
        <Button
          size='small'
          type='danger'
          theme='solid'
          disabled={!summary?.user_count}
          onClick={onDisableAll}
          className='w-full sm:w-auto'
        >
          {t('封禁该IP全部账号')}
        </Button>
      </div>
    </div>
  );
};

export default RiskControlIpSummary;
