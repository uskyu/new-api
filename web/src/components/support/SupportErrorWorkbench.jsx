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

import React, { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Badge,
  Button,
  Card,
  DatePicker,
  Divider,
  Empty,
  Input,
  Modal,
  Pagination,
  Spin,
  Tag,
  TextArea,
  Typography,
} from '@douyinfe/semi-ui';
import {
  ArrowLeft,
  ChevronDown,
  ChevronRight,
  Copy,
  Search,
} from 'lucide-react';
import {
  API,
  can,
  copy,
  getLogOther,
  PERMISSIONS,
  renderGroup,
  renderNumber,
  renderQuota,
  showError,
  showSuccess,
  timestamp2string,
} from '../../helpers';
import { useIsMobile } from '../../hooks/common/useIsMobile';

const { Text } = Typography;

const GROUP_PAGE_SIZE = 20;
const EXPANDED_ERROR_LIMIT = 100;
const REDEMPTION_PAGE_SIZE = 50;
const DEFAULT_RANGE_DAYS = 7;

const resolveErrorMessage = (error, fallback) => {
  const responseMessage = error?.response?.data?.message;
  if (responseMessage) {
    return responseMessage;
  }
  if (error?.name && error.name !== 'AxiosError' && error?.message) {
    return error.message;
  }
  return fallback;
};

const createDefaultDateRange = () => {
  const end = new Date();
  const start = new Date();
  start.setDate(start.getDate() - (DEFAULT_RANGE_DAYS - 1));
  start.setHours(0, 0, 0, 0);
  return [start, end];
};

const createDefaultDraft = () => ({
  dateRange: createDefaultDateRange(),
  username: '',
  model_name: '',
  request_id: '',
  keyword: '',
});

const toTimestamp = (value) => {
  if (value === null || value === undefined || value === '') {
    return null;
  }
  if (value instanceof Date) {
    const time = value.getTime();
    return Number.isFinite(time) ? Math.floor(time / 1000) : null;
  }
  if (typeof value === 'number') {
    if (!Number.isFinite(value)) {
      return null;
    }
    return Math.floor(value > 1000000000000 ? value / 1000 : value);
  }
  const parsed = new Date(String(value).replace(' ', 'T'));
  return Number.isNaN(parsed.getTime())
    ? null
    : Math.floor(parsed.getTime() / 1000);
};

const buildQuery = (draft) => {
  const query = {};
  const range = Array.isArray(draft.dateRange) ? draft.dateRange : [];
  const startTimestamp = toTimestamp(range[0]);
  const endTimestamp = toTimestamp(range[1]);
  if (startTimestamp !== null) {
    query.start_timestamp = startTimestamp;
  }
  if (endTimestamp !== null) {
    query.end_timestamp = endTimestamp;
  }
  ['username', 'model_name', 'request_id', 'keyword'].forEach((field) => {
    const value = String(draft[field] || '').trim();
    if (value) {
      query[field] = value;
    }
  });
  return query;
};

const pickMetaValue = (value) => {
  if (value === null || value === undefined || value === '') {
    return '';
  }
  return String(value);
};

const getErrorMeta = (other) => {
  const parsed = getLogOther(other);
  if (!parsed || typeof parsed !== 'object') {
    return { statusCode: '', errorType: '', errorCode: '' };
  }
  return {
    statusCode: pickMetaValue(parsed.status_code ?? parsed.statusCode),
    errorType: pickMetaValue(parsed.error_type ?? parsed.errorType),
    errorCode: pickMetaValue(parsed.error_code ?? parsed.errorCode),
  };
};

const truncateContent = (content, maxLength = 160) => {
  const text = String(content || '')
    .replace(/\s+/g, ' ')
    .trim();
  if (!text) {
    return '';
  }
  return text.length > maxLength ? `${text.slice(0, maxLength)}...` : text;
};

const toDate = (value) => {
  if (value === null || value === undefined || value === '') {
    return null;
  }
  if (!(typeof value === 'number' || /^\d+$/.test(String(value)))) {
    const parsed = new Date(String(value).replace(' ', 'T'));
    return Number.isNaN(parsed.getTime()) ? null : parsed;
  }
  const timestamp = Number(value);
  if (!Number.isFinite(timestamp) || timestamp <= 0) {
    return null;
  }
  const date = new Date(
    (timestamp > 1000000000000 ? timestamp / 1000 : timestamp) * 1000,
  );
  return Number.isNaN(date.getTime()) ? null : date;
};

const formatDateTime = (value) => {
  const date = toDate(value);
  if (!date) {
    return '';
  }
  const pad = (number) => String(number).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(
    date.getDate(),
  )} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
};

