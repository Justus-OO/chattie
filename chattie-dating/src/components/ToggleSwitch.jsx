import React from 'react';
import { useI18n } from '../i18n';

export default function ToggleSwitch({ enabled, onChange, label, disabled = false, className = '' }) {
  const { t } = useI18n();

  return (
    <button
      type="button"
      role="switch"
      aria-checked={Boolean(enabled)}
      aria-label={label || 'Setting'}
      disabled={disabled}
      onClick={onChange}
      className={`relative inline-flex h-7 w-14 shrink-0 items-center border-2 transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--accent)] disabled:cursor-not-allowed disabled:opacity-50 ${
        enabled ? 'border-[color:var(--accent)] bg-[color:var(--accent)]' : 'border-zinc-500 bg-zinc-900'
      } ${className}`}
    >
      <span
        aria-hidden="true"
        className={`absolute left-1 text-[8px] font-black uppercase tracking-wide text-[color:var(--text-on-accent)] transition-opacity ${
          enabled ? 'opacity-100' : 'opacity-0'
        }`}
      >
        {t('coreUiOn')}
      </span>
      <span
        aria-hidden="true"
        className={`absolute right-1 text-[8px] font-black uppercase tracking-wide text-zinc-300 transition-opacity ${
          enabled ? 'opacity-0' : 'opacity-100'
        }`}
      >
        {t('coreUiOff')}
      </span>
      <span
        aria-hidden="true"
        className={`absolute left-1 h-4 w-4 bg-white shadow-sm transition-transform ${
          enabled ? 'translate-x-7' : 'translate-x-0'
        }`}
      />
    </button>
  );
}
