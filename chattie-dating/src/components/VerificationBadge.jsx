import React from 'react';
import { BadgeCheck } from 'lucide-react';
import { useI18n } from '../i18n';

export default function VerificationBadge({ verified, premium = false, className = '' }) {
  const { t } = useI18n();
  if (!verified) return null;

  const color = premium ? 'text-amber-400' : 'text-blue-500';
  return (
    <BadgeCheck
      role="img"
      aria-label={t('verifiedProfile')}
      title={t('verifiedProfile')}
      className={`shrink-0 ${color} ${className}`}
    />
  );
}
