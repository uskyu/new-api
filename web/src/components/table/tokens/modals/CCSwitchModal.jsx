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
import React, { useState, useEffect, useMemo, useRef } from 'react';
import {
  Modal,
  RadioGroup,
  Radio,
  Select,
  Input,
  Button,
  Toast,
  Typography,
} from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { selectFilter, copy } from '../../../../helpers';

const APP_CONFIGS = {
  claude: {
    label: 'Claude',
    defaultName: 'My Claude',
    modelFields: [
      { key: 'model', label: '主模型' },
      { key: 'haikuModel', label: 'Haiku 模型' },
      { key: 'sonnetModel', label: 'Sonnet 模型' },
      { key: 'opusModel', label: 'Opus 模型' },
    ],
  },
  codex: {
    label: 'Codex',
    defaultName: 'My Codex',
    modelFields: [{ key: 'model', label: '主模型' }],
  },
  gemini: {
    label: 'Gemini',
    defaultName: 'My Gemini',
    modelFields: [{ key: 'model', label: '主模型' }],
  },
};

function getServerAddress() {
  try {
    const raw = localStorage.getItem('status');
    if (raw) {
      const status = JSON.parse(raw);
      if (status.server_address) return status.server_address;
    }
  } catch (_) {}
  return window.location.origin;
}

function buildCCSwitchURL(app, name, models, apiKey) {
  const serverAddress = getServerAddress();
  const endpoint = app === 'codex' ? serverAddress + '/v1' : serverAddress;
  const params = new URLSearchParams();
  params.set('resource', 'provider');
  params.set('app', app);
  params.set('name', name);
  params.set('endpoint', endpoint);
  params.set('apiKey', apiKey);
  for (const [k, v] of Object.entries(models)) {
    if (v) params.set(k, v);
  }
  params.set('homepage', serverAddress);
  params.set('enabled', 'true');
  return `ccswitch://v1/import?${params.toString()}`;
}

