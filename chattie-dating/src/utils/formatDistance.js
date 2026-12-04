export function formatDistance(distanceKm) {
  if (distanceKm === null || distanceKm === undefined || distanceKm === '') return null;
  const distance = Number(distanceKm);
  if (!Number.isFinite(distance) || distance < 0 || distance >= 9999) return null;
  if (distance < 1) return `${Math.round(distance * 1000)} m`;
  return `${distance.toFixed(1)} km`;
}
