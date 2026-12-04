export function normalizeSubscriptionPlan(plan) {
  const normalized = String(plan || '').trim().toUpperCase();
  if (normalized === 'VIP') return 'ULTRA';
  if (normalized === 'PREMIUM' || normalized === 'ULTRA') return normalized;
  return 'BASIC';
}
