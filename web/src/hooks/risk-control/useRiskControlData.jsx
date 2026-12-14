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

import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  API,
  getUserIdFromLocalStorage,
  showError,
  showSuccess,
  showWarning,
} from '../../helpers';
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

// 页面级快照保留最近一次结果，组件卸载后仍然存在，重新进入页面可以秒开。
const SNAPSHOT_TTL_MS = 30 * 1000;
const GROUP_OPTIONS_TTL_MS = 5 * 60 * 1000;

const createEmptySnapshot = () => ({
  owner: null,
  overview: null,
  groupOptions: null,
  sharedIps: null,
  inviters: null,
  users: null,
});

let riskControlSnapshot = createEmptySnapshot();

// The module-level snapshot survives unmount, so it is scoped to the signed-in
// user: a different account must never render the previous account's rows while
// its own request is still in flight.
const ensureSnapshotOwner = () => {
  const owner = String(getUserIdFromLocalStorage() || '');
  if (riskControlSnapshot.owner !== owner) {
    riskControlSnapshot = { ...createEmptySnapshot(), owner };
  }
  return owner;
};

// 同一 key 的请求只保留一个 Promise，避免快速切 Tab / 连点筛选造成并发重复请求。
// 每条记录带上发起时的快照版本：批量操作失效快照后，强制刷新不会复用操作前的旧请求。
const inFlightRequests = new Map();

// 每个资源维护单调递增的请求序号，只有最新序号对应的响应可以写回状态与快照。
const latestTabRequestSeq = {
  sharedIps: 0,
  inviters: 0,
  users: 0,
};
let latestOverviewRequestSeq = 0;
let latestGroupOptionsRequestSeq = 0;

// 批量操作会整体失效快照；此前发起的请求即使晚到，也不能把操作前的数据写回。
let snapshotEpoch = 0;

const isFresh = (record, ttl = SNAPSHOT_TTL_MS) =>
  Boolean(record) && Date.now() - record.fetchedAt < ttl;

