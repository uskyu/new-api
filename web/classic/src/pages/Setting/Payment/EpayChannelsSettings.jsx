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

import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Banner,
  Button,
  Card,
  Col,
  Divider,
  Form,
  Input,
  Row,
  Spin,
  Switch,
  Typography,
} from '@douyinfe/semi-ui';
import { API, showError, showSuccess } from '../../../helpers';
import { useTranslation } from 'react-i18next';
import { Info, KeyRound, ShieldCheck } from 'lucide-react';

const { Text } = Typography;

const CHANNEL_IDS = ['A', 'B'];

const createEmptyChannel = (id) => ({
  id,
  name: '',
  address: '',
  pid: '',
  key: '',
  keySet: false,
  methods: {},
});

const normalizeMethods = (methods) => {
  if (!methods || typeof methods !== 'object' || Array.isArray(methods)) {
    return {};
  }
  const result = {};
  Object.keys(methods).forEach((type) => {
    const cfg = methods[type] || {};
    result[type] = {
      enabled: Boolean(cfg.enabled),
      qrcode_wrap: Boolean(cfg.qrcode_wrap),
      name: typeof cfg.name === 'string' ? cfg.name : '',
    };
  });
  return result;
};

const normalizeChannels = (serverChannels) => {
  const list = Array.isArray(serverChannels) ? serverChannels : [];
  return CHANNEL_IDS.map((id) => {
    const matched = list.find((channel) => channel?.id === id);
    return {
      id,
      name: matched?.name || '',
      address: matched?.address || '',
      pid: matched?.pid || '',
      key: '',
      keySet: Boolean(matched?.key_set),
      methods: normalizeMethods(matched?.methods),
    };
  });
};

const toFormValues = (channels) => {
  const values = {};
  channels.forEach((channel) => {
    values[`${channel.id}_name`] = channel.name;
    values[`${channel.id}_address`] = channel.address;
    values[`${channel.id}_pid`] = channel.pid;
    values[`${channel.id}_key`] = channel.key;
  });
  return values;
};

const isValidHttpAddress = (value) => {
  const trimmed = (value || '').trim();
  if (!trimmed) {
    return true;
  }
  try {
    const url = new URL(trimmed);
    return url.protocol === 'http:' || url.protocol === 'https:';
  } catch (error) {
    return false;
  }
};

