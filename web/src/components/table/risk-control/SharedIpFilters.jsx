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

import React, { useRef, useState } from 'react';
import { Button, Form } from '@douyinfe/semi-ui';
import { IconSearch } from '@douyinfe/semi-icons';

const QuickChip = ({ active, label, onClick }) => (
  <Button
    htmlType='button'
    size='small'
    theme={active ? 'solid' : 'light'}
    type={active ? 'primary' : 'tertiary'}
    onClick={onClick}
  >
    {label}
  </Button>
);

const SharedIpFilters = ({
  formInitValues,
  resetValues,
  setFormApi,
  onSearch,
  onReset,
  loading,
  t,
}) => {
  const formApiRef = useRef(null);
  const [activeQuick, setActiveQuick] = useState('all');

  const applyQuick = (key, patch) => {
    const current = formApiRef.current?.getValues() || {};
    const next = { ...current, ...patch };
    formApiRef.current?.setValues(next);
    setActiveQuick(key);
    onSearch(next);
  };

  return (
    <Form
      initValues={formInitValues}
      getFormApi={(api) => {
        setFormApi?.(api);
        formApiRef.current = api;
      }}
      onSubmit={(values) => {
        setActiveQuick('');
        onSearch(values);
      }}
      allowEmpty={true}
      autoComplete='off'
      layout='horizontal'
      stopValidateWithError={false}
      className='w-full'
    >
      <div className='mb-2 flex flex-wrap items-center gap-1'>
        <QuickChip
          active={activeQuick === 'all'}
          label={t('全部')}
          onClick={() => applyQuick('all', {
            keyword: '',
            min_users: 2,
            ban_state: 'all',
            active_24h: false,
          })}
        />
        <QuickChip
          active={activeQuick === 'high_risk'}
          label={t('高危（≥3 且含已封禁）')}
          onClick={() => applyQuick('high_risk', {
            min_users: 3,
            ban_state: 'has_banned',
            active_24h: false,
          })}
        />
        <QuickChip
          active={activeQuick === 'multi_user'}
          label={t('多人共用（≥5）')}
          onClick={() => applyQuick('multi_user', {
            min_users: 5,
            ban_state: 'all',
            active_24h: false,
          })}
        />
        <QuickChip
          active={activeQuick === 'active_24h'}
          label={t('24h活跃')}
          onClick={() => applyQuick('active_24h', {
            min_users: 2,
            ban_state: 'all',
            active_24h: true,
          })}
        />
      </div>
      <div className='flex flex-col md:flex-row md:flex-wrap items-stretch md:items-center gap-2 w-full'>
        <div className='w-full md:w-64'>
          <Form.Input
            field='keyword'
            prefix={<IconSearch />}
            placeholder={t('搜索IP、用户名或邮箱')}
            showClear
            pure
            size='small'
          />
        </div>
        <div className='w-full md:w-28'>
          <Form.Select
            field='min_users'
            optionList={[
              { label: t('2 个及以上'), value: 2 },
              { label: t('3 个及以上'), value: 3 },
              { label: t('5 个及以上'), value: 5 },
              { label: t('10 个及以上'), value: 10 },
            ]}
            className='w-full'
            pure
            size='small'
          />
        </div>
        <div className='w-full md:w-36'>
          <Form.Select
            field='ban_state'
            optionList={[
              { label: t('全部'), value: 'all' },
              { label: t('含已封禁'), value: 'has_banned' },
              { label: t('全部已封禁'), value: 'all_banned' },
            ]}
            className='w-full'
            pure
            size='small'
          />
        </div>
        <div className='w-full md:w-auto flex items-center md:px-1'>
          <Form.Checkbox field='active_24h' noLabel>
            {t('24小时活跃')}
          </Form.Checkbox>
        </div>
        <div className='w-full md:w-36'>
          <Form.Select
            field='sort_by'
            optionList={[
              { label: t('用户数'), value: 'user_count' },
              { label: t('最近出现'), value: 'last_seen_at' },
              { label: t('最早出现'), value: 'first_seen_at' },
              { label: t('IP'), value: 'ip' },
            ]}
            className='w-full'
            pure
            size='small'
          />
        </div>
        <div className='w-full md:w-24'>
          <Form.Select
            field='order'
            optionList={[
              { label: t('升序'), value: 'asc' },
              { label: t('降序'), value: 'desc' },
            ]}
            className='w-full'
            pure
            size='small'
          />
        </div>
        <div className='flex gap-2 w-full md:w-auto'>
          <Button
            type='tertiary'
            htmlType='submit'
            loading={loading}
            className='flex-1 md:flex-initial'
            size='small'
          >
            {t('查询')}
          </Button>
          <Button
            type='tertiary'
            className='flex-1 md:flex-initial'
            size='small'
            onClick={() => {
              if (resetValues) {
                formApiRef.current?.setValues({ ...resetValues });
              } else {
                formApiRef.current?.reset();
              }
              setActiveQuick('all');
              setTimeout(() => onReset(), 0);
            }}
          >
            {t('重置')}
          </Button>
        </div>
      </div>
    </Form>
  );
};

export default SharedIpFilters;