const requestRiskApi = (cacheKey, url, config = {}, force = false) => {
  const existing = inFlightRequests.get(cacheKey);
  // 普通请求直接复用同 key 在途请求；强制刷新只复用同一快照版本的在途请求。
  if (existing && (!force || existing.epoch === snapshotEpoch)) {
    return existing.promise;
  }

  const entry = { epoch: snapshotEpoch, promise: null };
  entry.promise = API.get(url, {
    ...config,
    // 强制刷新必须跳过全局 GET 去重，否则会复用在途的旧请求。
    ...(force ? { disableDuplicate: true } : {}),
    skipErrorHandler: true,
  }).finally(() => {
    // 只有当前登记的仍是本次请求时才清理，避免误删同 key 的新请求。
    if (inFlightRequests.get(cacheKey) === entry) {
      inFlightRequests.delete(cacheKey);
    }
  });
  inFlightRequests.set(cacheKey, entry);
  return entry.promise;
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

const toUserFormValues = (filters) => {
  const range = [];
  if (filters.last_ip_from) {
    range[0] = new Date(filters.last_ip_from * 1000);
  }
  if (filters.last_ip_to) {
    range[1] = new Date(filters.last_ip_to * 1000);
  }
  return {
    keyword: filters.keyword || '',
    group: filters.group || '',
    ip: filters.ip || '',
    status: filters.status === undefined ? 'all' : filters.status,
    lastIpRange: range,
  };
};

const toSharedIpFormValues = (filters) => ({
  keyword: filters.keyword || '',
  min_users: filters.min_users > 0 ? filters.min_users : undefined,
  ban_state: filters.ban_state || 'all',
  active_24h: Boolean(filters.active_24h),
  sort_by: filters.sort_by || 'user_count',
  order: filters.order === 'asc' ? 'asc' : 'desc',
});

const toInviterFormValues = (filters) => ({
  keyword: filters.keyword || '',
  min_invites: filters.min_invites > 0 ? filters.min_invites : undefined,
  ban_state: filters.ban_state || 'all',
  sort_by: filters.sort_by || 'invitee_count',
  order: filters.order === 'asc' ? 'asc' : 'desc',
});

const invalidateRiskControlSnapshot = () => {
  snapshotEpoch += 1;
  // Keep the group list (it changes rarely) but re-validate the owner so a
  // batch action performed after an account switch cannot leak cached rows.
  const owner = String(getUserIdFromLocalStorage() || '');
  riskControlSnapshot = {
    ...createEmptySnapshot(),
    owner,
    groupOptions:
      riskControlSnapshot.owner === owner
        ? riskControlSnapshot.groupOptions
        : null,
  };
};

export const useRiskControlData = ({ initialTab = 'shared_ips' } = {}) => {
  const { t } = useTranslation();

  // 首次渲染确定快照归属；后续渲染沿用同一份初值，避免误用其他账号的缓存。
  const [initialSnapshot] = useState(() => {
    ensureSnapshotOwner();
    return riskControlSnapshot;
  });

  const snapshotUsers = initialSnapshot.users;
  const snapshotSharedIps = initialSnapshot.sharedIps;
  const snapshotInviters = initialSnapshot.inviters;
  const snapshotOverview = initialSnapshot.overview;
  const snapshotGroupOptions = initialSnapshot.groupOptions;

  const [users, setUsers] = useState(() => snapshotUsers?.rows || []);
  const [loading, setLoading] = useState(
    () => initialTab === 'users' && !snapshotUsers,
  );
  const [usersRefreshing, setUsersRefreshing] = useState(false);
  const [activePage, setActivePage] = useState(snapshotUsers?.page || 1);
  const [pageSize, setPageSize] = useState(
    snapshotUsers?.pageSize || ITEMS_PER_PAGE,
  );
  const [total, setTotal] = useState(snapshotUsers?.total || 0);
  const [usersLoaded, setUsersLoaded] = useState(Boolean(snapshotUsers));
  const [groupOptions, setGroupOptions] = useState(
    () => snapshotGroupOptions?.options || [],
  );
  const [activeFilters, setActiveFilters] = useState(
    snapshotUsers?.filters || EMPTY_FILTERS,
  );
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

  const [overview, setOverview] = useState(
    () => snapshotOverview?.data || null,
  );
  const [overviewLoaded, setOverviewLoaded] = useState(
    Boolean(snapshotOverview),
  );
  const [overviewLoading, setOverviewLoading] = useState(
    () => !snapshotOverview,
  );
  const [overviewRefreshing, setOverviewRefreshing] = useState(false);
  const [manualRefreshing, setManualRefreshing] = useState(false);

  const [sharedIps, setSharedIps] = useState(
    () => snapshotSharedIps?.rows || [],
  );
  const [sharedIpLoading, setSharedIpLoading] = useState(
    () => initialTab === 'shared_ips' && !snapshotSharedIps,
  );
  const [sharedIpRefreshing, setSharedIpRefreshing] = useState(false);
  const [sharedIpPage, setSharedIpPage] = useState(
    snapshotSharedIps?.page || 1,
  );
  const [sharedIpPageSize, setSharedIpPageSize] = useState(
    snapshotSharedIps?.pageSize || ITEMS_PER_PAGE,
  );
  const [sharedIpTotal, setSharedIpTotal] = useState(
    snapshotSharedIps?.total || 0,
  );
  const [sharedIpFilters, setSharedIpFilters] = useState(
    snapshotSharedIps?.filters || EMPTY_SHARED_IP_FILTERS,
  );
  const [sharedIpLoaded, setSharedIpLoaded] = useState(
    Boolean(snapshotSharedIps),
  );

  const [inviters, setInviters] = useState(
    () => snapshotInviters?.rows || [],
  );
  const [inviterLoading, setInviterLoading] = useState(
    () => initialTab === 'inviters' && !snapshotInviters,
  );
  const [inviterRefreshing, setInviterRefreshing] = useState(false);
  const [inviterPage, setInviterPage] = useState(
    snapshotInviters?.page || 1,
  );
  const [inviterPageSize, setInviterPageSize] = useState(
    snapshotInviters?.pageSize || ITEMS_PER_PAGE,
  );
  const [inviterTotal, setInviterTotal] = useState(
    snapshotInviters?.total || 0,
  );
  const [inviterFilters, setInviterFilters] = useState(
    snapshotInviters?.filters || EMPTY_INVITER_FILTERS,
  );
  const [inviterLoaded, setInviterLoaded] = useState(
    Boolean(snapshotInviters),
  );

  const mountedRef = useRef(true);
  const pendingRequests = useRef({
    overview: 0,
    users: 0,
    sharedIps: 0,
    inviters: 0,
  });

  const beginRequest = (resource, hasData) => {
    pendingRequests.current[resource] += 1;
    if (!mountedRef.current) {
      return;
    }
    if (hasData) {
      if (resource === 'overview') setOverviewRefreshing(true);
      if (resource === 'users') setUsersRefreshing(true);
      if (resource === 'sharedIps') setSharedIpRefreshing(true);
      if (resource === 'inviters') setInviterRefreshing(true);
      return;
    }
    if (resource === 'overview') setOverviewLoading(true);
    if (resource === 'users') setLoading(true);
    if (resource === 'sharedIps') setSharedIpLoading(true);
    if (resource === 'inviters') setInviterLoading(true);
  };

  const endRequest = (resource) => {
    pendingRequests.current[resource] = Math.max(
      0,
      pendingRequests.current[resource] - 1,
    );
    if (pendingRequests.current[resource] > 0 || !mountedRef.current) {
      return;
    }
    if (resource === 'overview') {
      setOverviewLoading(false);
      setOverviewRefreshing(false);
    }
    if (resource === 'users') {
      setLoading(false);
      setUsersRefreshing(false);
    }
    if (resource === 'sharedIps') {
      setSharedIpLoading(false);
      setSharedIpRefreshing(false);
    }
    if (resource === 'inviters') {
      setInviterLoading(false);
      setInviterRefreshing(false);
    }
  };

  const loadOverview = async (options = {}) => {
    const force = Boolean(options?.force);
    const epoch = snapshotEpoch;
    const seq = ++latestOverviewRequestSeq;
    const cached = riskControlSnapshot.overview;
    if (!force && isFresh(cached)) {
      return cached;
    }

    beginRequest('overview', overviewLoaded);
    try {
      const res = await requestRiskApi(
        'overview',
        '/api/risk/overview',
        {},
        force,
      );
      if (seq !== latestOverviewRequestSeq || epoch !== snapshotEpoch) {
        return null;
      }
      const { success, message, data } = res.data || {};
      if (!success) {
        showError(message || t('加载风控统计失败'));
        return null;
      }
      const record = { data: data || null, fetchedAt: Date.now() };
      riskControlSnapshot.overview = record;
      if (mountedRef.current) {
        setOverview(record.data);
        setOverviewLoaded(true);
      }
      return record;
    } catch (error) {
      if (seq === latestOverviewRequestSeq) {
        showError(
          error?.response?.data?.message ||
            error?.message ||
            t('加载风控统计失败'),
        );
      }
      return null;
    } finally {
      endRequest('overview');
    }
  };

  const loadUsers = async (
    page = activePage,
    size = pageSize,
    filters = activeFilters,
    options = {},
  ) => {
    const force = Boolean(options?.force);
    const params = buildUserParams(filters, page, size);
    const key = JSON.stringify(params);
    const epoch = snapshotEpoch;
    const seq = ++latestTabRequestSeq.users;
    const cached = riskControlSnapshot.users;
    if (!force && cached?.key === key && isFresh(cached)) {
      return cached;
    }

    beginRequest('users', usersLoaded);
    try {
      const res = await requestRiskApi(
        `users:${key}`,
        '/api/risk/users',
        { params },
        force,
      );
      if (seq !== latestTabRequestSeq.users || epoch !== snapshotEpoch) {
        return null;
      }
      const { success, message, data } = res.data || {};
      if (!success) {
        showError(message || t('加载风控用户失败'));
        return null;
      }
      const rows = (data?.items || []).map((item) => ({
        ...item,
        key: item.id,
      }));
      const record = {
        key,
        rows,
        total: Number(data?.total) || 0,
        page: Number(data?.page) || page,
        pageSize: size,
        filters,
        fetchedAt: Date.now(),
      };
      riskControlSnapshot.users = record;
      if (mountedRef.current) {
        setUsers(record.rows);
        setTotal(record.total);
        setActivePage(record.page);
        setPageSize(record.pageSize);
        setActiveFilters(record.filters);
        setUsersLoaded(true);
      }
      return record;
    } catch (error) {
      if (seq === latestTabRequestSeq.users) {
        showError(
          error?.response?.data?.message ||
            error?.message ||
            t('加载风控用户失败'),
        );
      }
      return null;
    } finally {
      endRequest('users');
    }
  };

  const searchUsers = async (rawFilters, page = 1, size = pageSize) => {
    const filters = normalizeFilters(rawFilters);
    setSelectedRowKeys([]);
    setActiveFilters(filters);
    await loadUsers(page, size, filters, { force: true });
  };

  const resetFilters = async () => {
    setSelectedRowKeys([]);
    setActiveFilters(EMPTY_FILTERS);
    await loadUsers(1, pageSize, EMPTY_FILTERS, { force: true });
  };

  const refresh = async (page = activePage) => {
    await loadUsers(page, pageSize, activeFilters, { force: true });
  };

  const handlePageChange = async (page) => {
    await loadUsers(page, pageSize, activeFilters);
  };

  const handlePageSizeChange = async (size) => {
    setPageSize(size);
    await loadUsers(1, size, activeFilters);
  };

  const loadSharedIps = async (
    page = sharedIpPage,
    size = sharedIpPageSize,
    filters = sharedIpFilters,
    options = {},
  ) => {
    const force = Boolean(options?.force);
    const params = buildSharedIpParams(filters, page, size);
    const key = JSON.stringify(params);
    const epoch = snapshotEpoch;
    const seq = ++latestTabRequestSeq.sharedIps;
    const cached = riskControlSnapshot.sharedIps;
    if (!force && cached?.key === key && isFresh(cached)) {
      return cached;
    }

    beginRequest('sharedIps', sharedIpLoaded);
    try {
      const res = await requestRiskApi(
        `sharedIps:${key}`,
        '/api/risk/shared-ips',
        { params },
        force,
      );
      if (seq !== latestTabRequestSeq.sharedIps || epoch !== snapshotEpoch) {
        return null;
      }
      const { success, message, data } = res.data || {};
      if (!success) {
        showError(message || t('加载同IP分组失败'));
        return null;
      }
      const rows = (data?.items || []).map((item) => ({
        ...item,
        key: item.ip,
        users: Array.isArray(item.users) ? item.users : [],
      }));
      const record = {
        key,
        rows,
        total: Number(data?.total) || 0,
        page: Number(data?.page) || page,
        pageSize: size,
        filters,
        fetchedAt: Date.now(),
      };
      riskControlSnapshot.sharedIps = record;
      if (mountedRef.current) {
        setSharedIps(record.rows);
        setSharedIpTotal(record.total);
        setSharedIpPage(record.page);
        setSharedIpPageSize(record.pageSize);
        setSharedIpFilters(record.filters);
        setSharedIpLoaded(true);
      }
      return record;
    } catch (error) {
      if (seq === latestTabRequestSeq.sharedIps) {
        showError(
          error?.response?.data?.message ||
            error?.message ||
            t('加载同IP分组失败'),
        );
      }
      return null;
    } finally {
      endRequest('sharedIps');
    }
  };

  const searchSharedIps = async (
    rawFilters,
    page = 1,
    size = sharedIpPageSize,
  ) => {
    const filters = normalizeSharedIpFilters(rawFilters);
    setSharedIpFilters(filters);
    await loadSharedIps(page, size, filters, { force: true });
  };

  const resetSharedIpFilters = async () => {
    setSharedIpFilters(EMPTY_SHARED_IP_FILTERS);
    await loadSharedIps(1, sharedIpPageSize, EMPTY_SHARED_IP_FILTERS, {
      force: true,
    });
  };

  const handleSharedIpPageChange = async (page) => {
    await loadSharedIps(page, sharedIpPageSize, sharedIpFilters);
  };

  const handleSharedIpPageSizeChange = async (size) => {
    setSharedIpPageSize(size);
    await loadSharedIps(1, size, sharedIpFilters);
  };

  const loadInviters = async (
    page = inviterPage,
    size = inviterPageSize,
    filters = inviterFilters,
    options = {},
  ) => {
    const force = Boolean(options?.force);
    const params = buildInviterParams(filters, page, size);
    const key = JSON.stringify(params);
    const epoch = snapshotEpoch;
    const seq = ++latestTabRequestSeq.inviters;
    const cached = riskControlSnapshot.inviters;
    if (!force && cached?.key === key && isFresh(cached)) {
      return cached;
    }

    beginRequest('inviters', inviterLoaded);
    try {
      const res = await requestRiskApi(
        `inviters:${key}`,
        '/api/risk/inviters',
        { params },
        force,
      );
      if (seq !== latestTabRequestSeq.inviters || epoch !== snapshotEpoch) {
        return null;
      }
      const { success, message, data } = res.data || {};
      if (!success) {
        showError(message || t('加载邀请关系失败'));
        return null;
      }
      const rows = (data?.items || []).map((item) => ({
        ...item,
        key: item.inviter_id,
      }));
      const record = {
        key,
        rows,
        total: Number(data?.total) || 0,
        page: Number(data?.page) || page,
        pageSize: size,
        filters,
        fetchedAt: Date.now(),
      };
      riskControlSnapshot.inviters = record;
      if (mountedRef.current) {
        setInviters(record.rows);
        setInviterTotal(record.total);
        setInviterPage(record.page);
        setInviterPageSize(record.pageSize);
        setInviterFilters(record.filters);
        setInviterLoaded(true);
      }
      return record;
    } catch (error) {
      if (seq === latestTabRequestSeq.inviters) {
        showError(
          error?.response?.data?.message ||
            error?.message ||
            t('加载邀请关系失败'),
        );
      }
      return null;
    } finally {
      endRequest('inviters');
    }
  };

  const searchInviters = async (
    rawFilters,
    page = 1,
    size = inviterPageSize,
  ) => {
    const filters = normalizeInviterFilters(rawFilters);
    setInviterFilters(filters);
    await loadInviters(page, size, filters, { force: true });
  };

  const resetInviterFilters = async () => {
    setInviterFilters(EMPTY_INVITER_FILTERS);
    await loadInviters(1, inviterPageSize, EMPTY_INVITER_FILTERS, {
      force: true,
    });
  };

  const handleInviterPageChange = async (page) => {
    await loadInviters(page, inviterPageSize, inviterFilters);
  };

  const handleInviterPageSizeChange = async (size) => {
    setInviterPageSize(size);
    await loadInviters(1, size, inviterFilters);
  };

  const loadGroupOptions = async () => {
    const cached = riskControlSnapshot.groupOptions;
    if (isFresh(cached, GROUP_OPTIONS_TTL_MS)) {
      return cached.options;
    }
    const seq = ++latestGroupOptionsRequestSeq;
    try {
      const res = await requestRiskApi('groupOptions', '/api/group/');
      if (seq !== latestGroupOptionsRequestSeq) {
        return null;
      }
      if (res.data?.success && Array.isArray(res.data.data)) {
        const options = res.data.data.map((group) => ({
          label: group,
          value: group,
        }));
        riskControlSnapshot.groupOptions = {
          options,
          fetchedAt: Date.now(),
        };
        if (mountedRef.current) {
          setGroupOptions(options);
        }
        return options;
      }
      return null;
    } catch (error) {
      // 分组筛选是可选功能，加载失败时保留已有选项。
      return null;
    }
  };

  // 进入页面或切换到未加载过的 Tab 时调用。
  // revalidate 为 true 时对过期快照做后台刷新；Tab 切换只补首次加载，避免反复请求。
  const ensureTabLoaded = (tabKey, options = {}) => {
    const revalidate = options.revalidate !== false;
    const snapshotKey =
      tabKey === 'users'
        ? 'users'
        : tabKey === 'inviters'
          ? 'inviters'
          : 'sharedIps';
    if (!revalidate && riskControlSnapshot[snapshotKey]) {
      return null;
    }
    if (tabKey === 'users') {
      return loadUsers(activePage, pageSize, activeFilters);
    }
    if (tabKey === 'inviters') {
      return loadInviters(inviterPage, inviterPageSize, inviterFilters);
    }
    return loadSharedIps(
      sharedIpPage,
      sharedIpPageSize,
      sharedIpFilters,
    );
  };

  // 手动刷新：overview 与当前 Tab 都走强制请求（不复用普通在途请求、不走接口缓存）。
  const refreshActiveTab = async (tabKey) => {
    setManualRefreshing(true);
    try {
      const tasks = [loadOverview({ force: true })];
      if (tabKey === 'users') {
        tasks.push(
          loadUsers(activePage, pageSize, activeFilters, { force: true }),
        );
      } else if (tabKey === 'inviters') {
        tasks.push(
          loadInviters(inviterPage, inviterPageSize, inviterFilters, {
            force: true,
          }),
        );
      } else {
        tasks.push(
          loadSharedIps(sharedIpPage, sharedIpPageSize, sharedIpFilters, {
            force: true,
          }),
        );
      }
      await Promise.all(tasks);
    } finally {
      if (mountedRef.current) {
        setManualRefreshing(false);
      }
    }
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
    invalidateRiskControlSnapshot();
    const tasks = [loadOverview({ force: true })];
    if (usersLoaded) {
      tasks.push(
        loadUsers(activePage, pageSize, activeFilters, { force: true }),
      );
    }
    if (sharedIpLoaded) {
      tasks.push(
        loadSharedIps(sharedIpPage, sharedIpPageSize, sharedIpFilters, {
          force: true,
        }),
      );
    }
    if (inviterLoaded) {
      tasks.push(
        loadInviters(inviterPage, inviterPageSize, inviterFilters, {
          force: true,
        }),
      );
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

  // 页面加载：只刷新 overview 与当前 Tab。超过 TTL 的快照先显示旧数据再后台刷新，
  // 其它 Tab 保持快照不动，等用户真正切过去（首次加载）或手动刷新。
  const loadInitialData = () => {
    const tasks = [loadOverview()];
    if (initialTab === 'users') {
      tasks.push(loadUsers(activePage, pageSize, activeFilters));
    } else if (initialTab === 'inviters') {
      tasks.push(loadInviters(inviterPage, inviterPageSize, inviterFilters));
    } else {
      tasks.push(
        loadSharedIps(sharedIpPage, sharedIpPageSize, sharedIpFilters),
      );
    }
    return Promise.all(tasks);
  };

  useEffect(() => {
    mountedRef.current = true;
    loadGroupOptions();
    loadInitialData();
    return () => {
      mountedRef.current = false;
    };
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
    usersRefreshing,
    activePage,
    pageSize,
    total,
    usersLoaded,
    groupOptions,
    activeFilters,
    userFormValues: toUserFormValues(activeFilters),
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
    sharedIpRefreshing,
    sharedIpPage,
    sharedIpPageSize,
    sharedIpTotal,
    sharedIpFilters,
    sharedIpFormValues: toSharedIpFormValues(sharedIpFilters),
    sharedIpLoaded,
    inviters,
    inviterLoading,
    inviterRefreshing,
    inviterPage,
    inviterPageSize,
    inviterTotal,
    inviterFilters,
    inviterFormValues: toInviterFormValues(inviterFilters),
    inviterLoaded,
    refreshing:
      manualRefreshing ||
      overviewRefreshing ||
      usersRefreshing ||
      sharedIpRefreshing ||
      inviterRefreshing,
    manualRefreshing,
    setSelectedRowKeys,
    setBatchesPageSize,
    searchUsers,
    resetFilters,
    refresh,
    handlePageChange,
    handlePageSizeChange,
    fetchUsers: loadUsers,
    fetchOverview: loadOverview,
    fetchSharedIps: loadSharedIps,
    searchSharedIps,
    resetSharedIpFilters,
    handleSharedIpPageChange,
    handleSharedIpPageSizeChange,
    ensureTabLoaded,
    refreshActiveTab,
    fetchInviters: loadInviters,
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
