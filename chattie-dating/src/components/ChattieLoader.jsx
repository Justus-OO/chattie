import React, { useId } from 'react';
import './ChattieLoader.css';

export default function ChattieLoader({
  size = 84,
  label = 'Getting Chattie ready...',
  fullScreen = false,
}) {
  const gradientId = useId().replace(/[^a-zA-Z0-9_-]/g, '');
  const mainGradientId = `chattie-main-${gradientId}`;
  const replyGradientId = `chattie-reply-${gradientId}`;

  return (
    <div
      className={`chattie-loader${fullScreen ? ' chattie-loader--fullscreen' : ''}`}
      role="status"
      aria-live="polite"
      aria-label={label || 'Loading'}
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 200 200"
        width={size}
        height={size}
        aria-hidden="true"
      >
        <defs>
          <linearGradient id={mainGradientId} x1="15%" y1="15%" x2="85%" y2="85%">
            <stop offset="0%" stopColor="#14D484" />
            <stop offset="55%" stopColor="#0BA59E" />
            <stop offset="100%" stopColor="#1E6FD9" />
          </linearGradient>
          <linearGradient id={replyGradientId} x1="10%" y1="10%" x2="90%" y2="90%">
            <stop offset="0%" stopColor="#0FB996" />
            <stop offset="50%" stopColor="#1D75D8" />
            <stop offset="100%" stopColor="#3E47B8" />
          </linearGradient>
        </defs>
        <circle
          className="chattie-loader__ring"
          cx="100"
          cy="100"
          r="82"
          fill="none"
          stroke={`url(#${mainGradientId})`}
          strokeWidth="3.5"
          strokeLinecap="round"
          strokeDasharray="220 300"
          opacity="0.6"
        />
        <g className="chattie-loader__reply">
          <path
            d="M 118 88 A 36 36 0 0 1 153 124 A 36 36 0 0 1 144 148 L 148 161 L 135 156 A 36 36 0 0 1 92 146 A 48 48 0 0 0 118 88 Z"
            fill={`url(#${replyGradientId})`}
          />
        </g>
        <g className="chattie-loader__mark">
          <path
            d="M 128 63 A 12 12 0 0 1 107 75 A 22 22 0 1 0 107 105 A 12 12 0 0 1 128 117 A 46 46 0 0 1 65 130 L 47 136 L 53 118 A 46 46 0 1 1 128 63 Z"
            fill={`url(#${mainGradientId})`}
          />
        </g>
        <path
          className="chattie-loader__sparkle chattie-loader__sparkle--first"
          d="M 145 45 Q 145 55 155 55 Q 145 55 145 65 Q 145 55 135 55 Q 145 55 145 45 Z"
          fill="#22D3EE"
        />
        <path
          className="chattie-loader__sparkle chattie-loader__sparkle--second"
          d="M 85 151 Q 85 159 93 159 Q 85 159 85 167 Q 85 159 77 159 Q 85 159 85 151 Z"
          fill="#1D4ED8"
        />
      </svg>
      {label && <span className="chattie-loader__label">{label}</span>}
    </div>
  );
}
