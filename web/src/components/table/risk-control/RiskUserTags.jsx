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
import { Tag, Tooltip, Typography } from '@douyinfe/semi-ui';

const getUserLabel = (user) => {
  if (!user) return '-';
  const idPart = user.id !== undefined && user.id !== null ? `#${user.id}` : '';
  const namePart = user.username || user.display_name || '';
  const emailPart = user.email ? ` · ${user.email}` : '';
  return [idPart, namePart].filter(Boolean).join(' ') + emailPart;
};

const RiskUserTags = ({ users = [], max = 3, onOpenMore }) => {
  if (!Array.isArray(users) || users.length === 0) {
    return <Typography.Text type='tertiary'>-</Typography.Text>;
  }

  const visibleUsers = users.slice(0, max);
  const remaining = users.length - visibleUsers.length;

  return (
    <div className='flex flex-wrap items-center gap-1'>
      {visibleUsers.map((user, index) => {
        const label = getUserLabel(user);
        return (
          <Tooltip key={`${user.id ?? index}-${index}`} content={label}>
            <Tag
              color={user.status === 2 ? 'red' : 'light-blue'}
              shape='circle'
              size='small'
              className='!max-w-[210px]'
            >
              <span className='block max-w-[190px] truncate'>{label}</span>
            </Tag>
          </Tooltip>
        );
      })}
      {remaining > 0 ? (
        <Tag
          color='white'
          shape='circle'
          size='small'
          className={onOpenMore ? 'cursor-pointer' : ''}
          onClick={
            onOpenMore
              ? (event) => {
                  event.stopPropagation();
                  onOpenMore();
                }
              : undefined
          }
        >
          +{remaining}
        </Tag>
      ) : null}
    </div>
  );
};

export default RiskUserTags;
