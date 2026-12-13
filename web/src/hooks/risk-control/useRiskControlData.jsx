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

import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { API, showError, showSuccess, showWarning } from '../../helpers';
import { ITEMS_PER_PAGE } from '../../constants';

const EMPTY_FILTERS = {
  keyword: '',
  group: '',
  ip: '',
  status: undefined,
  last_ip_from: undefined,
  last_ip_to: undefined,
};

const EMPTY_SHARED_IP_FILTERS = {
  ip: '',
  keyword: '',
  min_users: 2,
  ban_state: 'all',
  active_24h: false,
  sort_by: 'user_count',
  order: 'desc',
};

const EMPTY_INVITER_FILTERS = {
  keyword: '',
  min_invites: 1,
  ban_state: 'all',
  sort_by: 'invitee_count',
  order: 'desc',
};

const normalizeFilters = (filters = {}) => {
  let lastIpFrom;
  let lastIpTo;
  const range = Array.isArray(filters.lastIpRange)
    ? filters.lastIpRange
    : [];

  if (range[0]) {
    const start = new Date(range[0]);
    if (!Number.isNaN(start.getTime())) {
      lastIpFrom = Math.floor(start.getTime() / 1000);
    }
  }
  if (range[1]) {
    const end = new Date(range[1]);
    if (!Number.isNaN(end.getTime())) {
      end.setHours(23, 59, 59, 999);
      lastIpTo = Math.floor(end.getTime() / 1000);
    }
  }

  let status = filters.status;
  if (status === 'all' || status === '' || status === null) {
    status = undefined;
  } else if (status !== undefined) {
    status = Number(status);
  }

  return {
    keyword: String(filters.keyword || '').trim(),
    group: filters.group || '',
    ip: String(filters.ip || '').trim(),
    status,
    last_ip_from: lastIpFrom,
    last_ip_to: lastIpTo,
  };
};

const normalizeSharedIpFilters = (filters = {}) => {
  const minUsers = Number(filters.min_users);
  return {
    ip: String(filters.ip || '').trim(),
    keyword: String(filters.keyword || '').trim(),
    min_users: Number.isFinite(minUsers) && minUsers > 0 ? Math.floor(minUsers) : 0,
    ban_state: filters.ban_state || 'all',
    active_24h: Boolean(filters.active_24h),
    sort_by: filters.sort_by || 'user_count',
    order: filters.order === 'asc' ? 'asc' : 'desc',
  };
};

const normalizeInviterFilters = (filters = {}) => {
  const minInvites = Number(filters.min_invites);
  return {
    keyword: String(filters.keyword || '').trim(),
    min_invites:
      Number.isFinite(minInvites) && minInvites > 0 ? Math.floor(minInvites) : 0,
    ban_state: filters.ban_state || 'all',
    sort_by: filters.sort_by || 'invitee_count',
    order: filters.order === 'asc' ? 'asc' : 'desc',
  };
};

const buildUserParams = (filters, page, pageSize) => {
  const params = {
    p: page,
    page_size: pageSize,
  };
  if (filters.keyword) params.keyword = filters.keyword;
  if (filters.group) params.group = filters.group;
  if (filters.ip) params.ip = filters.ip;
  if (filters.status !== undefined) params.status = filters.status;
  if (filters.last_ip_from) params.last_ip_from = filters.last_ip_from;
  if (filters.last_ip_to) params.last_ip_to = filters.last_ip_to;
  return params;
};

const buildSharedIpParams = (filters, page, pageSize) => {
  const params = {
    p: page,
    page_size: pageSize,
    sort_by: filters.sort_by,
    order: filters.order,
  };
  if (filters.ip) params.ip = filters.ip;
  if (filters.keyword) params.keyword = filters.keyword;
  if (filters.min_users > 0) params.min_users = filters.min_users;
  if (filters.ban_state !== 'all') params.ban_state = filters.ban_state;
  if (filters.active_24h) params.active_24h = true;
  return params;
};

const buildInviterParams = (filters, page, pageSize) => {
  const params = {
    p: page,
    page_size: pageSize,
    sort_by: filters.sort_by,
    order: filters.order,
  };
  if (filters.keyword) params.keyword = filters.keyword;
  if (filters.min_invites > 0) params.min_invites = filters.min_invites;
  if (filters.ban_state !== 'all') params.ban_state = filters.ban_state;
  return params;
};

