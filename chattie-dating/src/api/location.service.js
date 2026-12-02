import { apiClient } from './client';

export const locationService = {
  getNearestCity: async (latitude, longitude) => {
    const response = await apiClient.get('/locations/nearest-city', {
      params: { latitude, longitude },
    });
    return response.data;
  },

  updateCurrentLocation: async ({ latitude, longitude }) => {
    const response = await apiClient.post('/locations/me', { latitude, longitude });
    return response.data;
  },

  searchCities: async (query) => {
    const response = await apiClient.get('/admin/locations/cities', {
      params: { q: query, limit: 30 },
    });
    return response.data;
  },
};