const formatCompactDateTime = (value) => {
  const date = toDate(value);
  if (!date) {
    return '';
  }
  const pad = (number) => String(number).padStart(2, '0');
  const time = `${pad(date.getHours())}:${pad(date.getMinutes())}`;
  const now = new Date();
  const sameDay =
    date.getFullYear() === now.getFullYear() &&
    date.getMonth() === now.getMonth() &&
    date.getDate() === now.getDate();
  if (sameDay) {
    return time;
  }
  const day = `${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
  if (date.getFullYear() === now.getFullYear()) {
    return `${day} ${time}`;
  }
  return `${date.getFullYear()}-${day} ${time}`;
};

const normalizeGroupItem = (item) => {
  const userId = Number(item?.user_id ?? item?.userId ?? item?.id) || 0;
  return {
    userId,
    username: String(item?.username ?? item?.user_name ?? '').trim(),
    errorCount:
      Number(
        item?.error_count ??
          item?.errorCount ??
          item?.count ??
          item?.total ??
          0,
      ) || 0,
    lastErrorAt:
      item?.last_error_at ??
      item?.lastErrorAt ??
      item?.last_error_time ??
      item?.last_time ??
      item?.created_at ??
      0,
    status:
      String(item?.status || '').toLowerCase() === 'completed'
        ? 'completed'
        : 'pending',
    lastHandledAt:
      Number(item?.last_handled_at ?? item?.lastHandledAt ?? 0) || 0,
    lastHandlerId:
      Number(item?.last_handler_id ?? item?.lastHandlerId ?? 0) || 0,
    lastHandlerName: String(
      item?.last_handler_name ?? item?.lastHandlerName ?? '',
    ).trim(),
    handledErrorCount:
      Number(item?.handled_error_count ?? item?.handledErrorCount ?? 0) || 0,
    handledLatestErrorAt:
      Number(
        item?.handled_latest_error_at ?? item?.handledLatestErrorAt ?? 0,
      ) || 0,
  };
};

const normalizeHandlingState = (state) => {
  if (!state || typeof state !== 'object') {
    return null;
  }
  return {
    userId: Number(state.user_id ?? state.userId ?? 0) || 0,
    lastHandledAt:
      Number(state.last_handled_at ?? state.lastHandledAt ?? 0) || 0,
    lastHandlerId:
      Number(state.last_handler_id ?? state.lastHandlerId ?? 0) || 0,
    lastHandlerName: String(
      state.last_handler_name ?? state.lastHandlerName ?? '',
    ).trim(),
    lastHandledErrorCount:
      Number(
        state.last_handled_error_count ?? state.lastHandledErrorCount ?? 0,
      ) || 0,
    lastHandledLatestErrorAt:
      Number(
        state.last_handled_latest_error_at ??
          state.lastHandledLatestErrorAt ??
          0,
      ) || 0,
  };
};

const normalizeHandlingHistoryItem = (item) => ({
  id: item?.id,
  userId: Number(item?.user_id ?? item?.userId ?? 0) || 0,
  handlerId: Number(item?.handler_id ?? item?.handlerId ?? 0) || 0,
  handlerName: String(item?.handler_name ?? item?.handlerName ?? '').trim(),
  handledAt: Number(item?.handled_at ?? item?.handledAt ?? 0) || 0,
  errorCount: Number(item?.error_count ?? item?.errorCount ?? 0) || 0,
  latestErrorAt: Number(item?.latest_error_at ?? item?.latestErrorAt ?? 0) || 0,
  note: String(item?.note ?? '').trim(),
});

const getGroupKey = (group) =>
  group ? `${group.userId}-${group.username || ''}` : '';

const DetailRow = ({ label, children }) => (
  <div className='flex items-start gap-2 text-sm' style={{ padding: '3px 0' }}>
    <span
      style={{
        flexShrink: 0,
        minWidth: 72,
        color: 'var(--semi-color-text-2)',
      }}
    >
      {label}
    </span>
    <div className='min-w-0' style={{ wordBreak: 'break-word' }}>
      {children}
    </div>
  </div>
);

const renderErrorMetaTags = (meta, t) => {
  const tags = [];
  if (meta.statusCode) {
    tags.push(
      <Tag
        key='status_code'
        size='small'
        shape='circle'
        color={meta.statusCode.startsWith('4') ? 'orange' : 'red'}
      >
        {t('状态码')} {meta.statusCode}
      </Tag>,
    );
  }
  if (meta.errorType) {
    tags.push(
      <Tag key='error_type' size='small' shape='circle' color='red'>
        {meta.errorType}
      </Tag>,
    );
  }
  if (meta.errorCode) {
    tags.push(
      <Tag key='error_code' size='small' shape='circle' color='orange'>
        {meta.errorCode}
      </Tag>,
    );
  }
  if (tags.length === 0) {
    return (
      <Text type='tertiary' size='small'>
        {t('未知错误')}
      </Text>
    );
  }
  return tags;
};

const renderGroupHandlingInfo = (group, t) => {
  let statusTag = (
    <Tag color='orange' size='small'>
      {t('待处理')}
    </Tag>
  );
  let metaText = '';
  if (group.status === 'completed') {
    statusTag = (
      <Tag color='green' size='small'>
        {t('已完成')}
      </Tag>
    );
    const handlerName =
      group.lastHandlerName ||
      (group.lastHandlerId > 0 ? `#${group.lastHandlerId}` : '');
    metaText = [handlerName, formatCompactDateTime(group.lastHandledAt)]
      .filter(Boolean)
      .join(' · ');
  } else if (group.lastHandledAt > 0) {
    statusTag = (
      <Tag color='orange' size='small'>
        {t('有新错误')}
      </Tag>
    );
    const handlerName =
      group.lastHandlerName ||
      (group.lastHandlerId > 0 ? `#${group.lastHandlerId}` : '');
    metaText = handlerName ? `${t('处理人')}: ${handlerName}` : '';
  }
  return (
    <div className='flex items-center gap-1 flex-wrap mt-1 min-w-0'>
      {statusTag}
      {metaText && (
        <span
          className='truncate text-xs'
          style={{ color: 'var(--semi-color-text-2)' }}
        >
          {metaText}
        </span>
      )}
    </div>
  );
};

