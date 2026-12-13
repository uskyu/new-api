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

import { timestamp2string } from '../../../helpers';

export const formatRiskTimestamp = (value) => {
  if (value === null || value === undefined || value === '' || value === 0) {
    return '-';
  }
  if (typeof value === 'number') {
    return timestamp2string(value);
  }
  if (/^\d+$/.test(String(value))) {
    const numeric = Number(value);
    if (numeric > 1000000000000) {
      return timestamp2string(numeric / 1000);
    }
    return timestamp2string(numeric);
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return String(value);
  }
  return timestamp2string(date.getTime() / 1000);
};
