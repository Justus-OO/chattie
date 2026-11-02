export default function ChattieBrand({
  showName = false,
  className = '',
  iconClassName = 'h-9 w-9',
  nameClassName = 'text-xl font-extrabold tracking-tight',
}) {
  return (
    <span className={`inline-flex items-center gap-3 ${className}`.trim()}>
      <img src="/chattie.svg" alt="" aria-hidden="true" className={`shrink-0 object-contain ${iconClassName}`} />
      {showName && <span className={nameClassName}>Chattie</span>}
    </span>
  );
}
