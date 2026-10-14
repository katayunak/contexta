export function Logo({ size = 24 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <rect width="24" height="24" rx="6" fill="#4F46E5" />
      <path d="M9.6 8.9 14.7 11.3M9.6 15.6 14.7 13.2" stroke="#fff" strokeWidth="1.6" strokeLinecap="round" />
      <circle cx="7.6" cy="8" r="2.3" fill="#fff" />
      <circle cx="16.6" cy="12.2" r="2.3" fill="#fff" />
      <circle cx="7.6" cy="16.5" r="2.3" fill="#fff" />
    </svg>
  );
}
