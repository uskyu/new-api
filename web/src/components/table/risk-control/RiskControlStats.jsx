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
import { Card, Skeleton, Typography } from '@douyinfe/semi-ui';
import { Activity, Share2, UserCheck, Users } from 'lucide-react';
import { renderNumber } from '../../../helpers';

const STAT_ITEMS = [
  {
    key: 'tracked_users',
    label: '已记录用户',
    icon: Users,
    color: '#1664FF',
  },
  {
    key: 'shared_ip_groups',
    label: '同IP组',
    icon: Share2,
    color: '#FF8A00',
  },
  {
    key: 'inviter_count',
    label: '邀请人',
    icon: UserCheck,
    color: '#3CC780',
  },
  {
    key: 'active_records_24h',
    label: '24小时活跃记录',
    icon: Activity,
    color: '#7442D4',
  },
];

const formatStatValue = (value) => {
  if (value === null || value === undefined || value === '') {
    return '-';
  }
  const numeric = Number(value);
  if (Number.isNaN(numeric)) {
    return '-';
  }
  return renderNumber(numeric);
};

const RiskControlStats = ({ overview, loading, t }) => {
  return (
    <div className='mb-4 grid grid-cols-2 gap-2 sm:grid-cols-4'>
      {STAT_ITEMS.map((item) => {
        const Icon = item.icon;
        return (
          <Card
            key={item.key}
            bordered
            bodyStyle={{ padding: '12px 14px' }}
            className='!rounded-xl'
          >
            <div className='flex items-center justify-between gap-2'>
              <Typography.Text
                type='tertiary'
                size='small'
                ellipsis={{ showTooltip: true }}
              >
                {t(item.label)}
              </Typography.Text>
              <span style={{ color: item.color }} className='shrink-0'>
                <Icon size={16} />
              </span>
            </div>
            <div className='mt-1 min-h-[26px] text-xl font-semibold text-[var(--semi-color-text-0)]'>
              {loading ? (
                <Skeleton.Title
                  active
                  style={{ width: 56, height: 20, marginTop: 3 }}
                />
              ) : (
                formatStatValue(overview?.[item.key])
              )}
            </div>
          </Card>
        );
      })}
    </div>
  );
};

export default RiskControlStats;
