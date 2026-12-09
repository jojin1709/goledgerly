import React from 'react';
import { formatPaise } from '../lib/money';
import type { Paise } from '../types/api';

interface CurrencyProps {
  paise: Paise;
  className?: string;
}

export const Currency: React.FC<CurrencyProps> = ({ paise, className = '' }) => {
  return <span className={`font-mono-tabular ${className}`}>{formatPaise(paise)}</span>;
};
