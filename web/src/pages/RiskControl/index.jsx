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

import React, { useState } from 'react';
import {
  Button,
  TabPane,
  Tabs,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { IconHistory, IconRefresh } from '@douyinfe/semi-icons';
import CardPro from '../../components/common/ui/CardPro';
import { useRiskControlData } from '../../hooks/risk-control/useRiskControlData';
import { useIsMobile } from '../../hooks/common/useIsMobile';
import {
  createCardProPagination,
  renderNumber,
  showError,
} from '../../helpers';
import InviterFilters from '../../components/table/risk-control/InviterFilters';
import InviterTable from '../../components/table/risk-control/InviterTable';
import RiskControlActions from '../../components/table/risk-control/RiskControlActions';
import RiskControlFilters from '../../components/table/risk-control/RiskControlFilters';
import RiskControlIpSummary from '../../components/table/risk-control/RiskControlIpSummary';
import RiskControlStats from '../../components/table/risk-control/RiskControlStats';
import RiskControlTable from '../../components/table/risk-control/RiskControlTable';
import SharedIpFilters from '../../components/table/risk-control/SharedIpFilters';
import SharedIpTable from '../../components/table/risk-control/SharedIpTable';
import BatchStatusModal from '../../components/table/risk-control/modals/BatchStatusModal';
import BatchesModal from '../../components/table/risk-control/modals/BatchesModal';
import FilterBatchModal from '../../components/table/risk-control/modals/FilterBatchModal';
import GroupBatchModal from '../../components/table/risk-control/modals/GroupBatchModal';
import InviterInviteesModal from '../../components/table/risk-control/modals/InviterInviteesModal';
import IpHistoryModal from '../../components/table/risk-control/modals/IpHistoryModal';
import SharedIpUsersModal from '../../components/table/risk-control/modals/SharedIpUsersModal';

const USER_FORM_INIT_VALUES = {
  keyword: '',
  group: '',
  ip: '',
  status: 'all',
  lastIpRange: [],
};

const SHARED_IP_FORM_INIT_VALUES = {
  keyword: '',
  min_users: 2,
  ban_state: 'all',
  active_24h: false,
  sort_by: 'user_count',
  order: 'desc',
};

const INVITER_FORM_INIT_VALUES = {
  keyword: '',
  min_invites: 1,
  ban_state: 'all',
  sort_by: 'invitee_count',
  order: 'desc',
};

const EMPTY_BATCH_TARGET = {
  visible: false,
  mode: 'users',
  action: 'disable',
  userIds: [],
  ip: '',
  targetCount: 0,
};

const EMPTY_GROUP_BATCH = {
  visible: false,
  action: 'disable',
  target: null,
};

const RiskControl = () => {
  const riskData = useRiskControlData({ initialTab: 'shared_ips' });
  const isMobile = useIsMobile();
  const [activeTabKey, setActiveTabKey] = useState('shared_ips');
  const [formApi, setFormApi] = useState(null);
  const [batchTarget, setBatchTarget] = useState(EMPTY_BATCH_TARGET);
  const [ipHistoryTarget, setIpHistoryTarget] = useState(null);
  const [showIpHistory, setShowIpHistory] = useState(false);
  const [showFilterModal, setShowFilterModal] = useState(false);
  const [showBatchesModal, setShowBatchesModal] = useState(false);
  const [sharedIpBatch, setSharedIpBatch] = useState(EMPTY_GROUP_BATCH);
  const [sharedIpUsersTarget, setSharedIpUsersTarget] = useState(null);
  const [inviterBatch, setInviterBatch] = useState(EMPTY_GROUP_BATCH);
  const [inviteesTarget, setInviteesTarget] = useState(null);

  const openSelectedBatch = (action) => {
    if (riskData.selectedRowKeys.length === 0) {
      showError(riskData.t('请先选择用户'));
      return;
    }
    setBatchTarget({
      visible: true,
      mode: 'users',
      action,
      userIds: riskData.selectedRowKeys,
      ip: '',
      targetCount: riskData.selectedRowKeys.length,
    });
  };

  const openUserBatch = (record) => {
    const action = record.status === 1 ? 'disable' : 'enable';
    setBatchTarget({
      visible: true,
      mode: 'users',
      action,
      userIds: [record.id],
      ip: '',
      targetCount: 1,
    });
  };

  const openIpBatch = () => {
    if (!riskData.ipSummary?.ip) {
      return;
    }
    setBatchTarget({
      visible: true,
      mode: 'ip',
      action: 'disable',
      userIds: [],
      ip: riskData.ipSummary.ip,
      targetCount: Number(riskData.ipSummary.user_count) || 0,
    });
  };

  const openIpHistory = (record) => {
    setIpHistoryTarget(record);
    setShowIpHistory(true);
    riskData.loadIpHistory(record.id);
  };

  const openBatches = () => {
    setShowBatchesModal(true);
    riskData.fetchBatches(1, riskData.batchesPageSize);
  };

  const handleBatchConfirm = (reason) => {
    if (batchTarget.mode === 'ip') {
      return riskData.applyIpBatch('disable', batchTarget.ip, reason);
    }
    return riskData.applyUserBatch(
      batchTarget.action,
      batchTarget.userIds,
      reason,
    );
  };

  const handleTabChange = (key) => {
    setActiveTabKey(key);
    // 只在首次进入该 Tab 时请求；已有缓存时直接展示，刷新交给右上角按钮或筛选。
    riskData.ensureTabLoaded(key, { revalidate: false });
  };

  const handleRefresh = () => {
    riskData.refreshActiveTab(activeTabKey);
  };

  const openSharedIpBatch = (group, action) => {
    setSharedIpBatch({
      visible: true,
      action,
      target: group,
    });
  };

  const handleSharedIpBatchConfirm = (reason) => {
    if (!sharedIpBatch.target?.ip) {
      return Promise.reject(new Error(riskData.t('操作失败，请重试')));
    }
    return riskData.applyIpBatch(
      sharedIpBatch.action,
      sharedIpBatch.target.ip,
      reason,
    );
  };

  const openInviterBatch = (record, action) => {
    setInviterBatch({
      visible: true,
      action,
      target: record,
    });
  };

  const handleInviterBatchConfirm = (reason, includeInviter) => {
    if (!inviterBatch.target?.inviter_id) {
      return Promise.reject(new Error(riskData.t('操作失败，请重试')));
    }
    return riskData.applyInviterBatch(
      inviterBatch.target.inviter_id,
      inviterBatch.action,
      includeInviter,
      reason,
    );
  };

  const renderTabLabel = (key, label, count) => (
    <span className='flex items-center gap-2'>
      {riskData.t(label)}
      <Tag
        color={activeTabKey === key ? 'red' : 'grey'}
        shape='circle'
        size='small'
      >
        {count === null || count === undefined
          ? '-'
          : renderNumber(Number(count) || 0)}
      </Tag>
    </span>
  );

  return (
    <div className='mt-[60px] px-2 pb-6'>
      <div className='mb-4 flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between'>
        <div>
          <Typography.Title heading={4} className='!mb-1'>
            {riskData.t('风控管理')}
          </Typography.Title>
          <Typography.Text type='tertiary'>
            {riskData.t(
              '按用户、同 IP 分组和邀请关系集中查看风险记录，支持批量封禁与解封。',
            )}
          </Typography.Text>
        </div>
        <div className='flex w-full flex-col gap-2 sm:w-auto sm:flex-row'>
          <Button
            type='primary'
            theme='outline'
            icon={<IconHistory />}
            onClick={openBatches}
            className='w-full sm:w-auto'
          >
            {riskData.t('批次记录')}
          </Button>
          <Button
            type='tertiary'
            icon={<IconRefresh />}
            onClick={handleRefresh}
            loading={riskData.refreshing}
            className='w-full sm:w-auto'
          >
            {riskData.t('刷新')}
          </Button>
        </div>
      </div>

      <RiskControlStats
        overview={riskData.overview}
        loading={riskData.overviewLoading}
        t={riskData.t}
      />

      <Tabs
        activeKey={activeTabKey}
        type='card'
        collapsible
        onChange={handleTabChange}
        className='mb-3'
      >
        <TabPane
          itemKey='shared_ips'
          tab={renderTabLabel(
            'shared_ips',
            '同IP用户',
            riskData.overview?.shared_ip_groups,
          )}
        >
          <CardPro
            type='type1'
            searchArea={
              <SharedIpFilters
                formInitValues={riskData.sharedIpFormValues}
                resetValues={SHARED_IP_FORM_INIT_VALUES}
                onSearch={(values) =>
                  riskData.searchSharedIps(
                    values,
                    1,
                    riskData.sharedIpPageSize,
                  )
                }
                onReset={riskData.resetSharedIpFilters}
                loading={riskData.sharedIpLoading}
                t={riskData.t}
              />
            }
            paginationArea={createCardProPagination({
              currentPage: riskData.sharedIpPage,
              pageSize: riskData.sharedIpPageSize,
              total: riskData.sharedIpTotal,
              onPageChange: riskData.handleSharedIpPageChange,
              onPageSizeChange: riskData.handleSharedIpPageSizeChange,
              isMobile,
              t: riskData.t,
            })}
            t={riskData.t}
          >
            <SharedIpTable
              groups={riskData.sharedIps}
              loading={riskData.sharedIpLoading}
              onManageUsers={setSharedIpUsersTarget}
              onOpenBatch={openSharedIpBatch}
              t={riskData.t}
            />
          </CardPro>
        </TabPane>

        <TabPane
          itemKey='inviters'
          tab={renderTabLabel(
            'inviters',
            '邀请关系',
            riskData.overview?.inviter_count,
          )}
        >
          <CardPro
            type='type1'
            searchArea={
              <InviterFilters
                formInitValues={riskData.inviterFormValues}
                resetValues={INVITER_FORM_INIT_VALUES}
                onSearch={(values) =>
                  riskData.searchInviters(
                    values,
                    1,
                    riskData.inviterPageSize,
                  )
                }
                onReset={riskData.resetInviterFilters}
                loading={riskData.inviterLoading}
                t={riskData.t}
              />
            }
            paginationArea={createCardProPagination({
              currentPage: riskData.inviterPage,
              pageSize: riskData.inviterPageSize,
              total: riskData.inviterTotal,
              onPageChange: riskData.handleInviterPageChange,
              onPageSizeChange: riskData.handleInviterPageSizeChange,
              isMobile,
              t: riskData.t,
            })}
            t={riskData.t}
          >
            <InviterTable
              inviters={riskData.inviters}
              loading={riskData.inviterLoading}
              onViewInvitees={setInviteesTarget}
              onOpenBatch={openInviterBatch}
              t={riskData.t}
            />
          </CardPro>
        </TabPane>

        <TabPane
          itemKey='users'
          tab={renderTabLabel(
            'users',
            '用户筛选',
            riskData.overview?.tracked_users,
          )}
        >
          <CardPro
            type='type1'
            actionsArea={
              <RiskControlActions
                selectedCount={riskData.selectedRowKeys.length}
                onDisableSelected={() => openSelectedBatch('disable')}
                onEnableSelected={() => openSelectedBatch('enable')}
                onClearSelection={() => riskData.setSelectedRowKeys([])}
                onOpenFilterModal={() => setShowFilterModal(true)}
                t={riskData.t}
              />
            }
            searchArea={
              <RiskControlFilters
                formInitValues={riskData.userFormValues}
                resetValues={USER_FORM_INIT_VALUES}
                setFormApi={setFormApi}
                formApi={formApi}
                groupOptions={riskData.groupOptions}
                onSearch={riskData.searchUsers}
                onReset={riskData.resetFilters}
                loading={riskData.loading}
                t={riskData.t}
              />
            }
            paginationArea={createCardProPagination({
              currentPage: riskData.activePage,
              pageSize: riskData.pageSize,
              total: riskData.total,
              onPageChange: riskData.handlePageChange,
              onPageSizeChange: riskData.handlePageSizeChange,
              isMobile,
              t: riskData.t,
            })}
            t={riskData.t}
          >
            <RiskControlIpSummary
              ip={riskData.activeFilters.ip}
              summary={riskData.ipSummary}
              loading={riskData.ipSummaryLoading}
              onDisableAll={openIpBatch}
              t={riskData.t}
            />
            <RiskControlTable
              users={riskData.users}
              loading={riskData.loading}
              activePage={riskData.activePage}
              pageSize={riskData.pageSize}
              total={riskData.total}
              selectedRowKeys={riskData.selectedRowKeys}
              setSelectedRowKeys={riskData.setSelectedRowKeys}
              handlePageChange={riskData.handlePageChange}
              handlePageSizeChange={riskData.handlePageSizeChange}
              onOpenIpHistory={openIpHistory}
              onOpenUserAction={openUserBatch}
              t={riskData.t}
            />
          </CardPro>
        </TabPane>
      </Tabs>

      <BatchStatusModal
        visible={batchTarget.visible}
        mode={batchTarget.mode}
        action={batchTarget.action}
        ip={batchTarget.ip}
        targetCount={batchTarget.targetCount}
        onSubmit={handleBatchConfirm}
        onCancel={() => setBatchTarget(EMPTY_BATCH_TARGET)}
        t={riskData.t}
      />

      <FilterBatchModal
        visible={showFilterModal}
        onCancel={() => setShowFilterModal(false)}
        onPreview={riskData.previewFilter}
        onApply={riskData.applyFilterBatch}
        t={riskData.t}
      />

      <IpHistoryModal
        visible={showIpHistory}
        user={ipHistoryTarget}
        items={riskData.ipHistory}
        loading={riskData.ipHistoryLoading}
        onCancel={() => setShowIpHistory(false)}
        t={riskData.t}
      />

      <BatchesModal
        visible={showBatchesModal}
        onCancel={() => setShowBatchesModal(false)}
        batches={riskData.batches}
        loading={riskData.batchesLoading}
        total={riskData.batchesTotal}
        page={riskData.batchesPage}
        pageSize={riskData.batchesPageSize}
        onPageChange={(page) =>
          riskData.fetchBatches(page, riskData.batchesPageSize)
        }
        onRevoke={riskData.revokeBatch}
        t={riskData.t}
      />

      <GroupBatchModal
        visible={sharedIpBatch.visible}
        mode='ip'
        action={sharedIpBatch.action}
        target={sharedIpBatch.target}
        onSubmit={handleSharedIpBatchConfirm}
        onCancel={() => setSharedIpBatch(EMPTY_GROUP_BATCH)}
        t={riskData.t}
      />

      <GroupBatchModal
        visible={inviterBatch.visible}
        mode='inviter'
        action={inviterBatch.action}
        target={inviterBatch.target}
        onSubmit={handleInviterBatchConfirm}
        onCancel={() => setInviterBatch(EMPTY_GROUP_BATCH)}
        t={riskData.t}
      />

      <SharedIpUsersModal
        visible={Boolean(sharedIpUsersTarget)}
        group={sharedIpUsersTarget}
        onCancel={() => setSharedIpUsersTarget(null)}
        onApplySelectedBatch={riskData.applyUserBatch}
        t={riskData.t}
      />

      <InviterInviteesModal
        visible={Boolean(inviteesTarget)}
        inviter={inviteesTarget}
        onCancel={() => setInviteesTarget(null)}
        onApplySelectedBatch={riskData.applyUserBatch}
        t={riskData.t}
      />
    </div>
  );
};

export default RiskControl;
