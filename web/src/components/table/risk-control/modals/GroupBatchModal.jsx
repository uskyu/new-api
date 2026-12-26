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
  Checkbox,
  Modal,
  Tag,
  TextArea,
  Typography,
} from '@douyinfe/semi-ui';
import { useIsMobile } from '../../../../hooks/common/useIsMobile';
import { showError } from '../../../../helpers';

const GroupBatchModal = ({
  visible,
  mode,
  action,
  target,
  onSubmit,
  onCancel,
  t,
}) => {
  const isMobile = useIsMobile();
  const [reason, setReason] = useState('');
  const [includeInviter, setIncludeInviter] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [result, setResult] = useState(null);

  const isInviter = mode === 'inviter';
  const isDisable = action === 'disable';
  const directInviteCount =
    Number(target?.direct_invite_count ?? target?.invitee_count) || 0;
  const userCount = Number(target?.user_count) || 0;
  const bannedCount = Number(target?.banned_count) || 0;
  const totalCount = isInviter
    ? directInviteCount + (includeInviter ? 1 : 0)
    : userCount;

  useEffect(() => {
    if (visible) {
      setReason('');
      setIncludeInviter(true);
      setSubmitting(false);
      setResult(null);
    }
  }, [visible]);

  let title;
  if (isInviter) {
    title = isDisable
      ? t('确认封禁邀请人及其被邀请人')
      : t('确认解封邀请人及其被邀请人');
  } else {
    title = isDisable
      ? t('确认封禁该 IP 下全部账号')
      : t('确认解封该 IP 下全部账号');
  }

  const handleConfirm = async () => {
    if (!reason.trim()) {
      showError(t('请输入操作原因'));
      return;
    }
    setSubmitting(true);
    try {
      const data = await onSubmit(reason.trim(), includeInviter);
      setResult(data || null);
    } catch (error) {
      showError(error?.message || t('操作失败，请重试'));
    } finally {
      setSubmitting(false);
    }
  };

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
        type={isDisable ? 'danger' : 'primary'}
        theme='solid'
        loading={submitting}
        disabled={totalCount === 0}
        onClick={handleConfirm}
        className='w-full sm:w-auto'
      >
        {isDisable ? t('封禁') : t('解封')}
      </Button>
    </div>
  );

  return (
    <Modal
      title={title}
      visible={visible}
      onCancel={onCancel}
      footer={footer}
      width={isMobile ? '94vw' : 560}
      centered={true}
      maskClosable={false}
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
          <div className='flex flex-wrap gap-2 text-sm'>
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
          {!isInviter && isDisable ? (
            <Banner
              type='warning'
              closeIcon={null}
              description={t(
                '共用IP可能包含正常用户，封禁前请确认关联账号范围。',
              )}
            />
          ) : null}
          <div className='flex flex-wrap items-center gap-2'>
            {isInviter ? (
              <>
                <Tag color='cyan' shape='circle'>
                  #{target?.inviter_id ?? '-'}
                </Tag>
                <Typography.Text strong>
                  {target?.display_name || target?.username || '-'}
                </Typography.Text>
              </>
            ) : (
              <Tag color='light-blue' shape='circle'>
                IP: {target?.ip || '-'}
              </Tag>
            )}
            <Tag color='white' shape='circle'>
              {t('共 {{count}} 个账号', { count: totalCount })}
            </Tag>
            {isInviter && includeInviter ? (
              <Tag color='blue' shape='circle' size='small'>
                {t('含邀请人本人')}
              </Tag>
            ) : null}
            {!isInviter && bannedCount > 0 ? (
              <Tag color='red' shape='circle' size='small'>
                {t('已封禁')} {bannedCount}
              </Tag>
            ) : null}
          </div>
          {isInviter ? (
            <Checkbox
              checked={includeInviter}
              onChange={(event) => setIncludeInviter(event.target.checked)}
            >
              {isDisable
                ? t('同时封禁邀请人本人')
                : t('同时解封邀请人本人')}
            </Checkbox>
          ) : null}
          <div>
            <div className='mb-2 font-medium'>{t('操作原因')}</div>
            <TextArea
              value={reason}
              onChange={(value) => setReason(value)}
              placeholder={t('请输入操作原因')}
              autosize={{ minRows: 3, maxRows: 6 }}
              maxLength={500}
              showCount
            />
          </div>
          <Typography.Text type='tertiary' size='small'>
            {isDisable
              ? t('封禁后这些账号将无法登录和调用 API。')
              : t('解封后这些账号将恢复登录和 API 调用。')}
          </Typography.Text>
        </div>
      )}
    </Modal>
  );
};

export default GroupBatchModal;
