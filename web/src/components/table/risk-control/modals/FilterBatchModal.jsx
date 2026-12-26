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
import {
  Banner,
  Button,
  InputNumber,
  Modal,
  Select,
  Table,
  Tag,
  TextArea,
  Typography,
} from '@douyinfe/semi-ui';
import { useIsMobile } from '../../../../hooks/common/useIsMobile';
import {
  getCurrencyConfig,
  getQuotaPerUnit,
  renderQuota,
  showError,
} from '../../../../helpers';

const DEFAULT_DRAFT = {
  windowPreset: '10000',
  customWindow: 30000,
  order: 'asc',
  balanceOp: 'none',
  balanceAmount: undefined,
  recharge: 'all',
  reason: '',
};

const FilterBatchModal = ({
  visible,
  onCancel,
  onPreview,
  onApply,
  t,
}) => {
  const isMobile = useIsMobile();
  const [draft, setDraft] = useState(DEFAULT_DRAFT);
  const [preview, setPreview] = useState(null);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [applying, setApplying] = useState(false);
  const [result, setResult] = useState(null);
  const currency = getCurrencyConfig();
  const quotaPerUnit = Number(getQuotaPerUnit()) || 500000;

  useEffect(() => {
    if (visible) {
      setDraft(DEFAULT_DRAFT);
      setPreview(null);
      setPreviewLoading(false);
      setApplying(false);
      setResult(null);
    }
  }, [visible]);

  const updateDraft = (patch) => {
    setPreview(null);
    setResult(null);
    setDraft((previous) => ({ ...previous, ...patch }));
  };

  const getWindowLimit = () =>
    draft.windowPreset === 'custom'
      ? Number(draft.customWindow)
      : Number(draft.windowPreset);

  const convertBalanceToQuota = () => {
    if (draft.balanceOp === 'none') {
      return 0;
    }
    const amount = Number(draft.balanceAmount);
    if (currency.type === 'TOKENS') {
      return Math.round(amount);
    }
    return Math.round(
      (amount / (Number(currency.rate) || 1)) * quotaPerUnit,
    );
  };

  const buildPayload = () => ({
    window_limit: getWindowLimit(),
    order: draft.order,
    balance_op: draft.balanceOp,
    balance_quota: convertBalanceToQuota(),
    recharge: draft.recharge,
    status: 1,
  });

  const validateDraft = () => {
    const windowLimit = getWindowLimit();
    if (
      !Number.isInteger(windowLimit) ||
      windowLimit < 1 ||
      windowLimit > 30000
    ) {
      showError(t('窗口数量必须在1到30000之间'));
      return false;
    }
    if (
      draft.balanceOp !== 'none' &&
      (!Number.isFinite(Number(draft.balanceAmount)) ||
        Number(draft.balanceAmount) <= 0)
    ) {
      showError(t('请输入有效的余额金额'));
      return false;
    }
    return true;
  };

  const loadPreview = async () => {
    if (!validateDraft()) {
      return;
    }
    setPreviewLoading(true);
    try {
      const data = await onPreview(buildPayload());
      setPreview(data || null);
      setResult(null);
    } catch (error) {
      showError(error?.message || t('操作失败，请重试'));
    } finally {
      setPreviewLoading(false);
    }
  };

  const handleApply = async () => {
    if (!preview) {
      showError(t('请先预览匹配用户'));
      return;
    }
    if (!draft.reason.trim()) {
      showError(t('请输入操作原因'));
      return;
    }
    setApplying(true);
    try {
      const data = await onApply(
        buildPayload(),
        preview,
        draft.reason.trim(),
      );
      if (data?.conflict) {
        await loadPreview();
        return;
      }
      setResult(data || null);
    } catch (error) {
      showError(error?.message || t('操作失败，请重试'));
    } finally {
      setApplying(false);
    }
  };

  const sampleColumns = [
    {
      key: 'id',
      title: t('用户ID'),
      dataIndex: 'id',
      width: 80,
    },
    {
      key: 'username',
      title: t('用户名'),
      dataIndex: 'display_name',
      render: (displayName, record) =>
        displayName || record.username || '-',
    },
    {
      key: 'email',
      title: t('邮箱'),
      dataIndex: 'email',
      render: (email) => email || '-',
    },
    {
      key: 'quota',
      title: t('余额'),
      dataIndex: 'quota',
      width: 120,
      render: (quota, record) =>
        renderQuota(Number(quota ?? record.balance_quota) || 0),
    },
  ];

  const footer = result ? (
    <div className='flex justify-end'>
      <Button onClick={onCancel}>{t('关闭')}</Button>
    </div>
  ) : (
    <div className='flex flex-col-reverse sm:flex-row justify-end gap-2'>
      <Button onClick={onCancel} className='w-full sm:w-auto'>
        {t('取消')}
      </Button>
      <Button
        onClick={loadPreview}
        loading={previewLoading}
        className='w-full sm:w-auto'
      >
        {t('预览')}
      </Button>
      <Button
        type='danger'
        theme='solid'
        onClick={handleApply}
        loading={applying}
        disabled={!preview || !draft.reason.trim()}
        className='w-full sm:w-auto'
      >
        {t('封禁匹配用户')}
      </Button>
    </div>
  );

  return (
    <Modal
      title={t('批量筛选')}
      visible={visible}
      onCancel={onCancel}
      footer={footer}
      width={isMobile ? '94vw' : 920}
      centered={true}
      maskClosable={false}
      bodyStyle={{ maxHeight: '70vh', overflowY: 'auto' }}
      className='!rounded-xl'
    >
      {result ? (
        <div className='space-y-3'>
          <Banner
            type='success'
            closeIcon={null}
            description={t('已影响 {{affected}} 个用户，跳过 {{skipped}} 个', {
              affected: result.affected || 0,
              skipped: result.skipped || 0,
            })}
          />
          <div className='flex flex-wrap gap-2'>
            <Tag color='white' shape='circle'>
              {t('匹配数')}: {result.matched ?? '-'}
            </Tag>
            <Tag color='white' shape='circle'>
              {t('影响数')}: {result.affected ?? '-'}
            </Tag>
            <Tag color='white' shape='circle'>
              {t('跳过')}: {result.skipped ?? '-'}
            </Tag>
            {(result.batch_ids || [result.batch_id]).filter(Boolean).map((id) => (
              <Tag key={id} color='blue' shape='circle'>
                {t('批次ID')}: #{id}
              </Tag>
            ))}
          </div>
          {Array.isArray(result.skipped_users) &&
          result.skipped_users.length > 0 ? (
            <div className='rounded-lg border border-amber-200 bg-amber-50/70 p-3'>
              <Typography.Text strong size='small'>
                {t('跳过用户')}
              </Typography.Text>
              <ul className='mt-2 space-y-1 text-xs text-gray-700'>
                {result.skipped_users.slice(0, 5).map((item, index) => (
                  <li key={`${item.user_id || index}-${index}`}>
                    <span className='font-medium'>
                      {item.username || `#${item.user_id}`}
                    </span>
                    {' - '}
                    {item.reason || '-'}
                  </li>
                ))}
              </ul>
              {result.skipped_users.length > 5 ? (
                <div className='mt-2 text-xs text-gray-500'>
                  {t('仅显示前5条')}
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : (
        <div className='space-y-4'>
          <div className='grid grid-cols-1 md:grid-cols-2 gap-3'>
            <div>
              <div className='mb-1 text-xs font-medium text-gray-600'>
                {t('筛选窗口')}
              </div>
              <Select
                value={draft.windowPreset}
                optionList={[
                  { label: t('前1万'), value: '10000' },
                  { label: t('前2万'), value: '20000' },
                  { label: t('前3万'), value: '30000' },
                  { label: t('自定义'), value: 'custom' },
                ]}
                onChange={(value) => updateDraft({ windowPreset: value })}
                className='w-full'
              />
              {draft.windowPreset === 'custom' ? (
                <InputNumber
                  value={draft.customWindow}
                  min={1}
                  max={30000}
                  precision={0}
                  onChange={(value) => updateDraft({ customWindow: value })}
                  className='w-full mt-2'
                  placeholder={t('输入窗口数量')}
                />
              ) : null}
            </div>
            <div>
              <div className='mb-1 text-xs font-medium text-gray-600'>
                {t('排序')}
              </div>
              <Select
                value={draft.order}
                optionList={[
                  { label: t('最早注册'), value: 'asc' },
                  { label: t('最新注册'), value: 'desc' },
                ]}
                onChange={(value) => updateDraft({ order: value })}
                className='w-full'
              />
            </div>
            <div>
              <div className='mb-1 text-xs font-medium text-gray-600'>
                {t('余额条件')}
              </div>
              <div className='flex flex-col sm:flex-row gap-2'>
                <Select
                  value={draft.balanceOp}
                  optionList={[
                    { label: t('无'), value: 'none' },
                    { label: t('余额低于'), value: 'lt' },
                    { label: t('余额高于'), value: 'gt' },
                  ]}
                  onChange={(value) => updateDraft({ balanceOp: value })}
                  className='w-full sm:w-40'
                />
                <InputNumber
                  value={draft.balanceAmount}
                  min={0}
                  precision={2}
                  disabled={draft.balanceOp === 'none'}
                  onChange={(value) => updateDraft({ balanceAmount: value })}
                  className='w-full sm:flex-1'
                  placeholder={t('输入金额')}
                  prefix={
                    currency.type === 'TOKENS' ? t('额度') : currency.symbol
                  }
                />
              </div>
              <Typography.Text type='tertiary' size='small'>
                {currency.type === 'TOKENS'
                  ? t('当前显示单位为额度')
                  : t('当前货币：{{symbol}}', { symbol: currency.symbol })}
              </Typography.Text>
            </div>
            <div>
              <div className='mb-1 text-xs font-medium text-gray-600'>
                {t('充值状态')}
              </div>
              <Select
                value={draft.recharge}
                optionList={[
                  { label: t('全部'), value: 'all' },
                  { label: t('从未充值'), value: 'never' },
                  { label: t('已充值'), value: 'has' },
                ]}
                onChange={(value) => updateDraft({ recharge: value })}
                className='w-full'
              />
            </div>
            <div>
              <div className='mb-1 text-xs font-medium text-gray-600'>
                {t('状态')}
              </div>
              <Tag color='green' shape='circle'>
                {t('正常')}
              </Tag>
            </div>
          </div>

          {preview ? (
            <div className='space-y-3'>
              <div className='grid grid-cols-2 lg:grid-cols-4 gap-2'>
                <div className='rounded-lg bg-gray-50 p-3'>
                  <div className='text-xs text-gray-500'>{t('候选数')}</div>
                  <div className='mt-1 text-lg font-semibold'>
                    {preview.candidate_count ?? 0}
                  </div>
                </div>
                <div className='rounded-lg bg-gray-50 p-3'>
                  <div className='text-xs text-gray-500'>{t('匹配数')}</div>
                  <div className='mt-1 text-lg font-semibold'>
                    {preview.matched_count ?? 0}
                  </div>
                </div>
                <div className='rounded-lg bg-gray-50 p-3'>
                  <div className='text-xs text-gray-500'>
                    {t('其中从未充值')}
                  </div>
                  <div className='mt-1 text-lg font-semibold'>
                    {preview.never_recharged_count ?? 0}
                  </div>
                </div>
                <div className='rounded-lg bg-gray-50 p-3'>
                  <div className='text-xs text-gray-500'>
                    {t('余额合计')}
                  </div>
                  <div className='mt-1 text-lg font-semibold'>
                    {renderQuota(Number(preview.balance_sum) || 0)}
                  </div>
                </div>
              </div>
              <div>
                <div className='mb-2 flex items-center justify-between'>
                  <Typography.Text strong>{t('示例用户')}</Typography.Text>
                  <Typography.Text type='tertiary' size='small'>
                    {t('仅显示前10条')}
                  </Typography.Text>
                </div>
                <Table
                  columns={sampleColumns}
                  dataSource={preview.sample || []}
                  rowKey={(record) => record.id}
                  pagination={false}
                  size='small'
                  scroll={{ x: 'max-content' }}
                />
              </div>
            </div>
          ) : null}

          <div>
            <div className='mb-2 font-medium'>{t('操作原因')}</div>
            <TextArea
              value={draft.reason}
              onChange={(value) => updateDraft({ reason: value })}
              placeholder={t('请输入操作原因')}
              autosize={{ minRows: 3, maxRows: 6 }}
              maxLength={500}
              showCount
            />
            {!preview ? (
              <div className='mt-2 text-xs text-gray-500'>
                {t('请先预览匹配用户')}
              </div>
            ) : null}
          </div>
        </div>
      )}
    </Modal>
  );
};

export default FilterBatchModal;
