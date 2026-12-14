/*
Copyright (C) 2023-2026 QuantumNous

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
import { QRCodeSVG } from 'qrcode.react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Dialog } from '@/components/dialog'
import { formatCurrency, getPaymentIcon } from '../../lib'
import type {
  EpayQrPaymentData,
  PaymentMethod,
} from '../../types'

interface EpayQrCodeDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  payment: EpayQrPaymentData | null
  amount: number
  paymentMethod?: PaymentMethod
}

export function EpayQrCodeDialog({
  open,
  onOpenChange,
  payment,
  amount,
  paymentMethod,
}: EpayQrCodeDialogProps) {
  const { t } = useTranslation()

  if (!payment) return null

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('WeChat QR Code Payment')}
      description={t('Scan the QR code with WeChat to complete your payment')}
      contentClassName='max-sm:w-[calc(100vw-1.5rem)] sm:max-w-sm'
      bodyClassName='space-y-4'
      footer={
        <Button
          variant='outline'
          className='w-full sm:w-auto'
          onClick={() => onOpenChange(false)}
        >
          {t('Close')}
        </Button>
      }
    >
      <div className='flex items-center justify-between rounded-lg border px-4 py-3'>
        <span className='text-muted-foreground text-sm'>{t('You Pay')}</span>
        <span className='text-xl font-semibold'>{formatCurrency(amount)}</span>
      </div>

      <div className='flex flex-col items-center gap-3 rounded-lg bg-white p-4'>
        <QRCodeSVG
          value={payment.qrcode}
          size={220}
          level='M'
          marginSize={2}
          className='h-auto max-w-full'
        />
        {paymentMethod && (
          <div className='flex items-center gap-2 text-sm text-slate-600'>
            {getPaymentIcon(
              paymentMethod.type,
              'h-4 w-4',
              paymentMethod.icon,
              paymentMethod.name
            )}
            <span>{paymentMethod.name}</span>
          </div>
        )}
      </div>

      <p className='text-muted-foreground text-center text-sm'>
        {t(
          'After payment succeeds, the balance will be credited automatically. You can also check the top-up history later.'
        )}
      </p>
    </Dialog>
  )
}
