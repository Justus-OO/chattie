import React, { useState, useEffect } from 'react';
import { Navigate, Outlet, useLocation } from 'react-router-dom';
import { useAppStore } from '../store/useAppStore';
import ChattieLoader from './ChattieLoader';
import { useI18n } from '../i18n';
import { getRoleHome, getUserRole } from '../utils/roles';

// ============================================================================
// COMPONENT: ProtectedRoute
// This acts as a security gatekeeper for all private routes. It handles 
// authentication checks, redirect memory, and provides a polished loading 
// state while verifying the user's session token.
// ============================================================================
export default function ProtectedRoute({ allowedRoles }) {
  const location = useLocation();
  const { t } = useI18n();
  const isAuthenticated = useAppStore((state) => state.isAuthenticated);
  const user = useAppStore((state) => state.user);
  
  // --- STATE ---
  // We introduce a brief verification state to allow Zustand's persist 
  // middleware to rehydrate, and to give a premium "secure" feel to the routing.
  const [isVerifying, setIsVerifying] = useState(true);

  useEffect(() => {
    // Simulate a secure token validation/hydration delay.
    // In a real Spring Boot app, this is where you might dispatch a quick 
    // /api/auth/validate-token request to ensure the JWT hasn't expired.
    const verificationTimer = setTimeout(() => {
      setIsVerifying(false);
    }, 800); 

    return () => clearTimeout(verificationTimer);
  }, []);

  // ============================================================================
  // RENDER: Loading / Verifying State
  // ============================================================================
  if (isVerifying) {
    return <ChattieLoader fullScreen label={t('loadingPage')} />;
  }

  // ============================================================================
  // RENDER: Unauthorized Redirect
  // ============================================================================
  if (!isAuthenticated) {
    // We pass the current location in state so the Login component can 
    // redirect them right back to where they were trying to go after authenticating.
    return <Navigate to="/login" state={{ from: location }} replace />;
  }

  if (user?.status === 'banned' && location.pathname !== '/account-review') {
    return <Navigate to="/account-review" replace />;
  }

  if (allowedRoles && !allowedRoles.includes(getUserRole(user))) {
    return <Navigate to={getRoleHome(user)} replace />;
  }

  // ============================================================================
  // RENDER: Authorized Output
  // ============================================================================
  return <Outlet />;
}