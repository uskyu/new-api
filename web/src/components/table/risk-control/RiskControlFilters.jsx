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

import React, { useRef } from 'react';
import { Button, Form } from '@douyinfe/semi-ui';
import { IconSearch } from '@douyinfe/semi-icons';

const RiskControlFilters = ({
  formInitValues,
  resetValues,
  setFormApi,
  groupOptions,
  onSearch,
  onReset,
  loading,
  t,
}) => {
  const formApiRef = useRef(null);

  return (
    <Form
      initValues={formInitValues}
      getFormApi={(api) => {
        setFormApi(api);
        formApiRef.current = api;
      }}
      onSubmit={(values) => onSearch(values)}
      allowEmpty={true}
      autoComplete='off'
      layout='horizontal'
      stopValidateWithError={false}
      className='w-full'
    >
      <div className='flex flex-col md:flex-row md:flex-wrap items-stretch md:items-center gap-2 w-full'>
        <div className='w-full md:w-64'>
          <Form.Input
            field='keyword'
            prefix={<IconSearch />}
            placeholder={t('支持搜索用户的 ID、用户名、显示名称和邮箱地址')}
            showClear
            pure
            size='small'
          />
        </div>
        <div className='w-full md:w-40'>
          <Form.Select
            field='group'
            placeholder={t('选择分组')}
            optionList={groupOptions}
            className='w-full'
            showClear
            pure
            size='small'
          />
        </div>
        <div className='w-full md:w-40'>
          <Form.Input
            field='ip'
            placeholder={t('输入IP进行精确筛选')}
            showClear
            pure
            size='small'
          />
        </div>
        <div className='w-full md:w-28'>
          <Form.Select
            field='status'
            className='w-full'
            optionList={[
              { label: t('全部'), value: 'all' },
              { label: t('正常'), value: 1 },
              { label: t('已禁用'), value: 2 },
            ]}
            pure
            size='small'
          />
        </div>
        <div className='w-full md:w-72'>
          <Form.DatePicker
            field='lastIpRange'
            type='dateRange'
            format='yyyy-MM-dd'
            className='w-full'
            placeholder={[t('开始日期'), t('结束日期')]}
            showClear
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

export default RiskControlFilters;
