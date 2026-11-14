import React, { useState, useEffect } from 'react';
import { NavLink, Outlet, useLocation } from 'react-router-dom';
import { Flame, Grid, Menu, MessageSquare, Users, X } from 'lucide-react';
import Sidebar from './Sidebar';
import { MOCK_ROOMS, MOCK_MATCHES } from '../mocks/dummyData';
import { useI18n } from '../i18n';
import ChattieBrand from './ChattieBrand';

export default function MainLayout() {
  const { t } = useI18n();
  const [activeTab, setActiveTab] = useState('rooms');
  const [selectedRoom, setSelectedRoom] = useState(MOCK_ROOMS[0]);
  const [selectedProfile, setSelectedProfile] = useState(MOCK_MATCHES[0]);
  const [isInboxConversationOpen, setIsInboxConversationOpen] = useState(false);
  
  // Mobile Sidebar State
  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false);
  const location = useLocation();
  const isMessagesRoute = location.pathname === '/messages' || location.pathname.startsWith('/messages/');
  const isMobileConversationRoute = /^\/(rooms|messages)\/[^/]+\/?$/.test(location.pathname);
  const hideMobileChrome = isMobileConversationRoute || isInboxConversationOpen;
  const mobilePageTitle = isMessagesRoute
    ? t('inbox')
    : location.pathname === '/rooms' || location.pathname.startsWith('/rooms/')
      ? t('lounge')
      : location.pathname === '/discover'
        ? t('swipe')
        : location.pathname === '/browse'
          ? t('browse')
          : location.pathname === '/support'
            ? t('coreUiSupport')
            : location.pathname === '/settings'
              ? t('settings')
              : location.pathname === '/profile'
                ? t('profile')
                : '';

  // Automatically close the mobile sidebar when the route changes (e.g. clicking a link)
  useEffect(() => {
    setIsMobileMenuOpen(false);
  }, [location.pathname]);

  // Prevent background scrolling when mobile menu is open
  useEffect(() => {
    if (isMobileMenuOpen) {
      document.body.style.overflow = 'hidden';
    } else {
      document.body.style.overflow = 'unset';
    }
  }, [isMobileMenuOpen]);

  useEffect(() => {
    document.body.dataset.chatActive = String(isMobileConversationRoute || isInboxConversationOpen);
    return () => {
      delete document.body.dataset.chatActive;
    };
  }, [isInboxConversationOpen, isMobileConversationRoute]);

  const mobileNavigation = [
    { to: '/discover', label: t('swipe'), Icon: Flame, end: true },
    { to: '/browse', label: t('browse'), Icon: Grid, end: true },
    { to: '/rooms', label: t('rooms'), Icon: Users },
    { to: '/messages', label: t('inbox'), Icon: MessageSquare },
  ];

  return (
    <div className="flex h-dvh min-h-0 w-full flex-col overflow-hidden bg-black font-mono text-zinc-300 md:flex-row">
      
      {/* MOBILE HEADER (Visible only on small screens) */}
      {!hideMobileChrome && (
        <header className="md:hidden grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-2 border-b-2 border-zinc-800 bg-zinc-950 p-2.5 shrink-0 z-20">
          <ChattieBrand
            showName
            className="min-w-0 gap-2"
            iconClassName="h-7 w-7"
            nameClassName="truncate text-base font-bold leading-none tracking-widest text-white"
          />
          <h1 className="max-w-[35vw] truncate text-center text-xs font-bold uppercase tracking-widest text-zinc-300 sm:text-sm">
            {mobilePageTitle}
          </h1>
          <button
            onClick={() => setIsMobileMenuOpen(true)}
            aria-controls="mobile-primary-sidebar"
            aria-expanded={isMobileMenuOpen}
            className="min-h-11 min-w-11 justify-self-end border-2 border-zinc-800 bg-black p-2.5 text-zinc-300 transition-colors hover:border-zinc-600 hover:text-white"
            aria-label={t('openMenu')}
          >
            <Menu className="w-5 h-5" />
          </button>
        </header>
      )}

      {/* MOBILE BACKDROP OVERLAY */}
      {isMobileMenuOpen && (
        <div 
          className="fixed inset-0 bg-black/90 z-40 md:hidden backdrop-blur-sm cursor-pointer"
          onClick={() => setIsMobileMenuOpen(false)}
          aria-hidden="true"
        />
      )}

      {/* SIDEBAR WRAPPER (Responsive) */}
      <div id="mobile-primary-sidebar" className={`
        fixed inset-y-0 left-0 z-50 w-[min(85vw,22rem)] bg-black transform transition-transform duration-300 ease-out border-r-2 border-zinc-800
        md:relative md:translate-x-0 md:w-[clamp(14rem,22vw,20rem)] md:flex md:shrink-0
        ${isMobileMenuOpen ? 'translate-x-0 shadow-[20px_0_50px_rgba(var(--shadow-rgb), 0.8)]' : '-translate-x-full'}
      `}>
        {/* Mobile Close Button (Inside Sidebar) */}
        <button 
          onClick={() => setIsMobileMenuOpen(false)}
          aria-label={t('closeMenu')}
          className="max-md:min-h-11 max-md:min-w-11 md:hidden absolute top-4 right-4 z-50 p-1.5 border-2 border-zinc-800 bg-black text-zinc-400 hover:text-white hover:border-zinc-600 transition-colors"
        >
          <X className="w-4 h-4" />
        </button>

        {/* The Actual Sidebar Component */}
        <div className="h-full min-h-0 w-full">
          <Sidebar 
            activeTab={activeTab}
            setActiveTab={setActiveTab}
            MOCK_ROOMS={MOCK_ROOMS}
            MOCK_MATCHES={MOCK_MATCHES}
            selectedRoom={selectedRoom}
            setSelectedRoom={setSelectedRoom}
            selectedProfile={selectedProfile}
            setSelectedProfile={setSelectedProfile}
          />
        </div>
      </div>
      
      {/* MAIN CONTENT AREA */}
      <main className="relative flex h-full min-h-0 min-w-0 w-full flex-1 flex-col overflow-hidden bg-black">
        <Outlet context={{ selectedRoom, selectedProfile, setIsInboxConversationOpen }} />
      </main>

      {!hideMobileChrome && (
        <nav
          aria-label="Primary navigation"
          className="grid shrink-0 grid-cols-4 border-t md:hidden"
          style={{
            backgroundColor: 'var(--surface)',
            borderColor: 'var(--border)',
            paddingBottom: 'calc(0.25rem + env(safe-area-inset-bottom))',
          }}
        >
          {mobileNavigation.map(({ to, label, Icon, end }) => (
            <NavLink
              key={to}
              to={to}
              end={end}
              className="flex min-h-14 flex-col items-center justify-center gap-1 border-t-2 border-transparent px-1 text-[10px] font-semibold uppercase tracking-wide transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-[-2px]"
              style={({ isActive }) => ({
                color: isActive ? 'var(--accent-strong)' : 'var(--text-muted)',
                borderTopColor: isActive ? 'var(--accent)' : 'transparent',
              })}
            >
              <Icon className="h-5 w-5" aria-hidden="true" />
              <span className="truncate">{label}</span>
            </NavLink>
          ))}
        </nav>
      )}

    </div>
  );
}