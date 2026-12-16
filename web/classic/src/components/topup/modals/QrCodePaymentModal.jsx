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
import { Modal, Typography, Button } from '@douyinfe/semi-ui';
import { QRCodeSVG } from 'qrcode.react';
import { SiAlipay, SiWechat } from 'react-icons/si';
import { useIsMobile } from '../../../hooks/common/useIsMobile';

const { Text } = Typography;

const QrCodePaymentModal = ({
  t,
  open,
  onClose,
  qrcode,
  amountText,
  paymentMethod,
}) => {
  const isMobile = useIsMobile();
  const isAlipay = paymentMethod?.type === 'alipay';
  const title = isAlipay ? t('支付宝扫码支付') : t('微信扫码支付');
  const mobileHint = isAlipay
    ? t('手机端用户请截图此二维码保存到手机打开支付宝扫相册二维码支付')
    : t('手机端用户请截图此二维码保存到手机打开微信扫相册二维码支付');
  const desktopHint = isAlipay
    ? t('请使用支付宝扫一扫完成支付')
    : t('请使用微信扫一扫完成支付');

  return (
    <Modal
      title={
        <div className='flex items-center'>
          {isAlipay ? (
            <SiAlipay className='mr-2' size={18} color='#1677FF' />
          ) : (
            <SiWechat className='mr-2' size={18} color='#07C160' />
          )}
          {title}
        </div>
      }
      visible={open}
      onCancel={onClose}
      maskClosable={false}
      size='small'
      centered
      footer={
        <Button theme='solid' type='primary' onClick={onClose}>
          {t('关闭')}
        </Button>
      }
    >
      <div className='flex flex-col items-center gap-3'>
        <Text type='secondary' style={{ textAlign: 'center' }}>
          {isMobile ? mobileHint : desktopHint}
        </Text>
        <div
          style={{
            background: '#fff',
            padding: 16,
            borderRadius: 12,
            colorScheme: 'light',
          }}
        >
          {qrcode ? (
            <QRCodeSVG
              value={qrcode}
              size={220}
              level='M'
              marginSize={2}
              fgColor='#000000'
              bgColor='#FFFFFF'
            />
          ) : (
            <Text type='danger'>{t('二维码获取失败，请关闭后重试')}</Text>
          )}
        </div>
        {amountText ? (
          <div className='flex items-center gap-2'>
            <Text strong>{t('实付金额')}：</Text>
            <Text strong style={{ color: 'var(--semi-color-danger)' }}>
              {amountText}
            </Text>
          </div>
        ) : null}
        <Text type='secondary' style={{ textAlign: 'center', fontSize: 12 }}>
          {t('支付成功后额度将自动到账，也可稍后在充值记录中查看。')}
        </Text>
      </div>
    </Modal>
  );
};

export default QrCodePaymentModal;
