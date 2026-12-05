import React, { lazy as reactLazy, Suspense, useEffect, useRef, useState } from 'react';
import { BrowserRouter as Router, Routes, Route, Navigate, NavLink, useLocation, useParams, useNavigate } from 'react-router-dom';
import { toast, Toaster } from 'sonner';
import { Globe, SunMedium, Moon, MoreHorizontal, X } from 'lucide-react';
import { useAppStore } from './store/useAppStore';
import { useI18n } from './i18n';
import { settingsService } from './api/settings.service';
import { WEBSOCKET_URL } from './config/backend';
import { playNotificationSound } from './utils/sounds';
import { DialogProvider } from './components/modals/DialogProvider';
import SeoMetadata from './components/SeoMetadata';
import ChattieLoader from './components/ChattieLoader';

// Layout & Security
import ProtectedRoute from './components/ProtectedRoute';
import LanguageModal from './components/modals/LanguageModal';

const lazy = (loadModule) => reactLazy(() => loadModule().catch((error) => {
  const failedUrl = error instanceof Error
    ? error.message.match(/https?:\/\/[^\s]+/)?.[0]
    : null;
  const reloadKey = `chattie:chunk-reload:${failedUrl || window.location.pathname}`;
  try {
    if (sessionStorage.getItem(reloadKey)) throw error;
    sessionStorage.setItem(reloadKey, '1');
  } catch (storageError) {
    if (storageError === error) throw error;
    console.error('Could not recover a failed application chunk.', storageError);
    throw error;
  }
  window.location.reload();
  return new Promise(() => {});
}));

const Login = lazy(() => import('./pages/auth/Login'));
const PublicHome = lazy(() => import('./pages/PublicHome'));
const ConversationGuide = lazy(() => import('./pages/ConversationGuide'));
const ForgotPassword = lazy(() => import('./pages/auth/ForgotPassword'));
const Register = lazy(() => import('./pages/auth/Register'));
const Onboarding = lazy(() => import('./pages/auth/Onboarding'));
const AccountReview = lazy(() => import('./pages/AccountReview'));
const SwipeDeck = lazy(() => import('./pages/discovery/SwipeDeck'));
const GridBrowse = lazy(() => import('./pages/discovery/GridBrowse'));
const Likes = lazy(() => import('./pages/discovery/Likes'));
const RoomDirectory = lazy(() => import('./pages/chat/RoomDirectory'));
const LiveRoom = lazy(() => import('./pages/chat/LiveRoom'));
const PrivateInbox = lazy(() => import('./pages/chat/PrivateInbox'));
const MyProfile = lazy(() => import('./pages/profile/MyProfile'));
const UserSettings = lazy(() => import('./pages/profile/UserSettings'));
const PaymentMethods = lazy(() => import('./pages/profile/PaymentMethods'));
const Notifications = lazy(() => import('./components/NotificationModal'));
const PremiumUpgrade = lazy(() => import('./pages/monetization/PremiumUpgrade'));
const Guidelines = lazy(() => import('./pages/legal/Guidelines'));
const SupportPage = lazy(() => import('./pages/SupportPage'));
const ModelDashboard = lazy(() => import('./pages/model/ModelDashboard'));
const ModelChatQueue = lazy(() => import('./pages/model/ModelChatQueue'));
const ModelEarnings = lazy(() => import('./pages/model/ModelEarnings'));
const ModelSettings = lazy(() => import('./pages/model/ModelSettings'));
const AdminDashboard = lazy(() => import('./pages/admin/AdminDashboard'));
const AdminCreators = lazy(() => import('./pages/admin/AdminCreators'));
const AdminUsers = lazy(() => import('./pages/admin/AdminUsers'));
const AdminRoomManager = lazy(() => import('./pages/admin/AdminRoomManager'));
const AdminMediaVaults = lazy(() => import('./pages/admin/AdminMediaVaults'));
const AdminFinance = lazy(() => import('./pages/admin/AdminFinance'));
const AdminPayouts = lazy(() => import('./pages/admin/AdminPayouts'));
const AdminCreatorPayouts = lazy(() => import('./pages/admin/AdminCreatorPayouts'));
const AdminModerationQueue = lazy(() => import('./pages/admin/AdminModerationQueue'));
const AdminSettings = lazy(() => import('./pages/admin/AdminSettings'));
const AdminAfterDarkPosts = lazy(() => import('./pages/admin/AdminAfterDarkPosts'));
const AdminIdentityVerifications = lazy(() => import('./pages/admin/AdminIdentityVerifications'));
const AdminSupportInbox = lazy(() => import('./pages/admin/AdminSupportInbox'));
const AdminCreatorApplications = lazy(() => import('./pages/admin/AdminCreatorApplications'));
const AdminReports = lazy(() => import('./pages/admin/AdminReports'));
const AdminSystemInfo = lazy(() => import('./pages/admin/AdminSystemInfo'));
const AfterDarkFeed = lazy(() => import('./pages/afterdark/AfterDarkFeed'));
const AfterDarkChatHub = lazy(() => import('./pages/afterdark/AfterDarkChatHub'));
const AfterDarkDirectory = lazy(() => import('./pages/afterdark/AfterDarkDirectory'));
const AfterDarkMyChannel = lazy(() => import('./pages/afterdark/AfterDarkMyChannel'));
const AfterDarkSettings = lazy(() => import('./pages/afterdark/AfterDarkSettings'));
const AfterDarkWallet = lazy(() => import('./pages/afterdark/AfterDarkWallet'));
const AfterDarkCreatorProfile = lazy(() => import('./pages/afterdark/AfterDarkCreatorProfile'));
const MainLayout = lazy(() => import('./components/MainLayout'));
const ModelLayout = lazy(() => import('./components/model/ModelLayout'));
const AdminLayout = lazy(() => import('./components/admin/AdminLayout'));
const AfterDarkLayout = lazy(() => import('./components/afterdark/AfterDarkLayout'));