const SupportErrorWorkbench = ({ height = 'calc(100vh - 240px)' }) => {
  const { t } = useTranslation();
  const isMobile = useIsMobile();

  const [draft, setDraft] = useState(createDefaultDraft);
  const [query, setQuery] = useState(() => buildQuery(createDefaultDraft()));
  const [refreshToken, setRefreshToken] = useState(0);
  const [groupPage, setGroupPage] = useState(1);
  const [groups, setGroups] = useState([]);
  const [groupTotal, setGroupTotal] = useState(0);
  const [groupsLoading, setGroupsLoading] = useState(false);

  const [expandedGroup, setExpandedGroup] = useState(null);
  const [expandedErrors, setExpandedErrors] = useState([]);
  const [expandedErrorsLoading, setExpandedErrorsLoading] = useState(false);
  const [expandedErrorsError, setExpandedErrorsError] = useState('');
  const [selectedError, setSelectedError] = useState(null);

  const [user, setUser] = useState(null);
  const [userLoading, setUserLoading] = useState(false);
  const [userError, setUserError] = useState('');
  const [redemptions, setRedemptions] = useState([]);
  const [redemptionsLoading, setRedemptionsLoading] = useState(false);
  const [redemptionsError, setRedemptionsError] = useState('');

  const [handlingState, setHandlingState] = useState(null);
  const [handlingHistory, setHandlingHistory] = useState([]);
  const [handlingLoading, setHandlingLoading] = useState(false);
  const [handlingError, setHandlingError] = useState('');
  const [handlingRefreshToken, setHandlingRefreshToken] = useState(0);
  const [handleModalVisible, setHandleModalVisible] = useState(false);
  const [handleNote, setHandleNote] = useState('');
  const [handleSubmitting, setHandleSubmitting] = useState(false);

  const groupRequestRef = useRef(0);
  const handlingUserRef = useRef(0);

  const selectedErrorUserId = Number(selectedError?.user_id) || 0;
  const expandedUserId = expandedGroup?.userId || 0;
  const activeUserId = selectedError ? selectedErrorUserId : expandedUserId;
  const canHandleErrorLog = can(PERMISSIONS.ERROR_LOG_HANDLE);
  const activeGroup =
    groups.find((group) => group.userId === activeUserId) ||
    (expandedGroup && expandedGroup.userId === activeUserId
      ? expandedGroup
      : null);
  const sortedHandlingHistory = [...handlingHistory].sort(
    (left, right) => right.handledAt - left.handledAt,
  );
  const latestHandling = sortedHandlingHistory[0];
  const lastHandlerName =
    handlingState?.lastHandlerName ||
    latestHandling?.handlerName ||
    (latestHandling?.handlerId > 0 ? `#${latestHandling.handlerId}` : '') ||
    activeGroup?.lastHandlerName ||
    '';
  const lastHandledAt =
    Number(
      handlingState?.lastHandledAt ||
        latestHandling?.handledAt ||
        activeGroup?.lastHandledAt ||
        0,
    ) || 0;
  const groupHandlingStatus =
    activeGroup?.status === 'completed'
      ? 'completed'
      : lastHandledAt > 0 || sortedHandlingHistory.length > 0
        ? 'pending_with_history'
        : 'pending';
  const hasBeenHandled =
    groupHandlingStatus === 'completed' ||
    lastHandledAt > 0 ||
    sortedHandlingHistory.length > 0;

  const updateDraft = (field, value) => {
    setDraft((previous) => ({ ...previous, [field]: value }));
  };

  const clearExpansion = () => {
    setExpandedGroup(null);
    setExpandedErrors([]);
    setExpandedErrorsLoading(false);
    setExpandedErrorsError('');
    setSelectedError(null);
    setHandleModalVisible(false);
    setHandleNote('');
  };

  const handleSearch = () => {
    setGroupPage(1);
    setQuery(buildQuery(draft));
    setRefreshToken((value) => value + 1);
    clearExpansion();
  };

  const handleReset = () => {
    const defaults = createDefaultDraft();
    setDraft(defaults);
    setGroupPage(1);
    setQuery(buildQuery(defaults));
    setRefreshToken((value) => value + 1);
    clearExpansion();
  };

  const handleGroupPageChange = (nextPage) => {
    setGroupPage(nextPage);
    clearExpansion();
  };

  const handleToggleGroup = (group) => {
    if (expandedGroup && getGroupKey(expandedGroup) === getGroupKey(group)) {
      clearExpansion();
      return;
    }
    setExpandedGroup(group);
    setSelectedError(null);
    setExpandedErrors([]);
    setExpandedErrorsError('');
  };

  const handleCopyValue = useCallback(
    async (value, successMessage) => {
      if (value === null || value === undefined || value === '') {
        return;
      }
      const copied = await copy(String(value));
      if (copied) {
        showSuccess(successMessage || t('已复制'));
      } else {
        showError(t('复制失败，请手动复制'));
      }
    },
    [t],
  );

  const openHandleModal = () => {
    if (!canHandleErrorLog || activeUserId <= 0 || handleSubmitting) {
      return;
    }
    setHandleNote('');
    setHandleModalVisible(true);
  };

  const closeHandleModal = () => {
    if (handleSubmitting) {
      return;
    }
    setHandleModalVisible(false);
    setHandleNote('');
  };

  const handleMarkHandled = async () => {
    if (activeUserId <= 0 || handleSubmitting) {
      return;
    }
    setHandleSubmitting(true);
    try {
      const res = await API.post(
        `/api/support/error-users/${activeUserId}/handle`,
        { note: handleNote.trim() },
        { skipErrorHandler: true },
      );
      if (!res.data?.success) {
        throw new Error(res.data?.message || t('标记完成失败'));
      }
      showSuccess(t('已标记完成'));
      setHandleModalVisible(false);
      setHandleNote('');
      setRefreshToken((value) => value + 1);
      setHandlingRefreshToken((value) => value + 1);
    } catch (error) {
      showError(resolveErrorMessage(error, t('标记完成失败')));
    } finally {
      setHandleSubmitting(false);
    }
  };

  useEffect(() => {
    const requestId = groupRequestRef.current + 1;
    groupRequestRef.current = requestId;
    setGroupsLoading(true);
    const loadGroups = async () => {
      try {
        const res = await API.get('/api/log/errors/grouped', {
          params: {
            p: groupPage,
            page_size: GROUP_PAGE_SIZE,
            ...query,
          },
          skipErrorHandler: true,
        });
        if (requestId !== groupRequestRef.current) {
          return;
        }
        if (!res.data?.success) {
          throw new Error(res.data?.message || t('加载错误日志分组失败'));
        }
        const data = res.data?.data || {};
        const rawItems = Array.isArray(data)
          ? data
          : Array.isArray(data.items)
            ? data.items
            : [];
        const items = rawItems.map(normalizeGroupItem);
        setGroups(items);
        setGroupTotal(Number(data.total ?? items.length));
      } catch (error) {
        if (requestId === groupRequestRef.current) {
          setGroups([]);
          setGroupTotal(0);
          showError(resolveErrorMessage(error, t('加载错误日志分组失败')));
        }
      } finally {
        if (requestId === groupRequestRef.current) {
          setGroupsLoading(false);
        }
      }
    };
    loadGroups();
    return () => {
      if (groupRequestRef.current === requestId) {
        groupRequestRef.current += 1;
      }
    };
  }, [groupPage, query, refreshToken, t]);

  useEffect(() => {
    if (!expandedGroup) {
      setExpandedErrors([]);
      setExpandedErrorsLoading(false);
      setExpandedErrorsError('');
      return undefined;
    }

    let cancelled = false;
    setExpandedErrors([]);
    setExpandedErrorsLoading(true);
    setExpandedErrorsError('');
    const targetGroup = expandedGroup;
    const loadExpandedErrors = async () => {
      try {
        const params = {
          p: 1,
          page_size: EXPANDED_ERROR_LIMIT,
          ...query,
          user_id: targetGroup.userId,
        };
        if (targetGroup.userId <= 0 && targetGroup.username) {
          params.username = targetGroup.username;
        }
        const res = await API.get('/api/log/errors', {
          params,
          skipErrorHandler: true,
        });
        if (!res.data?.success) {
          throw new Error(res.data?.message || t('加载错误日志失败'));
        }
        const data = res.data?.data || {};
        const rawItems = Array.isArray(data)
          ? data
          : Array.isArray(data.items)
            ? data.items
            : [];
        let items = rawItems;
        if (targetGroup.userId > 0) {
          items = items.filter(
            (item) => Number(item?.user_id) === targetGroup.userId,
          );
        } else if (targetGroup.username) {
          items = items.filter(
            (item) =>
              Number(item?.user_id) === 0 &&
              String(item?.username || '') === targetGroup.username,
          );
        } else {
          items = items.filter((item) => Number(item?.user_id) === 0);
        }
        if (!cancelled) {
          setExpandedErrors(items);
        }
      } catch (error) {
        if (!cancelled) {
          setExpandedErrorsError(
            resolveErrorMessage(error, t('加载错误日志失败')),
          );
        }
      } finally {
        if (!cancelled) {
          setExpandedErrorsLoading(false);
        }
      }
    };
    loadExpandedErrors();
    return () => {
      cancelled = true;
    };
  }, [expandedGroup, query, t]);

  useEffect(() => {
    if (activeUserId <= 0) {
      setUser(null);
      setUserLoading(false);
      setUserError('');
      setRedemptions([]);
      setRedemptionsLoading(false);
      setRedemptionsError('');
      return undefined;
    }

    let cancelled = false;
    setUser(null);
    setUserLoading(true);
    setUserError('');
    setRedemptions([]);
    setRedemptionsLoading(true);
    setRedemptionsError('');

    const loadUser = async () => {
      try {
        const res = await API.get(`/api/support/users/${activeUserId}`, {
          skipErrorHandler: true,
        });
        if (!res.data?.success) {
          throw new Error(res.data?.message || t('加载用户信息失败'));
        }
        if (!cancelled) {
          setUser(res.data?.data || null);
        }
      } catch (error) {
        if (!cancelled) {
          setUserError(resolveErrorMessage(error, t('加载用户信息失败')));
        }
      } finally {
        if (!cancelled) {
          setUserLoading(false);
        }
      }
    };

    const loadRedemptions = async () => {
      try {
        const res = await API.get(
          `/api/support/users/${activeUserId}/redemptions`,
          {
            params: { p: 1, page_size: REDEMPTION_PAGE_SIZE },
            skipErrorHandler: true,
          },
        );
        if (!res.data?.success) {
          throw new Error(res.data?.message || t('加载卡密记录失败'));
        }
        const data = res.data?.data;
        let items = [];
        if (Array.isArray(data)) {
          items = data;
        } else if (Array.isArray(data?.items)) {
          items = data.items;
        }
        if (!cancelled) {
          setRedemptions(items);
        }
      } catch (error) {
        if (!cancelled) {
          setRedemptionsError(
            resolveErrorMessage(error, t('加载卡密记录失败')),
          );
        }
      } finally {
        if (!cancelled) {
          setRedemptionsLoading(false);
        }
      }
    };

    loadUser();
    loadRedemptions();
    return () => {
      cancelled = true;
    };
  }, [activeUserId, t]);

  useEffect(() => {
    if (activeUserId <= 0) {
      handlingUserRef.current = 0;
      setHandlingState(null);
      setHandlingHistory([]);
      setHandlingLoading(false);
      setHandlingError('');
      setHandleModalVisible(false);
      setHandleNote('');
      return undefined;
    }

    if (handlingUserRef.current !== activeUserId) {
      handlingUserRef.current = activeUserId;
      setHandlingState(null);
      setHandlingHistory([]);
      setHandlingError('');
      setHandleModalVisible(false);
      setHandleNote('');
    }

    let cancelled = false;
    setHandlingLoading(true);
    const loadHandling = async () => {
      try {
        const res = await API.get(
          `/api/support/error-users/${activeUserId}/handling`,
          { skipErrorHandler: true },
        );
        if (!res.data?.success) {
          throw new Error(res.data?.message || t('加载处理记录失败'));
        }
        const payload = res.data?.data || res.data || {};
        const rawItems = Array.isArray(payload?.items) ? payload.items : [];
        if (!cancelled) {
          setHandlingState(normalizeHandlingState(payload?.state));
          setHandlingHistory(rawItems.map(normalizeHandlingHistoryItem));
          setHandlingError('');
        }
      } catch (error) {
        if (!cancelled) {
          setHandlingError(resolveErrorMessage(error, t('加载处理记录失败')));
        }
      } finally {
        if (!cancelled) {
          setHandlingLoading(false);
        }
      }
    };
    loadHandling();
    return () => {
      cancelled = true;
    };
  }, [activeUserId, handlingRefreshToken, t]);

  const renderGroupErrors = (group) => {
    if (expandedErrorsLoading) {
      return (
        <div className='flex justify-center py-4'>
          <Spin size='small' />
        </div>
      );
    }
    if (expandedErrorsError) {
      return (
        <div className='px-4 py-3'>
          <Text type='danger' size='small'>
            {expandedErrorsError}
          </Text>
        </div>
      );
    }
    if (expandedErrors.length === 0) {
      return (
        <div className='px-4 py-3'>
          <Text type='secondary' size='small'>
            {t('该用户暂无错误记录')}
          </Text>
        </div>
      );
    }
    return expandedErrors.map((item, index) => {
      const selected =
        selectedError != null && String(item.id) === String(selectedError.id);
      const meta = getErrorMeta(item.other);
      const summary = truncateContent(item.content);
      return (
        <div
          key={item.id ?? `${item.created_at}-${index}`}
          role='button'
          tabIndex={0}
          aria-pressed={selected}
          onClick={() => setSelectedError(item)}
          onKeyDown={(event) => {
            if (event.key === 'Enter' || event.key === ' ') {
              event.preventDefault();
              setSelectedError(item);
            }
          }}
          style={{
            padding: '10px 12px 10px 28px',
            borderBottom: '1px solid var(--semi-color-border)',
            cursor: 'pointer',
            background: selected
              ? 'var(--semi-color-primary-light-default)'
              : 'var(--semi-color-fill-0)',
            outline: 'none',
          }}
        >
          <div className='flex items-center justify-between gap-2'>
            <div className='truncate text-sm min-w-0'>
              {summary || t('无错误内容')}
            </div>
            <span
              className='text-xs flex-shrink-0'
              style={{ color: 'var(--semi-color-text-2)' }}
            >
              {formatDateTime(item.created_at)}
            </span>
          </div>
          <div className='flex items-center gap-1 flex-wrap mt-1'>
            <Tag size='small' shape='circle' color='white'>
              {item.model_name || '-'}
            </Tag>
            {renderErrorMetaTags(meta, t)}
          </div>
        </div>
      );
    });
  };

  const renderGroupList = () => {
    if (groupsLoading && groups.length === 0) {
      return (
        <div className='flex justify-center py-10'>
          <Spin />
        </div>
      );
    }
    if (groups.length === 0) {
      return (
        <div className='flex justify-center py-10 px-4'>
          <Empty title={t('暂无错误记录')} />
        </div>
      );
    }
    return groups.map((group) => {
      const expanded =
        expandedGroup != null &&
        getGroupKey(expandedGroup) === getGroupKey(group);
      const name =
        group.username ||
        (group.userId > 0 ? `#${group.userId}` : t('未知用户'));
      return (
        <React.Fragment key={getGroupKey(group)}>
          <div
            role='button'
            tabIndex={0}
            aria-expanded={expanded}
            onClick={() => handleToggleGroup(group)}
            onKeyDown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                handleToggleGroup(group);
              }
            }}
            style={{
              padding: '12px',
              borderBottom: '1px solid var(--semi-color-border)',
              cursor: 'pointer',
              background: expanded ? 'var(--semi-color-fill-0)' : 'transparent',
              outline: 'none',
            }}
          >
            <div className='flex items-center justify-between gap-2'>
              <div className='flex items-center gap-2 min-w-0'>
                {expanded ? (
                  <ChevronDown
                    size={14}
                    style={{ flexShrink: 0, color: 'var(--semi-color-text-2)' }}
                  />
                ) : (
                  <ChevronRight
                    size={14}
                    style={{ flexShrink: 0, color: 'var(--semi-color-text-2)' }}
                  />
                )}
                <div
                  style={{
                    width: 32,
                    height: 32,
                    flexShrink: 0,
                    borderRadius: '50%',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    background: 'var(--semi-color-fill-0)',
                    color: 'var(--semi-color-text-1)',
                    fontSize: 14,
                    fontWeight: 600,
                  }}
                >
                  {String(name).trim().charAt(0).toUpperCase() || '?'}
                </div>
                <div className='min-w-0'>
                  <div className='truncate font-medium'>{name}</div>
                  {renderGroupHandlingInfo(group, t)}
                </div>
              </div>
              <div className='flex flex-col items-end gap-1 flex-shrink-0'>
                <span
                  className='text-xs'
                  style={{ color: 'var(--semi-color-text-2)' }}
                >
                  {formatDateTime(group.lastErrorAt)}
                </span>
                <Badge count={group.errorCount} overflowCount={99} />
              </div>
            </div>
          </div>
          {expanded && renderGroupErrors(group)}
        </React.Fragment>
      );
    });
  };

  const renderUserInfo = (userId, emptyText) => {
    if (userId <= 0) {
      return <Text type='secondary'>{emptyText}</Text>;
    }
    if (userLoading) {
      return (
        <div className='flex justify-center py-6'>
          <Spin size='small' />
        </div>
      );
    }
    if (userError) {
      return <Text type='danger'>{userError}</Text>;
    }
    if (!user) {
      return <Text type='secondary'>{t('暂无用户信息')}</Text>;
    }

    const inviterName = user.inviter_display_name || user.inviter_username;
    let inviterText = t('无上级代理');
    if (Number(user.inviter_id) > 0) {
      inviterText = `${inviterName || t('代理')} (#${user.inviter_id})`;
    }

    let statusTag = (
      <Tag color='grey' size='small'>
        {t('未知状态')}
      </Tag>
    );
    if (Number(user.status) === 1) {
      statusTag = (
        <Tag color='green' size='small'>
          {t('已启用')}
        </Tag>
      );
    } else if (Number(user.status) === 2) {
      statusTag = (
        <Tag color='red' size='small'>
          {t('已禁用')}
        </Tag>
      );
    }

    return (
      <div>
        <DetailRow label={t('用户名')}>
          <div className='flex items-center gap-1 min-w-0'>
            <span className='break-all'>{user.username || '-'}</span>
            {user.username && (
              <Button
                size='small'
                type='tertiary'
                theme='borderless'
                icon={<Copy size={14} />}
                aria-label={t('复制')}
                onClick={() => handleCopyValue(user.username, t('已复制'))}
              />
            )}
          </div>
        </DetailRow>
        <DetailRow label={t('显示名称')}>{user.display_name || '-'}</DetailRow>
        <DetailRow label='ID'>{user.id ?? userId}</DetailRow>
        <DetailRow label={t('邮箱')}>
          <div className='flex items-center gap-1 min-w-0'>
            {user.email ? (
              <a
                href={`mailto:${user.email}`}
                className='break-all'
                style={{ color: 'var(--semi-color-primary)' }}
              >
                {user.email}
              </a>
            ) : (
              <span>-</span>
            )}
            {user.email && (
              <Button
                size='small'
                type='tertiary'
                theme='borderless'
                icon={<Copy size={14} />}
                aria-label={t('复制')}
                onClick={() => handleCopyValue(user.email, t('已复制'))}
              />
            )}
          </div>
        </DetailRow>
        <DetailRow label={t('状态')}>{statusTag}</DetailRow>
        <DetailRow label={t('分组')}>
          {user.group ? renderGroup(user.group) : '-'}
        </DetailRow>
        <DetailRow label={t('余额')}>
          {renderQuota(Number(user.quota) || 0)}
        </DetailRow>
        <DetailRow label={t('已用额度')}>
          {renderQuota(Number(user.used_quota) || 0)}
        </DetailRow>
        <DetailRow label={t('请求次数')}>
          {renderNumber(Number(user.request_count) || 0)}
        </DetailRow>
        <DetailRow label={t('注册时间')}>
          {user.created_at ? timestamp2string(user.created_at) : '-'}
        </DetailRow>
        <DetailRow label={t('最近活跃')}>
          {Number(user.last_api_activity_at) > 0
            ? timestamp2string(user.last_api_activity_at)
            : '-'}
        </DetailRow>
        <DetailRow label={t('上级代理')}>{inviterText}</DetailRow>
        <DetailRow label={t('备注')}>
          <span style={{ whiteSpace: 'pre-wrap' }}>{user.remark || '-'}</span>
        </DetailRow>
      </div>
    );
  };

  const renderRedemptions = (userId) => {
    if (userId <= 0) {
      return <Text type='secondary'>{t('无法查看卡密记录')}</Text>;
    }
    if (redemptionsLoading) {
      return (
        <div className='flex justify-center py-6'>
          <Spin size='small' />
        </div>
      );
    }
    if (redemptionsError) {
      return <Text type='danger'>{redemptionsError}</Text>;
    }
    if (redemptions.length === 0) {
      return <Text type='secondary'>{t('该用户暂无卡密记录')}</Text>;
    }
    return (
      <div className='flex flex-col gap-2'>
        {redemptions.map((bill, index) => {
          const code = bill.code || bill.key || '';
          return (
            <div
              key={bill.id ?? `${code}-${index}`}
              style={{
                padding: '10px 12px',
                borderRadius: 8,
                background: 'var(--semi-color-fill-0)',
              }}
            >
              <div className='flex items-start justify-between gap-2'>
                <Text
                  strong
                  className='break-all'
                  style={{ fontFamily: 'monospace' }}
                >
                  {code || '-'}
                </Text>
                {code && (
                  <Button
                    size='small'
                    type='tertiary'
                    theme='borderless'
                    icon={<Copy size={14} />}
                    aria-label={t('复制')}
                    onClick={() => handleCopyValue(code, t('已复制'))}
                  />
                )}
              </div>
              <div
                className='flex items-center justify-between gap-2 mt-1 text-xs'
                style={{ color: 'var(--semi-color-text-2)' }}
              >
                <span className='truncate'>{bill.name || '-'}</span>
                <span className='flex-shrink-0'>
                  {t('额度')}: {renderQuota(Number(bill.quota) || 0)}
                </span>
              </div>
              <div
                className='mt-1 text-xs'
                style={{ color: 'var(--semi-color-text-2)' }}
              >
                {t('兑换时间')}:{' '}
                {bill.redeemed_time
                  ? timestamp2string(bill.redeemed_time)
                  : '-'}
              </div>
            </div>
          );
        })}
      </div>
    );
  };

  const renderHandlingSection = () => {
    if (activeUserId <= 0) {
      return (
        <>
          <Divider margin='16px 0 10px' />
          <Text strong style={{ fontSize: 16 }}>
            {t('处理记录')}
          </Text>
          <div className='mt-2'>
            <Text type='secondary'>{t('系统错误无关联用户')}</Text>
          </div>
        </>
      );
    }

    return (
      <>
        <Divider margin='16px 0 10px' />
        <div className='flex items-center justify-between gap-2 flex-wrap'>
          <div className='flex items-center gap-2'>
            <Text strong style={{ fontSize: 16 }}>
              {t('处理记录')}
            </Text>
            {handlingLoading && <Spin size='small' />}
          </div>
          {canHandleErrorLog && (
            <Button
              size='small'
              type='primary'
              theme='light'
              onClick={openHandleModal}
            >
              {hasBeenHandled ? t('再次标记完成') : t('标记完成')}
            </Button>
          )}
        </div>

        <div className='mt-2'>
          <DetailRow label={t('当前状态')}>
            {groupHandlingStatus === 'completed' ? (
              <Tag color='green' size='small'>
                {t('已完成')}
              </Tag>
            ) : lastHandledAt > 0 ? (
              <Tag color='orange' size='small'>
                {t('有新错误')}
              </Tag>
            ) : (
              <Tag color='orange' size='small'>
                {t('待处理')}
              </Tag>
            )}
          </DetailRow>
          <DetailRow label={t('最近处理人')}>
            {lastHandlerName || '-'}
          </DetailRow>
          <DetailRow label={t('最近处理时间')}>
            {lastHandledAt ? formatDateTime(lastHandledAt) : '-'}
          </DetailRow>
        </div>

        {handlingError && (
          <div className='mt-1'>
            <Text type='danger' size='small'>
              {handlingError}
            </Text>
          </div>
        )}

        {handlingLoading &&
          sortedHandlingHistory.length === 0 &&
          !handlingError && (
            <div className='flex justify-center py-4'>
              <Spin size='small' />
            </div>
          )}

        {!handlingLoading &&
          sortedHandlingHistory.length === 0 &&
          !handlingError && (
            <div className='mt-2'>
              <Text type='secondary'>{t('尚未标记完成')}</Text>
            </div>
          )}

        {sortedHandlingHistory.length > 0 && (
          <div className='flex flex-col gap-2 mt-2'>
            {sortedHandlingHistory.map((item, index) => (
              <div
                key={item.id ?? index}
                style={{
                  padding: '10px 12px',
                  borderRadius: 8,
                  background: 'var(--semi-color-fill-0)',
                }}
              >
                <div className='flex items-center justify-between gap-2'>
                  <Text strong>
                    {item.handlerName ||
                      (item.handlerId > 0 ? `#${item.handlerId}` : '-')}
                  </Text>
                  <span
                    className='text-xs flex-shrink-0'
                    style={{ color: 'var(--semi-color-text-2)' }}
                  >
                    {formatDateTime(item.handledAt)}
                  </span>
                </div>
                <div
                  className='mt-1 text-xs'
                  style={{ color: 'var(--semi-color-text-2)' }}
                >
                  {t('当时错误数')}: {item.errorCount}
                </div>
                {item.note && (
                  <div
                    className='mt-1 text-xs'
                    style={{
                      color: 'var(--semi-color-text-1)',
                      whiteSpace: 'pre-wrap',
                      wordBreak: 'break-word',
                    }}
                  >
                    {t('备注')}: {item.note}
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </>
    );
  };

  const renderErrorDetail = () => {
    const meta = getErrorMeta(selectedError.other);
    const content = String(selectedError.content || '');
    const requestId = selectedError.request_id || '';

    return (
      <div style={{ flex: 1, minHeight: 0, overflowY: 'auto', padding: 16 }}>
        {isMobile && (
          <Button
            size='small'
            type='tertiary'
            theme='borderless'
            icon={<ArrowLeft size={16} />}
            aria-label={t('返回列表')}
            onClick={() => setSelectedError(null)}
            style={{ marginBottom: 8 }}
          >
            {t('返回列表')}
          </Button>
        )}
        <Text strong style={{ fontSize: 16 }}>
          {t('错误详情')}
        </Text>
        <Divider margin='10px 0' />
        <DetailRow label={t('时间')}>
          {selectedError.created_at
            ? timestamp2string(selectedError.created_at)
            : '-'}
        </DetailRow>
        <DetailRow label={t('模型')}>
          {selectedError.model_name || '-'}
        </DetailRow>
        <DetailRow label={t('令牌')}>
          {selectedError.token_name || '-'}
        </DetailRow>
        <DetailRow label={t('Request ID')}>
          <div className='flex items-center gap-1 min-w-0'>
            <span className='break-all'>{requestId || '-'}</span>
            {requestId && (
              <Button
                size='small'
                type='tertiary'
                theme='borderless'
                icon={<Copy size={14} />}
                aria-label={t('复制')}
                onClick={() => handleCopyValue(requestId, t('已复制'))}
              />
            )}
          </div>
        </DetailRow>
        <DetailRow label={t('状态码')}>{meta.statusCode || '-'}</DetailRow>
        <DetailRow label={t('错误类型')}>{meta.errorType || '-'}</DetailRow>
        <DetailRow label={t('错误代码')}>{meta.errorCode || '-'}</DetailRow>

        <div className='mt-3'>
          <Text strong>{t('错误内容')}</Text>
          <div
            style={{
              marginTop: 8,
              padding: 12,
              borderRadius: 8,
              background: 'var(--semi-color-fill-0)',
              whiteSpace: 'pre-wrap',
              wordBreak: 'break-word',
              maxHeight: 280,
              overflowY: 'auto',
              fontSize: 13,
              lineHeight: 1.6,
            }}
          >
            {content || t('无错误内容')}
          </div>
        </div>

        {renderHandlingSection()}

        <Divider margin='16px 0 10px' />
        <Text strong style={{ fontSize: 16 }}>
          {t('用户信息')}
        </Text>
        <div className='mt-2'>
          {renderUserInfo(activeUserId, t('该错误没有关联用户'))}
        </div>

        <Divider margin='16px 0 10px' />
        <Text strong style={{ fontSize: 16 }}>
          {t('卡密记录')}
        </Text>
        <div className='mt-2'>{renderRedemptions(activeUserId)}</div>
      </div>
    );
  };

  const renderUserOnlyDetail = () => (
    <div style={{ flex: 1, minHeight: 0, overflowY: 'auto', padding: 16 }}>
      <div className='flex items-center justify-between gap-2 flex-wrap'>
        <Text strong style={{ fontSize: 16 }}>
          {t('用户信息')}
        </Text>
        <Text type='tertiary' size='small'>
          {t('请选择该用户的错误查看详情')}
        </Text>
      </div>
      <Divider margin='10px 0' />
      {renderUserInfo(activeUserId, t('无法查看用户信息'))}
      {renderHandlingSection()}
      <Divider margin='16px 0 10px' />
      <Text strong style={{ fontSize: 16 }}>
        {t('卡密记录')}
      </Text>
      <div className='mt-2'>{renderRedemptions(activeUserId)}</div>
    </div>
  );

  const renderDetailPanel = () => {
    if (selectedError) {
      return renderErrorDetail();
    }
    if (expandedGroup) {
      return renderUserOnlyDetail();
    }
    return (
      <div
        className='flex justify-center items-center'
        style={{ height: '100%' }}
      >
        <Empty title={t('请选择一个用户分组')} />
      </div>
    );
  };

  return (
    <div
      style={{
        display: 'flex',
        gap: 12,
        height,
        minHeight: 420,
      }}
    >
      {(!isMobile || !selectedError) && (
        <Card
          className='flex-shrink-0'
          style={{
            width: isMobile ? '100%' : 380,
            height: '100%',
            minWidth: 0,
          }}
          bodyStyle={{
            padding: 0,
            height: '100%',
            display: 'flex',
            flexDirection: 'column',
            overflow: 'hidden',
          }}
        >
          <div
            style={{
              padding: 12,
              borderBottom: '1px solid var(--semi-color-border)',
            }}
          >
            <div className='flex items-center justify-between gap-2 mb-2'>
              <div className='flex items-center gap-1 min-w-0'>
                <Text strong>{t('错误列表')}</Text>
                <Text type='tertiary' size='small'>
                  {t('按用户归类')}
                </Text>
              </div>
              <div className='flex items-center gap-1'>
                {groupsLoading && groups.length > 0 && <Spin size='small' />}
                <Text type='tertiary' size='small'>
                  {groupTotal}
                </Text>
              </div>
            </div>
            <div className='flex flex-col gap-2'>
              <DatePicker
                type='dateTimeRange'
                format='yyyy-MM-dd HH:mm'
                value={draft.dateRange}
                onChange={(value) =>
                  updateDraft(
                    'dateRange',
                    Array.isArray(value) && value.length === 2 ? value : null,
                  )
                }
                placeholder={[t('开始时间'), t('结束时间')]}
                showClear
                size='small'
                style={{ width: '100%' }}
              />
              <div className='grid grid-cols-2 gap-2'>
                <Input
                  size='small'
                  value={draft.username}
                  onChange={(value) => updateDraft('username', value)}
                  onEnterPress={handleSearch}
                  placeholder={t('用户名')}
                  showClear
                />
                <Input
                  size='small'
                  value={draft.model_name}
                  onChange={(value) => updateDraft('model_name', value)}
                  onEnterPress={handleSearch}
                  placeholder={t('模型')}
                  showClear
                />
                <Input
                  size='small'
                  value={draft.request_id}
                  onChange={(value) => updateDraft('request_id', value)}
                  onEnterPress={handleSearch}
                  placeholder={t('Request ID')}
                  showClear
                />
                <Input
                  size='small'
                  value={draft.keyword}
                  onChange={(value) => updateDraft('keyword', value)}
                  onEnterPress={handleSearch}
                  placeholder={t('关键词')}
                  showClear
                />
              </div>
              <div className='flex justify-end gap-2'>
                <Button
                  size='small'
                  type='primary'
                  theme='solid'
                  icon={<Search size={14} />}
                  loading={groupsLoading}
                  onClick={handleSearch}
                >
                  {t('查询')}
                </Button>
                <Button size='small' onClick={handleReset}>
                  {t('重置')}
                </Button>
              </div>
            </div>
          </div>

          <div style={{ flex: 1, overflowY: 'auto' }}>{renderGroupList()}</div>

          {groupTotal > 0 && (
            <div
              style={{
                padding: '8px 12px',
                borderTop: '1px solid var(--semi-color-border)',
              }}
            >
              <Pagination
                currentPage={groupPage}
                pageSize={GROUP_PAGE_SIZE}
                total={groupTotal}
                size='small'
                showTotal={!isMobile}
                onPageChange={handleGroupPageChange}
              />
            </div>
          )}
        </Card>
      )}

      {(!isMobile || selectedError) && (
        <Card
          style={{ flex: 1, minWidth: 0, height: '100%' }}
          bodyStyle={{
            padding: 0,
            height: '100%',
            display: 'flex',
            flexDirection: 'column',
            overflow: 'hidden',
          }}
        >
          {renderDetailPanel()}
        </Card>
      )}

      <Modal
        title={hasBeenHandled ? t('再次标记完成') : t('标记完成')}
        visible={handleModalVisible}
        onCancel={closeHandleModal}
        onOk={handleMarkHandled}
        okText={hasBeenHandled ? t('再次标记完成') : t('标记完成')}
        cancelText={t('取消')}
        confirmLoading={handleSubmitting}
        maskClosable={!handleSubmitting}
        closable={!handleSubmitting}
        width={isMobile ? '100%' : 480}
      >
        <div className='flex flex-col gap-2'>
          <Text type='secondary' size='small'>
            {t('可填写本次处理备注（可选）')}
          </Text>
          <TextArea
            value={handleNote}
            onChange={setHandleNote}
            placeholder={t('可选备注')}
            autosize={{ minRows: 3, maxRows: 5 }}
            disabled={handleSubmitting}
          />
        </div>
      </Modal>
    </div>
  );
};

export default SupportErrorWorkbench;
