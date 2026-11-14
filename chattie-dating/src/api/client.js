// src/api/client.js
import axios from 'axios';
import { useAppStore } from '../store/useAppStore';
import { API_BASE_URL } from '../config/backend';

export const apiClient = axios.create({
  baseURL: API_BASE_URL,
  headers: {
    'Content-Type': 'application/json',
  },
});

const apiOrigin = new URL(API_BASE_URL).origin;

export const normalizeMediaUrl = (value) => {
  if (typeof value !== 'string') return value;
  try {
    const url = new URL(value, apiOrigin);
    const isLegacyLocalUpload = url.hostname === 'localhost'
      && url.port === '8080'
      && url.pathname.startsWith('/uploads/');
    const isRelativeUpload = value.startsWith('/uploads/');
    if (isLegacyLocalUpload || isRelativeUpload) {
      return `${apiOrigin}${url.pathname}${url.search}${url.hash}`;
    }
  } catch (error) {
    console.warn('Could not normalize a legacy media URL:', error);
  }
  return value;
};

const normalizeLegacyUploadUrls = (value) => {
  if (Array.isArray(value)) return value.map(normalizeLegacyUploadUrls);
  if (value && typeof value === 'object') {
    const prototype = Object.getPrototypeOf(value);
    if (prototype !== Object.prototype && prototype !== null) return value;
    return Object.fromEntries(
      Object.entries(value).map(([key, item]) => [key, normalizeLegacyUploadUrls(item)])
    );
  }
  return normalizeMediaUrl(value);
};

// REQUEST INTERCEPTOR
apiClient.interceptors.request.use(
  (config) => {
    // 1. Try getting token from Zustand store
    const appState = useAppStore.getState();
    let token = appState.token;
    const language = appState.userPreferences?.language || 'en';
    config.headers['Accept-Language'] = language;

    // 2. Fallback: If Zustand doesn't have it yet, check localStorage directly
    if (!token) {
      try {
        const storedData = localStorage.getItem('chattie-session-storage');
        if (storedData) {
          const parsed = JSON.parse(storedData);
          token = parsed?.state?.token || '';
        }
      } catch (err) {
        console.error("Error reading token from storage fallback:", err);
      }
    }

    if (token) {
      const cleanToken = token.startsWith('Bearer ') ? token.slice(7) : token;
      config.headers.Authorization = `Bearer ${cleanToken}`;
    }

    return config;
  },
  (error) => {
    return Promise.reject(error);
  }
);

// RESPONSE INTERCEPTOR
apiClient.interceptors.response.use(
  (response) => {
    response.data = normalizeLegacyUploadUrls(response.data);
    return response;
  },
  (error) => {
    if (error.response && error.response.status === 401) {
      const requestPath = error.config?.url || '';
      const isPublicAuthRequest = [
        '/auth/login',
        '/auth/login/verify',
        '/auth/password-reset/request',
        '/auth/password-reset/complete',
        '/auth/register',
        '/auth/google',
        '/auth/apple',
      ].some(path => requestPath === path || requestPath.startsWith(`${path}?`));
      if (!isPublicAuthRequest) {
        console.error('Session expired. Logging out.');
        useAppStore.getState().logout();
        window.location.href = '/login';
      }
    }
    return Promise.reject(error);
  }
);