const RoutePage = ({ component: Component }) => {
  const { t } = useI18n();
  return (
    <Suspense fallback={<ChattieLoader fullScreen label={t('loadingPage')} />}>
      <Component />
    </Suspense>
  );
};

const AppNavigationBridge = () => {
  const navigate = useNavigate();

  useEffect(() => {
    const handleNavigation = (event) => {
      if (typeof event.detail === 'string' && event.detail.startsWith('/') && !event.detail.startsWith('//')) {
        navigate(event.detail);
      }
    };
    window.addEventListener('chattie:navigate', handleNavigation);
    return () => window.removeEventListener('chattie:navigate', handleNavigation);
  }, [navigate]);

  return null;
};

const DirectMessageRedirect = () => {
  const { userId } = useParams();
  return <Navigate to="/messages" replace state={{ selectedUserId: userId }} />;
};

const RouteRecovery = () => {
  const location = useLocation();

  useEffect(() => {
    const key = `chattie:scroll:${location.pathname}`;
    if (location.hash) return undefined;

    const scrollContainers = () => Array.from(document.querySelectorAll('.custom-scrollbar'))
      .filter(element => element.scrollHeight > element.clientHeight);

    const restore = () => {
      try {
        const saved = JSON.parse(sessionStorage.getItem(key) || 'null');
        window.scrollTo(0, saved?.windowY || 0);
        scrollContainers().forEach((element, index) => {
          element.scrollTop = saved?.containers?.[index] || 0;
        });
      } catch (error) {
        console.warn('Could not restore the page scroll position.', error);
      }
    };

    const save = () => {
      try {
        sessionStorage.setItem(key, JSON.stringify({
          windowY: window.scrollY,
          containers: scrollContainers().map(element => element.scrollTop),
        }));
      } catch (error) {
        console.warn('Could not save the page scroll position.', error);
      }
    };

    let saveTimer;
    const handleScroll = () => {
      window.clearTimeout(saveTimer);
      saveTimer = window.setTimeout(save, 150);
    };
    let restoreFrame;
    const firstRestoreFrame = window.requestAnimationFrame(() => {
      restoreFrame = window.requestAnimationFrame(restore);
    });
    const restoreTimer = window.setTimeout(restore, 250);
    document.addEventListener('scroll', handleScroll, { capture: true, passive: true });
    window.addEventListener('pagehide', save);

    return () => {
      window.cancelAnimationFrame(firstRestoreFrame);
      if (restoreFrame) window.cancelAnimationFrame(restoreFrame);
      window.clearTimeout(restoreTimer);
      window.clearTimeout(saveTimer);
      save();
      document.removeEventListener('scroll', handleScroll, true);
      window.removeEventListener('pagehide', save);
    };
  }, [location.pathname, location.hash]);

  return null;
};