export default function EpayChannelsSettings(props) {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [channels, setChannels] = useState(() =>
    CHANNEL_IDS.map((id) => createEmptyChannel(id)),
  );
  const [payMethods, setPayMethods] = useState([]);
  const [formValues, setFormValues] = useState({});
  const formApiRef = useRef(null);

  const channelLabel = (channel) =>
    channel.name?.trim() || (channel.id === 'A' ? t('通道 A') : t('通道 B'));

  const applyServerData = (data) => {
    const nextChannels = normalizeChannels(data?.channels);
    setChannels(nextChannels);
    setPayMethods(Array.isArray(data?.pay_methods) ? data.pay_methods : []);
    const nextFormValues = toFormValues(nextChannels);
    setFormValues(nextFormValues);
    formApiRef.current?.setValues(nextFormValues);
  };

  const loadChannels = async () => {
    setLoading(true);
    try {
      const res = await API.get('/api/option/epay_channels', {
        skipErrorHandler: true,
      });
      if (res.data?.success) {
        applyServerData(res.data.data);
      } else {
        showError(res.data?.message || t('通道配置加载失败'));
      }
    } catch (error) {
      showError(
        error?.response?.data?.message ||
          error?.message ||
          t('通道配置加载失败'),
      );
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadChannels();
  }, []);

  const displayMethods = useMemo(() => {
    const result = [];
    const seen = new Set();
    (payMethods || []).forEach((method) => {
      if (!method?.type || seen.has(method.type)) {
        return;
      }
      seen.add(method.type);
      result.push({
        type: method.type,
        name: method.name || method.type,
        min_topup: method.min_topup,
      });
    });
    channels.forEach((channel) => {
      Object.keys(channel.methods || {}).forEach((type) => {
        if (seen.has(type)) {
          return;
        }
        seen.add(type);
        result.push({ type, name: type, min_topup: '' });
      });
    });
    return result;
  }, [payMethods, channels]);

  const methodEnabled = (channel, type) =>
    Boolean(channel.methods?.[type]?.enabled);

  const duplicateTypes = useMemo(() => {
    const channelA = channels.find((channel) => channel.id === 'A');
    const channelB = channels.find((channel) => channel.id === 'B');
    if (!channelA || !channelB) {
      return new Set();
    }
    const types = new Set();
    Object.keys(channelA.methods || {}).forEach((type) => {
      if (
        channelA.methods[type]?.enabled &&
        channelB.methods?.[type]?.enabled
      ) {
        types.add(type);
      }
    });
    return types;
  }, [channels]);

  const channelHasEnabledMethod = (channel) =>
    Object.values(channel.methods || {}).some((cfg) => cfg?.enabled);

  const updateMethod = (channelId, type, patch) => {
    setChannels((prev) =>
      prev.map((channel) => {
        if (channel.id !== channelId) {
          return channel;
        }
        const previous = channel.methods?.[type] || {
          enabled: false,
          qrcode_wrap: false,
        };
        return {
          ...channel,
          methods: {
            ...channel.methods,
            [type]: { ...previous, ...patch },
          },
        };
      }),
    );
  };

  const collectChannels = () =>
    channels.map((channel) => ({
      id: channel.id,
      name: (formValues[`${channel.id}_name`] ?? channel.name ?? '').trim(),
      address: (
        formValues[`${channel.id}_address`] ??
        channel.address ??
        ''
      ).trim(),
      pid: (formValues[`${channel.id}_pid`] ?? channel.pid ?? '').trim(),
      key: (formValues[`${channel.id}_key`] ?? channel.key ?? '').trim(),
      methods: channel.methods || {},
    }));

  const validate = (payload) => {
    for (const channel of payload) {
      if (!isValidHttpAddress(channel.address)) {
        showError(
          t('通道 {{name}} 的支付地址必须是有效的 http 或 https 地址', {
            name: channel.name || channelLabel(channel),
          }),
        );
        return false;
      }
      const enabledMethods = Object.entries(channel.methods).filter(
        ([, cfg]) => cfg?.enabled,
      );
      if (enabledMethods.length === 0) {
        continue;
      }
      const savedKeySet = Boolean(
        channels.find((item) => item.id === channel.id)?.keySet,
      );
      if (!channel.address || !channel.pid || (!channel.key && !savedKeySet)) {
        showError(
          t(
            '通道 {{name}} 已启用支付方式，请先填写完整的支付地址、PID 和密钥',
            { name: channel.name || channelLabel(channel) },
          ),
        );
        return false;
      }
    }
    return true;
  };

  const handleSave = async () => {
    const payload = collectChannels();
    if (!validate(payload)) {
      return;
    }
    setSaving(true);
    try {
      const res = await API.put(
        '/api/option/epay_channels',
        { channels: payload },
        { skipErrorHandler: true },
      );
      if (res.data?.success) {
        applyServerData(res.data.data);
        showSuccess(t('通道配置已保存'));
      } else {
        showError(res.data?.message || t('通道配置保存失败'));
      }
    } catch (error) {
      showError(
        error?.response?.data?.message ||
          error?.message ||
          t('通道配置保存失败'),
      );
    } finally {
      setSaving(false);
    }
  };

  return (
    <Spin spinning={loading}>
      <Form
        initValues={formValues}
        onValueChange={setFormValues}
        getFormApi={(api) => (formApiRef.current = api)}
      >
        <Form.Section text={t('双通道配置')}>
          <Banner
            type='info'
            icon={<Info size={16} />}
            description={t(
              '每个支付方式只需在一个通道启用。两个通道都启用同一方式时，将由通道 A 优先提供。',
            )}
            closeIcon={null}
            style={{ marginBottom: 16 }}
          />
          <Row gutter={{ xs: 8, sm: 16, md: 24, lg: 24, xl: 24, xxl: 24 }}>
            {channels.map((channel) => {
              const hasEnabledMethod = channelHasEnabledMethod(channel);
              return (
                <Col key={channel.id} xs={24} sm={24} md={24} lg={12} xl={12}>
                  <Card
                    className='!rounded-xl'
                    bodyStyle={{ padding: 16 }}
                    style={{ height: '100%' }}
                  >
                    <div className='flex items-center justify-between gap-3'>
                      <div className='flex items-center gap-2'>
                        <ShieldCheck
                          size={18}
                          color='var(--semi-color-primary)'
                        />
                        <Text strong>{channelLabel(channel)}</Text>
                      </div>
                    </div>

                    <div className='mt-4 space-y-4'>
                      <Form.Input
                        field={`${channel.id}_name`}
                        label={t('通道名称')}
                        placeholder={t('例如：主通道')}
                      />
                      <Form.Input
                        field={`${channel.id}_address`}
                        label={t('支付地址')}
                        placeholder={t('例如：https://yourdomain.com')}
                      />
                      <Form.Input
                        field={`${channel.id}_pid`}
                        label={t('商户 ID')}
                        placeholder={t('例如：0001')}
                      />
                      <Form.Input
                        field={`${channel.id}_key`}
                        label={t('API 密钥')}
                        type='password'
                        placeholder={
                          channel.keySet ? t('留空表示不修改') : t('请输入密钥')
                        }
                        extraText={
                          <span className='flex items-center gap-1'>
                            <KeyRound size={12} />
                            {channel.keySet
                              ? `${t('已设置密钥')}，${t('留空表示不修改')}`
                              : t('未设置密钥')}
                          </span>
                        }
                      />
                    </div>

                    <Divider margin={16} />

                    <div className='space-y-3'>
                      <Text strong>{t('支付方式')}</Text>
                      {displayMethods.length === 0 ? (
                        <Text type='tertiary' size='small'>
                          {t('暂无可配置的支付方式')}
                        </Text>
                      ) : (
                        displayMethods.map((method) => {
                          const enabled = methodEnabled(channel, method.type);
                          const config = channel.methods?.[method.type] || {};
                          const duplicated =
                            channel.id === 'B' &&
                            duplicateTypes.has(method.type);
                          return (
                            <div
                              key={method.type}
                              className='rounded-lg p-3'
                              style={{
                                background: 'var(--semi-color-fill-0)',
                              }}
                            >
                              <div className='flex items-center justify-between gap-3'>
                                <div className='min-w-0'>
                                  <Text ellipsis={{ showTooltip: true }}>
                                    {method.name}
                                  </Text>
                                  {method.min_topup ? (
                                    <Text
                                      type='tertiary'
                                      size='small'
                                      style={{ marginLeft: 8 }}
                                    >
                                      {t('最低充值')} {String(method.min_topup)}
                                    </Text>
                                  ) : null}
                                </div>
                                <Switch
                                  checked={enabled}
                                  checkedText={t('开')}
                                  uncheckedText={t('关')}
                                  onChange={(checked) =>
                                    updateMethod(channel.id, method.type, {
                                      enabled: checked,
                                    })
                                  }
                                />
                              </div>
                              {enabled ? (
                                <div
                                  className='mt-3 space-y-3'
                                  style={{
                                    borderTop:
                                      '1px solid var(--semi-color-border)',
                                    paddingTop: 12,
                                  }}
                                >
                                  <div className='w-full'>
                                    <Text size='small'>
                                      {t('显示名称（可选）')}
                                    </Text>
                                    <Input
                                      size='small'
                                      value={config.name || ''}
                                      placeholder={t('默认显示：{{name}}', {
                                        name: method.name,
                                      })}
                                      onChange={(value) =>
                                        updateMethod(channel.id, method.type, {
                                          name: value,
                                        })
                                      }
                                      style={{ marginTop: 6 }}
                                    />
                                  </div>
                                  <div className='flex flex-wrap items-center justify-between gap-2'>
                                    <div className='min-w-0 flex-1'>
                                      <Text size='small'>
                                        {t('二维码包装')}
                                      </Text>
                                      <div>
                                        <Text type='tertiary' size='small'>
                                          {t(
                                            '开启后支付商返回二维码链接并由本站弹窗展示；关闭后跳转支付商收银台。支付宝是否可用取决于支付商 mapi 能力。',
                                          )}
                                        </Text>
                                      </div>
                                    </div>
                                    <Switch
                                      checked={Boolean(config.qrcode_wrap)}
                                      checkedText={t('开')}
                                      uncheckedText={t('关')}
                                      onChange={(checked) =>
                                        updateMethod(channel.id, method.type, {
                                          qrcode_wrap: checked,
                                        })
                                      }
                                    />
                                  </div>
                                </div>
                              ) : null}
                              {duplicated ? (
                                <div className='mt-2'>
                                  <Text type='warning' size='small'>
                                    {t('该方式将由通道 A 提供')}
                                  </Text>
                                </div>
                              ) : null}
                            </div>
                          );
                        })
                      )}
                      {!hasEnabledMethod ? (
                        <Banner
                          type='warning'
                          closeIcon={null}
                          description={t('未启用任何支付方式，此通道不会生效')}
                        />
                      ) : null}
                    </div>
                  </Card>
                </Col>
              );
            })}
          </Row>
          <Button
            theme='solid'
            type='primary'
            loading={saving}
            onClick={handleSave}
            style={{ marginTop: 16 }}
          >
            {t('保存通道配置')}
          </Button>
        </Form.Section>
      </Form>
    </Spin>
  );
}
