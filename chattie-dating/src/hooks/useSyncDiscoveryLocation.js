import { useEffect } from 'react';
import { toast } from 'sonner';
import { locationService } from '../api/location.service';
import { useAppStore } from '../store/useAppStore';
import { useI18n } from '../i18n';

export function useSyncDiscoveryLocation() {
  const userId = useAppStore((state) => state.user?.id);
  const { t } = useI18n();

  useEffect(() => {
    if (!userId || typeof navigator === 'undefined' || !navigator.geolocation) return;

    const storageKey = `chattie:discovery-location:${userId}`;
    try {
      if (sessionStorage.getItem(storageKey)) return;
      sessionStorage.setItem(storageKey, 'pending');
    } catch (error) {
      console.warn('Could not remember discovery location sync state.', error);
    }

    const markComplete = () => {
      try {
        sessionStorage.setItem(storageKey, 'complete');
      } catch (error) {
        console.warn('Could not save discovery location sync state.', error);
      }
    };
    const markFailed = () => {
      try {
        sessionStorage.removeItem(storageKey);
      } catch (error) {
        console.warn('Could not clear discovery location sync state.', error);
      }
    };

    navigator.geolocation.getCurrentPosition(
      async ({ coords }) => {
        try {
          const location = await locationService.updateCurrentLocation({
            latitude: coords.latitude,
            longitude: coords.longitude,
          });
          if (location.language_auto && location.language) {
            useAppStore.getState().updatePreferences({
              language: location.language,
              languageManuallySelected: false,
            });
          }
          markComplete();
        } catch (error) {
          markFailed();
          console.error('Could not sync the current discovery location:', error);
          toast.error(error.response?.data?.error || t('locationUnavailable'));
        }
      },
      (error) => {
        if (error.code === 1) markComplete();
        else markFailed();
        toast.error(t('locationUnavailable'));
      },
      { enableHighAccuracy: true, timeout: 10000, maximumAge: 60000 }
    );
  }, [t, userId]);
}
