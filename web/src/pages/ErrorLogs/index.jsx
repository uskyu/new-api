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
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { Button, Typography } from '@douyinfe/semi-ui';
import { isRoot } from '../../helpers';
import SupportErrorWorkbench from '../../components/support/SupportErrorWorkbench';

const { Title } = Typography;

const ErrorLogs = () => {
  const { t } = useTranslation();
  const navigate = useNavigate();

  return (
    <div className='mt-[60px] px-2 pb-6'>
      <div className='flex items-center justify-between gap-2 flex-wrap mb-3'>
        <Title heading={4} style={{ margin: 0 }}>
          {t('错误处理')}
        </Title>
        {isRoot() && (
          <Button
            type='primary'
            theme='light'
            onClick={() => navigate('/console/agent-overview')}
          >
            {t('代理处理概况')}
          </Button>
        )}
      </div>
      <SupportErrorWorkbench height='calc(100vh - 180px)' />
    </div>
  );
};

export default ErrorLogs;
