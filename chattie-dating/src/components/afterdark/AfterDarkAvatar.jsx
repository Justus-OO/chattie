import React, { useEffect, useState } from 'react';

export default function AfterDarkAvatar({
  src,
  name,
  className = '',
  imageClassName = '',
  fallbackClassName = 'text-xs',
}) {
  const imageSrc = typeof src === 'string' ? src.trim() : '';
  const [imageFailed, setImageFailed] = useState(false);

  useEffect(() => {
    setImageFailed(false);
  }, [imageSrc]);

  const initials = (name || '?')
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map(part => part[0])
    .join('')
    .toUpperCase() || '?';

  return (
    <span
      className={`relative inline-flex shrink-0 items-center justify-center overflow-hidden bg-zinc-900 text-center text-white ${className}`}
      role={!imageSrc || imageFailed ? 'img' : undefined}
      aria-label={!imageSrc || imageFailed ? `${name || 'User'} profile picture` : undefined}
    >
      {imageSrc && !imageFailed ? (
        <img
          src={imageSrc}
          alt={name ? `${name} profile picture` : ''}
          className={`h-full w-full object-cover ${imageClassName}`}
          onError={() => setImageFailed(true)}
        />
      ) : (
        <span aria-hidden="true" className={`font-black ${fallbackClassName}`}>
          {initials}
        </span>
      )}
    </span>
  );
}
