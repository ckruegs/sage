/**
 * App.js — root component and authentication entry point for Sage.
 *
 * On mount, App checks localStorage for an existing JWT. If found, it
 * validates it via GET /auth/me and restores the session. If not found
 * (or the token is expired/invalid), the token is cleared and the app
 * renders in unauthenticated mode — Dashboard and Certificates are publicly
 * accessible without logging in.
 *
 * On logout, the token is cleared and the app returns to anonymous mode
 * without a page reload.
 */
import React, { useState, useEffect } from "react";
import { BrowserRouter, Routes, Route, Navigate } from "react-router-dom";
import { authService } from "./services/api";
import Layout from "./components/Layout";
import Dashboard from "./components/Dashboard";
import OrgManager from "./components/OrgManager";
import OrgSettings from "./components/OrgSettings";
import Schedules from "./components/Schedules";
import Certificates from "./components/Certificates";
import Alerts from "./components/Alerts";

/**
 * ANONYMOUS_USER is the default user object for unauthenticated visitors.
 * It allows all components to safely access user properties without null
 * checks while clearly identifying the session as a guest. No backend token
 * is required — public routes are accessible without authentication.
 */
const ANONYMOUS_USER = {
  id: null,
  username: null,
  email: null,
  org_id: null,
  is_super_admin: false,
  is_guest: true,
  roles: [],
};

export default function App() {
  const [user, setUser] = useState(null);
  const [checking, setChecking] = useState(true);

  /**
   * On mount: restore an existing session from localStorage. The token is
   * validated server-side via /auth/me so expired or revoked tokens are
   * caught and cleared automatically. If no token exists, the app renders
   * in anonymous mode immediately.
   */
  useEffect(() => {
    const token = localStorage.getItem("sage_token");
    if (token) {
      authService
        .me()
        .then((data) => setUser(data))
        .catch(() => {
          localStorage.removeItem("sage_token");
          setUser(ANONYMOUS_USER);
        })
        .finally(() => setChecking(false));
    } else {
      setUser(ANONYMOUS_USER);
      setChecking(false);
    }
  }, []);

  /**
   * Logs out the current user by revoking their token server-side and
   * clearing localStorage. The app returns to anonymous mode without
   * a full page reload.
   */
  const handleLogout = async () => {
    try {
      await authService.logout();
    } catch {}
    localStorage.removeItem("sage_token");
    setUser(ANONYMOUS_USER);
  };

  // Show a spinner while the session check is in progress.
  if (checking || !user) {
    return (
      <div className="flex items-center justify-center min-h-screen bg-slate-900 text-slate-400">
        <div className="flex items-center gap-3">
          <div className="w-5 h-5 border-2 border-sky-500 border-t-transparent rounded-full animate-spin" />
          Loading...
        </div>
      </div>
    );
  }

  const isOrgAdmin = user.roles?.includes("org_admin");

  return (
    <BrowserRouter>
      <Layout user={user} onLogout={handleLogout}>
        <Routes>
          {/* Public routes — accessible to all visitors without logging in */}
          <Route path="/" element={<Dashboard user={user} />} />
          <Route path="/certificates" element={<Certificates user={user} />} />

          {/* Authenticated routes — only registered when a real user is logged in */}
          {!user.is_guest && (
            <>
              <Route path="/alerts" element={<Alerts user={user} />} />
              <Route path="/schedules" element={<Schedules user={user} />} />
              <Route
                path="/org-settings"
                element={
                  isOrgAdmin ? (
                    <OrgSettings user={user} />
                  ) : (
                    <Navigate to="/" replace />
                  )
                }
              />
              <Route
                path="/orgs"
                element={
                  user.is_super_admin ? (
                    <OrgManager user={user} />
                  ) : (
                    <Navigate to="/" replace />
                  )
                }
              />
            </>
          )}

          {/* Catch-all redirect */}
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </Layout>
    </BrowserRouter>
  );
}