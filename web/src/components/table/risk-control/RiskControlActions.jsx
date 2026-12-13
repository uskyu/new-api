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
import { Button, Typography } from '@douyinfe/semi-ui';
import { IconFilter } from '@douyinfe/semi-icons';

const RiskControlActions = ({
  selectedCount,
  onDisableSelected,
  onEnableSelected,
  onClearSelection,
  onOpenFilterModal,
  onSelectPage,
  showFilterButton = true,
  t,
}) => {
  return (
    <div className='flex flex-col md:flex-row md:items-center md:justify-between gap-2 w-full'>
      <div className='flex flex-col md:flex-row md:items-center gap-2'>
        <Typography.Text type='tertiary' size='small'>
          {selectedCount > 0
            ? t('已选 {{count}} 个用户', { count: selectedCount })
            : t('勾选用户后可批量封禁或解封')}
        </Typography.Text>
        <div className='flex flex-wrap gap-2'>
          <Button
            size='small'
            type='danger'
            theme='light'
            disabled={selectedCount === 0}
            onClick={onDisableSelected}
          >
            {t('封禁选中')}
          </Button>
          <Button
            size='small'
            type='primary'
            theme='light'
            disabled={selectedCount === 0}
            onClick={onEnableSelected}
          >
            {t('解封选中')}
          </Button>
          {selectedCount > 0 ? (
            <Button size='small' type='tertiary' onClick={onClearSelection}>
              {t('取消选择')}
            </Button>
          ) : null}
          {onSelectPage ? (
            <Button size='small' type='tertiary' onClick={onSelectPage}>
              {t('全选本页')}
            </Button>
          ) : null}
        </div>
      </div>
      <Button
        size='small'
        type='primary'
        theme='outline'
        icon={<IconFilter />}
        onClick={onOpenFilterModal}
        className={showFilterButton ? 'w-full md:w-auto' : 'hidden'}
      >
        {t('批量筛选')}
      </Button>
    </div>
  );
};

export default RiskControlActions;