export default function App() {
  const [isLanguageModalOpen, setIsLanguageModalOpen] = useState(false);
  const [areGlobalActionsOpen, setAreGlobalActionsOpen] = useState(false);
  const theme = useAppStore((state) => state.userPreferences.theme);
  const languageManuallySelected = useAppStore((state) => state.userPreferences.languageManuallySelected);
  const updatePreferences = useAppStore((state) => state.updatePreferences);
  const isAuthenticated = useAppStore((state) => state.isAuthenticated);
  const appToken = useAppStore((state) => state.token || '');
  const { locale, language, languages, setLanguage, t } = useI18n();
  const languagePreferenceSyncAttempted = useRef(false);
  const languageSelectionVersion = useRef(0);

  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    document.body.dataset.theme = theme;
    document.documentElement.style.colorScheme = theme;
    document.documentElement.lang = locale;
  }, [theme, locale]);

  useEffect(() => {
    if (!isAuthenticated || !appToken) return undefined;
    let active = true;
    let socket;
    let reconnectTimer;
    let reconnectAttempts = 0;
    const token = appToken.replace(/^Bearer\s+/, '');

    const scheduleReconnect = () => {
      if (!active) return;
      reconnectAttempts += 1;
      reconnectTimer = window.setTimeout(
        connect,
        Math.min(1000 * (2 ** Math.min(reconnectAttempts, 5)), 30000),
      );
    };

    function connect() {
      if (!active) return;
      const url = new URL(WEBSOCKET_URL);
      url.searchParams.set('token', token);
      try {
        socket = new WebSocket(url.toString());
      } catch (error) {
        console.warn('Could not connect to notification updates.', error);
        scheduleReconnect();
        return;
      }
      socket.onopen = () => { reconnectAttempts = 0; };
      socket.onmessage = event => {
        try {
          const incoming = JSON.parse(event.data);
          const notification = incoming?.data || incoming;
          const isMessageNotification = incoming?.type === 'notification';
          if (notification?.notification_id || (notification?.id && notification?.title) || isMessageNotification) {
            playNotificationSound();
            toast(notification.title || (isMessageNotification ? t('newMessages') : t('notifications')), {
              description: notification.message || notification.body || incoming.content || t('notifications'),
              duration: 8000,
              action: {
                label: t('coreUiOpen'),
                onClick: () => window.dispatchEvent(new CustomEvent('chattie:navigate', {
                  detail: notification.action_url || (isMessageNotification ? '/messages' : '/notifications'),
                })),
              },
            });
          }
        } catch (error) {
          console.error('Could not parse a notification event:', error);
        }
      };
      socket.onclose = () => {
        if (active) scheduleReconnect();
      };
      socket.onerror = () => socket?.close();
    }

    connect();
    return () => {
      active = false;
      window.clearTimeout(reconnectTimer);
      socket?.close(1000, 'Notification listener stopped');
    };
  }, [appToken, isAuthenticated, t]);

  useEffect(() => {
    const body = document.body;
    const scrollPositions = new WeakMap();
    let showTimer;
    const hasEditableFocus = () => {
      const activeElement = document.activeElement;
      return activeElement instanceof HTMLElement &&
        (activeElement.matches('input, textarea, select') || activeElement.isContentEditable);
    };
    const setActionsHidden = hidden => {
      if (hidden || hasEditableFocus()) body.dataset.globalActionsHidden = 'true';
      else delete body.dataset.globalActionsHidden;
    };
    const onScroll = event => {
      const target = event.target;
      if (!target || (typeof target !== 'object' && typeof target !== 'function')) return;
      const position = target === document || target === window
        ? window.scrollY
        : target.scrollTop;
      const previous = scrollPositions.get(target);
      if (typeof previous === 'number' && Math.abs(position - previous) > 2) {
        setActionsHidden(position > previous);
      }
      scrollPositions.set(target, position);
      window.clearTimeout(showTimer);
      showTimer = window.setTimeout(() => setActionsHidden(false), 1200);
    };
    const onFocusIn = event => {
      const target = event.target;
      if (target instanceof HTMLElement &&
        (target.matches('input, textarea, select') || target.isContentEditable)) {
        setActionsHidden(true);
      }
    };
    const onFocusOut = () => {
      window.requestAnimationFrame(() => setActionsHidden(false));
    };
    document.addEventListener('scroll', onScroll, { capture: true, passive: true });
    document.addEventListener('focusin', onFocusIn);
    document.addEventListener('focusout', onFocusOut);
    return () => {
      window.clearTimeout(showTimer);
      document.removeEventListener('scroll', onScroll, true);
      document.removeEventListener('focusin', onFocusIn);
      document.removeEventListener('focusout', onFocusOut);
      delete body.dataset.globalActionsHidden;
    };
  }, []);

  useEffect(() => {
    if (!isAuthenticated) {
      languagePreferenceSyncAttempted.current = false;
      return;
    }
    if (languagePreferenceSyncAttempted.current) return;

    languagePreferenceSyncAttempted.current = true;
    const selectionVersion = languageSelectionVersion.current;
    const localLanguage = language;

    settingsService.getLanguagePreference()
      .then(({ language: preferredLanguage, language_auto: languageAuto }) => {
        if (selectionVersion !== languageSelectionVersion.current) return;
        if (preferredLanguage) {
          setLanguage(preferredLanguage, { manual: !languageAuto });
          return;
        }
        if (languageManuallySelected) {
          return settingsService.updateLanguagePreference(localLanguage);
        }
      })
      .catch((error) => {
        console.error('Failed to load the account language preference:', error);
      });
  }, [isAuthenticated, language, languageManuallySelected, setLanguage]);

  const toggleTheme = () => {
    updatePreferences({ theme: theme === 'dark' ? 'light' : 'dark' });
  };

  const handleLanguageChange = async (nextLanguage) => {
    const selectionVersion = ++languageSelectionVersion.current;
    if (!isAuthenticated) {
      setLanguage(nextLanguage);
      return;
    }

    try {
      await settingsService.updateLanguagePreference(nextLanguage);
      if (selectionVersion === languageSelectionVersion.current) {
        setLanguage(nextLanguage);
      }
    } catch (error) {
      console.error('Failed to save the account language preference:', error);
      throw error;
    }
  };

  return (
    <DialogProvider>
    <Router>
      <SeoMetadata />
      <RouteRecovery />
      <AppNavigationBridge />
      <div className="app-global-actions" data-open={areGlobalActionsOpen}>
        <div className="app-global-actions__items" id="app-global-actions-items">
          {areGlobalActionsOpen && (
            <>
              <button type="button" onClick={() => { toggleTheme(); setAreGlobalActionsOpen(false); }} className="theme-toggle" aria-label={t('toggleTheme')}>
                {theme === 'dark' ? <SunMedium className="theme-toggle__icon" /> : <Moon className="theme-toggle__icon" />}
              </button>
              <button
                type="button"
                onClick={() => { setIsLanguageModalOpen(true); setAreGlobalActionsOpen(false); }}
                className="language-toggle"
                aria-label={t('selectLanguage')}
                title={t('selectLanguage')}
              >
                <Globe className="language-toggle__icon" />
              </button>
              <NavLink
                to="/afterdark"
                onClick={() => setAreGlobalActionsOpen(false)}
                aria-label={t('openAfterDark')}
                title={t('adultsOnlyBadge')}
                className={({ isActive }) => `app-global-actions__afterdark flex size-12 items-center justify-center border shadow-lg backdrop-blur transition-colors ${
                  isActive
                    ? 'border-amber-500 bg-amber-500 text-black'
                    : 'border-zinc-300 bg-white/90 text-zinc-700 hover:border-amber-500 hover:text-amber-600'
                }`}
              >
                <img src="/chattie.svg" alt="" aria-hidden="true" className="h-7 w-7 object-contain" />
                <span className="absolute -right-1 -top-1 border border-white bg-red-600 px-1 text-[8px] font-black leading-3 text-white">18+</span>
              </NavLink>
            </>
          )}
        </div>
        <button
          type="button"
          className="app-global-actions__toggle"
          onClick={() => setAreGlobalActionsOpen(open => !open)}
          aria-expanded={areGlobalActionsOpen}
          aria-controls="app-global-actions-items"
          aria-label={areGlobalActionsOpen ? t('closeQuickActions') : t('openQuickActions')}
          title={areGlobalActionsOpen ? t('closeQuickActions') : t('openQuickActions')}
        >
          {areGlobalActionsOpen ? <X className="h-5 w-5" /> : <MoreHorizontal className="h-5 w-5" />}
        </button>
      </div>
      <LanguageModal
        isOpen={isLanguageModalOpen}
        onClose={() => setIsLanguageModalOpen(false)}
        languages={languages}
        language={language}
        setLanguage={handleLanguageChange}
        title={t('selectLanguage')}
      />

      {/* Global Notifications - Theme aware */}
      <Toaster position="top-center" richColors theme={theme} toastOptions={{ className: 'theme-toast uppercase tracking-widest' }} />
      
      <Routes>
          {/* PUBLIC ROUTES */}
          <Route
            path="/"
            element={isAuthenticated ? <Navigate to="/rooms" replace /> : <RoutePage component={PublicHome} />}
          />
          <Route path="/guides/starting-conversations-online" element={<RoutePage component={ConversationGuide} />} />
          <Route path="/login" element={<RoutePage component={Login} />} />
          <Route path="/forgot-password" element={<RoutePage component={ForgotPassword} />} />
          <Route path="/register" element={<RoutePage component={Register} />} />
          <Route path="/onboarding" element={<RoutePage component={Onboarding} />} />

          {/* PROTECTED ROUTES (Requires Authentication) */}
          <Route element={<ProtectedRoute />}>
            <Route path="/account-review" element={<RoutePage component={AccountReview} />} />
            
            {/* ==========================================
                CLIENT INTERFACE 
                ========================================== */}
            <Route element={<ProtectedRoute allowedRoles={['client']} />}>
              <Route path="/" element={<RoutePage component={MainLayout} />}>
                {/* DISCOVERY */}
                <Route path="discover" element={<RoutePage component={SwipeDeck} />} />
                <Route path="browse" element={<RoutePage component={GridBrowse} />} />
                <Route path="likes" element={<RoutePage component={Likes} />} />
                
                {/* CHAT FACTORY */}
                <Route path="rooms" element={<RoutePage component={RoomDirectory} />} />
                <Route path="rooms/:roomId" element={<RoutePage component={LiveRoom} />} />
                <Route path="messages" element={<RoutePage component={PrivateInbox} />} />
                <Route path="messages/:userId" element={<RoutePage component={DirectMessageRedirect} />} />
                
                {/* PROFILE & SYSTEM */}
                <Route path="profile" element={<RoutePage component={MyProfile} />} />
                <Route path="settings" element={<RoutePage component={UserSettings} />} />
                <Route path="payment-methods" element={<RoutePage component={PaymentMethods} />} />
                <Route path="notifications" element={<RoutePage component={Notifications} />} />
                <Route path="upgrade" element={<RoutePage component={PremiumUpgrade} />} />
                <Route path="guidelines" element={<RoutePage component={Guidelines} />} />
                <Route path="support" element={<RoutePage component={SupportPage} />} />
              </Route>
            </Route>

            {/* ==========================================
                AFTER DARK INTERFACE (Explicit Creator Section)
                ========================================== */}
            <Route element={<ProtectedRoute allowedRoles={['client', 'model']} />}>
              <Route path="/afterdark" element={<RoutePage component={AfterDarkLayout} />}>
                <Route index element={<Navigate to="/afterdark/feed" replace />} />
                <Route path="feed" element={<RoutePage component={AfterDarkFeed} />} />
                <Route path="chats" element={<RoutePage component={AfterDarkChatHub} />} />
                <Route path="directory" element={<RoutePage component={AfterDarkDirectory} />} />
                <Route path="channel" element={<RoutePage component={AfterDarkMyChannel} />} />
                <Route path="settings" element={<RoutePage component={AfterDarkSettings} />} />
                <Route path="cprofile" element={<RoutePage component={AfterDarkSettings} />} />
                <Route path="cprofile/:id" element={<RoutePage component={AfterDarkCreatorProfile} />} />
                <Route path="wallet" element={<RoutePage component={AfterDarkWallet} />} />
                {/* Note: /afterdark/wallet and /afterdark/analytics would also go here if built out as separate pages */}
              </Route>
            </Route>

            {/* ==========================================
                CREATOR TERMINAL (MODEL INTERFACE)
                ========================================== */}
            <Route element={<ProtectedRoute allowedRoles={['model']} />}>
              <Route path="/model" element={<RoutePage component={ModelLayout} />}>
                <Route index element={<Navigate to="/model/dashboard" replace />} />
                <Route path="dashboard" element={<RoutePage component={ModelDashboard} />} />
                <Route path="queue" element={<RoutePage component={ModelChatQueue} />} />
                <Route path="earnings" element={<RoutePage component={ModelEarnings} />} />
                <Route path="settings" element={<RoutePage component={ModelSettings} />} />
              </Route>
            </Route>

            {/* ==========================================
                COMMAND CONTROL CENTER (ADMIN INTERFACE)
                ========================================== */}
            <Route element={<ProtectedRoute allowedRoles={['admin']} />}>
              <Route path="/admin" element={<RoutePage component={AdminLayout} />}>
                <Route index element={<Navigate to="/admin/dashboard" replace />} />
                
                {/* Overview */}
                <Route path="dashboard" element={<RoutePage component={AdminDashboard} />} />
                <Route path="system" element={<RoutePage component={AdminSystemInfo} />} />
                
                {/* Operators & Accounts */}
                <Route path="creators" element={<RoutePage component={AdminCreators} />} />
                <Route path="users" element={<RoutePage component={AdminUsers} />} />
                
                {/* Content & Rooms */}
                <Route path="chatroom" element={<RoutePage component={AdminRoomManager} />} />
                <Route path="media" element={<RoutePage component={AdminMediaVaults} />} />
                
                {/* Finance & Trust */}
                <Route path="finance" element={<RoutePage component={AdminFinance} />} />
                <Route path="payouts" element={<RoutePage component={AdminPayouts} />} />
                <Route path="creator-payouts" element={<RoutePage component={AdminCreatorPayouts} />} />
                <Route path="afterdark-posts" element={<RoutePage component={AdminAfterDarkPosts} />} />
                <Route path="identity-verifications" element={<RoutePage component={AdminIdentityVerifications} />} />
                <Route path="moderation" element={<RoutePage component={AdminModerationQueue} />} />
                <Route path="support" element={<RoutePage component={AdminSupportInbox} />} />
                <Route path="creator-applications" element={<RoutePage component={AdminCreatorApplications} />} />
                <Route path="reports" element={<RoutePage component={AdminReports} />} />
                <Route path="settings" element={<RoutePage component={AdminSettings} />} />
              </Route>
            </Route>

          </Route>
      </Routes>
    </Router>
    </DialogProvider>
  );
}