export const useRiskControlData = () => {
  const { t } = useTranslation();
  const [users, setUsers] = useState([]);
  const [loading, setLoading] = useState(true);
  const [activePage, setActivePage] = useState(1);
  const [pageSize, setPageSize] = useState(ITEMS_PER_PAGE);
  const [total, setTotal] = useState(0);
  const [usersLoaded, setUsersLoaded] = useState(false);
  const [groupOptions, setGroupOptions] = useState([]);
  const [activeFilters, setActiveFilters] = useState(EMPTY_FILTERS);
  const [selectedRowKeys, setSelectedRowKeys] = useState([]);
  const [ipSummary, setIpSummary] = useState(null);
  const [ipSummaryLoading, setIpSummaryLoading] = useState(false);
  const [ipHistory, setIpHistory] = useState([]);
  const [ipHistoryLoading, setIpHistoryLoading] = useState(false);
  const [batches, setBatches] = useState([]);
  const [batchesLoading, setBatchesLoading] = useState(false);
  const [batchesTotal, setBatchesTotal] = useState(0);
  const [batchesPage, setBatchesPage] = useState(1);
  const [batchesPageSize, setBatchesPageSize] = useState(10);

  const [overview, setOverview] = useState(null);
  const [overviewLoading, setOverviewLoading] = useState(true);

  const [sharedIps, setSharedIps] = useState([]);
  const [sharedIpLoading, setSharedIpLoading] = useState(false);
  const [sharedIpPage, setSharedIpPage] = useState(1);
  const [sharedIpPageSize, setSharedIpPageSize] = useState(ITEMS_PER_PAGE);
  const [sharedIpTotal, setSharedIpTotal] = useState(0);
  const [sharedIpFilters, setSharedIpFilters] = useState(
    EMPTY_SHARED_IP_FILTERS,
  );
  const [sharedIpLoaded, setSharedIpLoaded] = useState(false);

  const [inviters, setInviters] = useState([]);
  const [inviterLoading, setInviterLoading] = useState(false);
  const [inviterPage, setInviterPage] = useState(1);
  const [inviterPageSize, setInviterPageSize] = useState(ITEMS_PER_PAGE);
  const [inviterTotal, setInviterTotal] = useState(0);
  const [inviterFilters, setInviterFilters] = useState(EMPTY_INVITER_FILTERS);
  const [inviterLoaded, setInviterLoaded] = useState(false);

  const fetchOverview = async () => {
    setOverviewLoading(true);
    try {
      const res = await API.get('/api/risk/overview', {
        skipErrorHandler: true,
      });
      const { success, message, data } = res.data || {};
      if (!success) {
        showError(message || t('加载风控统计失败'));
        setOverview(null);
        return;
      }
      setOverview(data || null);
    } catch (error) {
      setOverview(null);
      showError(
        error?.response?.data?.message ||
          error?.message ||
          t('加载风控统计失败'),
      );
    } finally {
      setOverviewLoading(false);
    }
  };

  const fetchUsers = async (
    page = activePage,
    size = pageSize,
    filters = activeFilters,
  ) => {
    setLoading(true);
    try {
      const res = await API.get('/api/risk/users', {
        params: buildUserParams(filters, page, size),
        skipErrorHandler: true,
      });
      const { success, message, data } = res.data || {};
      if (!success) {
        showError(message || t('加载风控用户失败'));
        return;
      }
      setUsers(
        (data?.items || []).map((item) => ({
          ...item,
          key: item.id,
        })),
      );
      setTotal(Number(data?.total) || 0);
      setActivePage(Number(data?.page) || page);
      setUsersLoaded(true);
    } catch (error) {
      showError(
        error?.response?.data?.message ||
          error?.message ||
          t('加载风控用户失败'),
      );
    } finally {
      setLoading(false);
    }
  };

  const searchUsers = async (rawFilters, page = 1, size = pageSize) => {
    const filters = normalizeFilters(rawFilters);
    setSelectedRowKeys([]);
    setActiveFilters(filters);
    await fetchUsers(page, size, filters);
  };

  const resetFilters = async () => {
    setSelectedRowKeys([]);
    setActiveFilters(EMPTY_FILTERS);
    await fetchUsers(1, pageSize, EMPTY_FILTERS);
  };

  const refresh = async (page = activePage) => {
    await fetchUsers(page, pageSize, activeFilters);
  };

  const handlePageChange = async (page) => {
    await fetchUsers(page, pageSize, activeFilters);
  };

  const handlePageSizeChange = async (size) => {
    setPageSize(size);
    await fetchUsers(1, size, activeFilters);
  };

  const fetchSharedIps = async (
    page = sharedIpPage,
    size = sharedIpPageSize,
    filters = sharedIpFilters,
  ) => {
    setSharedIpLoading(true);
    try {
      const res = await API.get('/api/risk/shared-ips', {
        params: buildSharedIpParams(filters, page, size),
        skipErrorHandler: true,
      });
      const { success, message, data } = res.data || {};
      if (!success) {
        showError(message || t('加载同IP分组失败'));
        return;
      }
      setSharedIps(
        (data?.items || []).map((item) => ({
          ...item,
          key: item.ip,
          users: Array.isArray(item.users) ? item.users : [],
        })),
      );
      setSharedIpTotal(Number(data?.total) || 0);
      setSharedIpPage(Number(data?.page) || page);
      setSharedIpLoaded(true);
    } catch (error) {
      showError(
        error?.response?.data?.message ||
          error?.message ||
          t('加载同IP分组失败'),
      );
    } finally {
      setSharedIpLoading(false);
    }
  };

  const searchSharedIps = async (
    rawFilters,
    page = 1,
    size = sharedIpPageSize,
  ) => {
    const filters = normalizeSharedIpFilters(rawFilters);
    setSharedIpFilters(filters);
    await fetchSharedIps(page, size, filters);
  };

  const resetSharedIpFilters = async () => {
    setSharedIpFilters(EMPTY_SHARED_IP_FILTERS);
    await fetchSharedIps(1, sharedIpPageSize, EMPTY_SHARED_IP_FILTERS);
  };

  const handleSharedIpPageChange = async (page) => {
    await fetchSharedIps(page, sharedIpPageSize, sharedIpFilters);
  };

  const handleSharedIpPageSizeChange = async (size) => {
    setSharedIpPageSize(size);
    await fetchSharedIps(1, size, sharedIpFilters);
  };

  const fetchInviters = async (
    page = inviterPage,
    size = inviterPageSize,
    filters = inviterFilters,
  ) => {
    setInviterLoading(true);
    try {
      const res = await API.get('/api/risk/inviters', {
        params: buildInviterParams(filters, page, size),
        skipErrorHandler: true,
      });
      const { success, message, data } = res.data || {};
      if (!success) {
        showError(message || t('加载邀请关系失败'));
        return;
      }
      setInviters(
        (data?.items || []).map((item) => ({
          ...item,
          key: item.inviter_id,
        })),
      );
      setInviterTotal(Number(data?.total) || 0);
      setInviterPage(Number(data?.page) || page);
      setInviterLoaded(true);
    } catch (error) {
      showError(
        error?.response?.data?.message ||
          error?.message ||
          t('加载邀请关系失败'),
      );
    } finally {
      setInviterLoading(false);
    }
  };

  const searchInviters = async (
    rawFilters,
    page = 1,
    size = inviterPageSize,
  ) => {
    const filters = normalizeInviterFilters(rawFilters);
    setInviterFilters(filters);
    await fetchInviters(page, size, filters);
  };

  const resetInviterFilters = async () => {
    setInviterFilters(EMPTY_INVITER_FILTERS);
    await fetchInviters(1, inviterPageSize, EMPTY_INVITER_FILTERS);
  };

  const handleInviterPageChange = async (page) => {
    await fetchInviters(page, inviterPageSize, inviterFilters);
  };

  const handleInviterPageSizeChange = async (size) => {
    setInviterPageSize(size);
    await fetchInviters(1, size, inviterFilters);
  };

  const loadIpHistory = async (userId) => {
    if (!userId) return;
    setIpHistory([]);
    setIpHistoryLoading(true);
    try {
      const res = await API.get(`/api/risk/users/${userId}/ips`, {
        skipErrorHandler: true,
      });
      const { success, message, data } = res.data || {};
      if (!success) {
        showError(message || t('加载IP历史失败'));
        return;
      }
      setIpHistory(
        (data?.items || []).map((item) => ({
          ...item,
          key: `${item.ip}-${item.first_seen_at || ''}`,
        })),
      );
    } catch (error) {
      showError(
        error?.response?.data?.message ||
          error?.message ||
          t('加载IP历史失败'),
      );
    } finally {
      setIpHistoryLoading(false);
    }
  };

  const refreshAfterBatch = async () => {
    const tasks = [fetchOverview()];
    if (usersLoaded) {
      tasks.push(fetchUsers(activePage, pageSize, activeFilters));
    }
    if (sharedIpLoaded) {
      tasks.push(fetchSharedIps(sharedIpPage, sharedIpPageSize, sharedIpFilters));
    }
    if (inviterLoaded) {
      tasks.push(fetchInviters(inviterPage, inviterPageSize, inviterFilters));
    }
    await Promise.all(tasks);
  };

  const applyUserBatch = async (action, userIds, reason) => {
    try {
      const res = await API.post(
        '/api/risk/users/batch-status',
        {
          action,
          user_ids: userIds,
          reason,
        },
        { skipErrorHandler: true },
      );
      const { success, message, data } = res.data || {};
      if (!success) {
        throw new Error(message || t('操作失败，请重试'));
      }
      setSelectedRowKeys([]);
      await refreshAfterBatch();
      showSuccess(
        t('已影响 {{affected}} 个用户，跳过 {{skipped}} 个', {
          affected: data?.affected || 0,
          skipped: data?.skipped || 0,
        }),
      );
      return data;
    } catch (error) {
      throw new Error(
        error?.response?.data?.message ||
          error?.message ||
          t('操作失败，请重试'),
      );
    }
  };

  const applyIpBatch = async (action, ip, reason) => {
    try {
      const res = await API.post(
        '/api/risk/ip/batch-status',
        {
          action,
          ip,
          reason,
        },
        { skipErrorHandler: true },
      );
      const { success, message, data } = res.data || {};
      if (!success) {
        throw new Error(message || t('操作失败，请重试'));
      }
      setSelectedRowKeys([]);
      await refreshAfterBatch();
      showSuccess(
        t('已影响 {{affected}} 个用户，跳过 {{skipped}} 个', {
          affected: data?.affected || 0,
          skipped: data?.skipped || 0,
        }),
      );
      return data;
    } catch (error) {
      throw new Error(
        error?.response?.data?.message ||
          error?.message ||
          t('操作失败，请重试'),
      );
    }
  };

  const applyInviterBatch = async (
    inviterId,
    action,
    includeInviter,
    reason,
  ) => {
    try {
      const res = await API.post(
        `/api/risk/inviters/${inviterId}/batch-status`,
        {
          action,
          include_inviter: Boolean(includeInviter),
          reason,
        },
        { skipErrorHandler: true },
      );
      const { success, message, data } = res.data || {};
      if (!success) {
        throw new Error(message || t('操作失败，请重试'));
      }
      await refreshAfterBatch();
      showSuccess(
        t('已影响 {{affected}} 个用户，跳过 {{skipped}} 个', {
          affected: data?.affected || 0,
          skipped: data?.skipped || 0,
        }),
      );
      return data;
    } catch (error) {
      throw new Error(
        error?.response?.data?.message ||
          error?.message ||
          t('操作失败，请重试'),
      );
    }
  };

  const previewFilter = async (payload) => {
    try {
      const res = await API.post('/api/risk/preview', payload, {
        skipErrorHandler: true,
      });
      const { success, message, data } = res.data || {};
      if (!success) {
        throw new Error(message || t('操作失败，请重试'));
      }
      return data;
    } catch (error) {
      throw new Error(
        error?.response?.data?.message ||
          error?.message ||
          t('操作失败，请重试'),
      );
    }
  };

  const applyFilterBatch = async (payload, preview, reason) => {
    try {
      const res = await API.post(
        '/api/risk/filter-batch-status',
        {
          ...payload,
          boundary_id: preview?.boundary_id,
          expected_count: preview?.matched_count,
          reason,
        },
        { skipErrorHandler: true },
      );
      const { success, message, data } = res.data || {};
      if (!success) {
        throw new Error(message || t('操作失败，请重试'));
      }
      setSelectedRowKeys([]);
      await refreshAfterBatch();
      showSuccess(
        t('已影响 {{affected}} 个用户，跳过 {{skipped}} 个', {
          affected: data?.affected || 0,
          skipped: data?.skipped || 0,
        }),
      );
      return data;
    } catch (error) {
      if (error?.response?.status === 409) {
        const newCount = error?.response?.data?.data?.new_count;
        showWarning(
          t('匹配用户人数已变化（当前 {{count}}），已重新预览', {
            count: newCount ?? '?',
          }),
        );
        return { conflict: true, newCount };
      }
      throw new Error(
        error?.response?.data?.message ||
          error?.message ||
          t('操作失败，请重试'),
      );
    }
  };

  const fetchBatches = async (page = batchesPage, size = batchesPageSize) => {
    setBatchesLoading(true);
    try {
      const res = await API.get('/api/risk/batches', {
        params: { p: page, page_size: size },
        skipErrorHandler: true,
      });
      const { success, message, data } = res.data || {};
      if (!success) {
        showError(message || t('加载批次记录失败'));
        return;
      }
      setBatches(
        (data?.items || []).map((item) => ({
          ...item,
          key: item.id,
        })),
      );
      setBatchesTotal(Number(data?.total) || 0);
      setBatchesPage(Number(data?.page) || page);
    } catch (error) {
      showError(
        error?.response?.data?.message ||
          error?.message ||
          t('加载批次记录失败'),
      );
    } finally {
      setBatchesLoading(false);
    }
  };

  const revokeBatch = async (batchId) => {
    try {
      const res = await API.post(
        `/api/risk/batches/${batchId}/revoke`,
        {},
        { skipErrorHandler: true },
      );
      const { success, message, data } = res.data || {};
      if (!success) {
        throw new Error(message || t('操作失败，请重试'));
      }
      showSuccess(t('批次已撤销'));
      await fetchBatches(batchesPage, batchesPageSize);
      await refreshAfterBatch();
      return data;
    } catch (error) {
      showError(
        error?.response?.data?.message ||
          error?.message ||
          t('操作失败，请重试'),
      );
      return null;
    }
  };

  useEffect(() => {
    fetchOverview();
    fetchSharedIps(1, ITEMS_PER_PAGE, EMPTY_SHARED_IP_FILTERS);
    const loadGroups = async () => {
      try {
        const res = await API.get('/api/group/', { skipErrorHandler: true });
        if (res.data?.success && Array.isArray(res.data.data)) {
          setGroupOptions(
            res.data.data.map((group) => ({
              label: group,
              value: group,
            })),
          );
        }
      } catch (error) {
        // 分组筛选是可选功能，加载失败时保留空选项。
      }
    };
    loadGroups();
  }, []);

  useEffect(() => {
    let cancelled = false;
    const ip = activeFilters.ip;
    if (!ip) {
      setIpSummary(null);
      setIpSummaryLoading(false);
      return undefined;
    }

    const loadSummary = async () => {
      setIpSummaryLoading(true);
      try {
        const res = await API.get('/api/risk/ip/summary', {
          params: { ip },
          skipErrorHandler: true,
        });
        const { success, message, data } = res.data || {};
        if (!success) {
          showError(message || t('加载IP汇总失败'));
          if (!cancelled) setIpSummary(null);
          return;
        }
        if (!cancelled) setIpSummary(data || null);
      } catch (error) {
        if (!cancelled) {
          showError(
            error?.response?.data?.message ||
              error?.message ||
              t('加载IP汇总失败'),
          );
          setIpSummary(null);
        }
      } finally {
        if (!cancelled) setIpSummaryLoading(false);
      }
    };
    loadSummary();
    return () => {
      cancelled = true;
    };
  }, [activeFilters.ip]);

  return {
    users,
    loading,
    activePage,
    pageSize,
    total,
    usersLoaded,
    groupOptions,
    activeFilters,
    selectedRowKeys,
    ipSummary,
    ipSummaryLoading,
    ipHistory,
    ipHistoryLoading,
    batches,
    batchesLoading,
    batchesTotal,
    batchesPage,
    batchesPageSize,
    overview,
    overviewLoading,
    sharedIps,
    sharedIpLoading,
    sharedIpPage,
    sharedIpPageSize,
    sharedIpTotal,
    sharedIpFilters,
    sharedIpLoaded,
    inviters,
    inviterLoading,
    inviterPage,
    inviterPageSize,
    inviterTotal,
    inviterFilters,
    inviterLoaded,
    setSelectedRowKeys,
    setBatchesPageSize,
    searchUsers,
    resetFilters,
    refresh,
    handlePageChange,
    handlePageSizeChange,
    fetchUsers,
    fetchOverview,
    fetchSharedIps,
    searchSharedIps,
    resetSharedIpFilters,
    handleSharedIpPageChange,
    handleSharedIpPageSizeChange,
    fetchInviters,
    searchInviters,
    resetInviterFilters,
    handleInviterPageChange,
    handleInviterPageSizeChange,
    loadIpHistory,
    applyUserBatch,
    applyIpBatch,
    applyInviterBatch,
    refreshAfterBatch,
    previewFilter,
    applyFilterBatch,
    fetchBatches,
    revokeBatch,
    t,
  };
};