export default function CCSwitchModal({
  visible,
  onClose,
  tokenKey,
  modelOptions,
}) {
  const { t } = useTranslation();
  const [app, setApp] = useState('claude');
  const [name, setName] = useState(APP_CONFIGS.claude.defaultName);
  const [models, setModels] = useState({});
  const installCheckTimerRef = useRef(null);

  const currentConfig = APP_CONFIGS[app];

  useEffect(() => {
    if (visible) {
      setModels(modelOptions[0]?.value ? { model: modelOptions[0].value } : {});
      setApp('claude');
      setName(APP_CONFIGS.claude.defaultName);
    }
  }, [visible]);

  // Prefill once the model list arrives, without overriding a user selection.
  useEffect(() => {
    if (visible && !models.model && modelOptions.length > 0) {
      setModels({ model: modelOptions[0].value });
    }
  }, [visible, models.model, modelOptions]);

  useEffect(() => {
    return () => {
      if (installCheckTimerRef.current) {
        window.clearTimeout(installCheckTimerRef.current);
      }
    };
  }, []);

  const handleAppChange = (val) => {
    setApp(val);
    setName(APP_CONFIGS[val].defaultName);
    setModels(modelOptions[0]?.value ? { model: modelOptions[0].value } : {});
  };

  const handleModelChange = (field, value) => {
    setModels((prev) => ({ ...prev, [field]: value }));
  };

  const buildCurrentUrl = () => {
    const apiKey = tokenKey?.startsWith('sk-') ? tokenKey : `sk-${tokenKey}`;
    return buildCCSwitchURL(app, name, models, apiKey);
  };

  const copyImportLink = async () => {
    if (!models.model) {
      Toast.warning(t('请选择主模型'));
      return;
    }
    const copied = await copy(buildCurrentUrl());
    if (copied) {
      Toast.success(t('导入链接已复制，可粘贴到浏览器地址栏打开'));
    } else {
      Toast.error(t('复制失败，请手动复制'));
    }
  };

  const handleSubmit = () => {
    if (!models.model) {
      Toast.warning(t('请选择主模型'));
      return;
    }
    const url = buildCurrentUrl();
    try {
      // Anchor navigation is more reliable than window.open for custom
      // protocol handlers in browser and webview environments.
      const anchor = document.createElement('a');
      anchor.href = url;
      anchor.target = '_self';
      anchor.rel = 'noopener noreferrer';
      anchor.style.display = 'none';
      document.body.appendChild(anchor);
      anchor.click();
      document.body.removeChild(anchor);
    } catch (error) {
      try {
        window.open(url, '_self');
      } catch (fallbackError) {
        Toast.error(
          t('未能自动唤起 CC Switch。请确认已安装，或复制导入链接后手动打开。'),
        );
        return;
      }
    }
    onClose();
    if (installCheckTimerRef.current) {
      window.clearTimeout(installCheckTimerRef.current);
    }
    installCheckTimerRef.current = window.setTimeout(() => {
      installCheckTimerRef.current = null;
      if (document.hasFocus()) {
        Toast.warning(
          t('未能自动唤起 CC Switch。请确认已安装，或复制导入链接后手动打开。'),
        );
      }
    }, 1500);
  };

  const fieldLabelStyle = useMemo(
    () => ({
      marginBottom: 4,
      fontSize: 13,
      color: 'var(--semi-color-text-1)',
    }),
    [],
  );

  return (
    <Modal
      title={t('导入到 CC Switch')}
      visible={visible}
      onCancel={onClose}
      onOk={handleSubmit}
      okText={t('打开 CC Switch')}
      cancelText={t('取消')}
      maskClosable={false}
      width={480}
    >
      <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
        <div
          style={{
            padding: '8px 12px',
            borderRadius: 'var(--semi-border-radius-small)',
            backgroundColor: 'var(--semi-color-fill-0)',
            fontSize: 13,
            lineHeight: 1.6,
            color: 'var(--semi-color-text-1)',
          }}
        >
          {t('需要先安装 CC Switch，导入时会尝试自动唤起。')}
          <a
            href='https://github.com/farion1231/cc-switch/releases'
            target='_blank'
            rel='noreferrer'
            style={{ marginLeft: 8, color: 'var(--semi-color-link)' }}
          >
            {t('下载 CC Switch')}
          </a>
        </div>

        <div>
          <div style={fieldLabelStyle}>{t('应用')}</div>
          <RadioGroup
            type='button'
            value={app}
            onChange={(e) => handleAppChange(e.target.value)}
            style={{ width: '100%' }}
          >
            {Object.entries(APP_CONFIGS).map(([key, cfg]) => (
              <Radio key={key} value={key}>
                {cfg.label}
              </Radio>
            ))}
          </RadioGroup>
        </div>

        <div>
          <div style={fieldLabelStyle}>{t('名称')}</div>
          <Input
            value={name}
            onChange={setName}
            placeholder={currentConfig.defaultName}
          />
        </div>

        {currentConfig.modelFields.map((field) => (
          <div key={field.key}>
            <div style={fieldLabelStyle}>
              {t(field.label)}
              {field.key === 'model' && (
                <Typography.Text type='danger'> *</Typography.Text>
              )}
            </div>
            <Select
              placeholder={t('请选择模型')}
              optionList={modelOptions}
              value={models[field.key] || undefined}
              onChange={(val) => handleModelChange(field.key, val)}
              filter={selectFilter}
              style={{ width: '100%' }}
              showClear
              searchable
              emptyContent={t('暂无数据')}
            />
          </div>
        ))}

        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            flexWrap: 'wrap',
            gap: 8,
            fontSize: 12,
            lineHeight: 1.6,
            color: 'var(--semi-color-text-2)',
          }}
        >
          <span>
            {t(
              '浏览器没有自动打开时，可先复制导入链接，再粘贴到浏览器地址栏打开。',
            )}
          </span>
          <Button size='small' type='tertiary' onClick={copyImportLink}>
            {t('复制导入链接')}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
