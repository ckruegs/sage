import React, { useState } from "react";
import { useNavigate, useLocation } from "react-router-dom";
import {
  Shield,
  LayoutDashboard,
  Building2,
  LogOut,
  ChevronRight,
  ChevronLeft,
  Calendar,
  FileText,
  Bell,
  Settings,
} from "lucide-react";
import ProfileModal from "./ProfileModal";
import Login from "./Login";

export default function Layout({ user, onLogout, children }) {
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [showProfile, setShowProfile] = useState(false);
  const [showLogin, setShowLogin] = useState(false);
  const navigate = useNavigate();
  const location = useLocation();

  const isGuest = user && user.is_guest;
  const isOrgAdmin = user && user.roles && user.roles.includes("org_admin");

  const roleDisplay = () => {
    if (!user) return "";
    if (user.is_super_admin) return "Super Admin";
    if (isOrgAdmin) return "Org Admin";
    if (user.roles && user.roles.includes("team_admin")) return "Team Admin";
    return "Team Member";
  };

  const navItems = [
    { path: "/", icon: LayoutDashboard, label: "Dashboard" },
    { path: "/certificates", icon: FileText, label: "Certificates" },
    ...(!isGuest
      ? [
          { path: "/alerts", icon: Bell, label: "Alerts" },
          { path: "/schedules", icon: Calendar, label: "Schedules" },
        ]
      : []),
    ...(!isGuest && isOrgAdmin
      ? [{ path: "/org-settings", icon: Settings, label: "My Organization" }]
      : []),
    ...(!isGuest && user && user.is_super_admin
      ? [{ path: "/orgs", icon: Building2, label: "Admin" }]
      : []),
  ];

  return (
    <div className="flex min-h-screen bg-slate-900">
      <aside
        className={`${sidebarOpen ? "w-56" : "w-16"} bg-slate-800 border-r border-slate-700 flex flex-col transition-all duration-200 flex-shrink-0 relative z-30`}
      >
        <div className="flex items-center gap-3 px-4 py-4 border-b border-slate-700">
          <div className="w-8 h-8 bg-sky-500/10 border border-sky-500/30 rounded-lg flex items-center justify-center flex-shrink-0">
            <Shield className="w-4 h-4 text-sky-400" />
          </div>
          {sidebarOpen && (
            <span className="font-bold text-white text-sm">Sage</span>
          )}
        </div>

        <nav className="flex-1 p-2 space-y-1">
          {navItems.map(({ path, icon: Icon, label }) => {
            const active = location.pathname === path;
            return (
              <button
                key={path}
                onClick={() => navigate(path)}
                className={`w-full flex items-center gap-3 px-3 py-2 rounded-lg text-sm transition-colors ${
                  active
                    ? "bg-sky-500/10 text-sky-400 border border-sky-500/20"
                    : "text-slate-400 hover:text-white hover:bg-slate-700"
                }`}
              >
                <Icon className="w-4 h-4 flex-shrink-0" />
                {sidebarOpen && <span>{label}</span>}
                {sidebarOpen && active && (
                  <ChevronRight className="w-3 h-3 ml-auto" />
                )}
              </button>
            );
          })}
        </nav>
      </aside>

      <div className="flex-1 flex flex-col min-w-0">
        <header className="bg-slate-800 border-b border-slate-700 px-4 py-3 flex items-center gap-3 relative z-30">
          <button
            onClick={() => setSidebarOpen(!sidebarOpen)}
            className="text-slate-400 hover:text-white transition-colors flex-shrink-0"
            title={sidebarOpen ? "Collapse sidebar" : "Expand sidebar"}
          >
            {sidebarOpen ? (
              <ChevronLeft className="w-5 h-5" />
            ) : (
              <ChevronRight className="w-5 h-5" />
            )}
          </button>

          <div className="flex-1" />

          <div className="flex items-center gap-3">
            {!isGuest && (
              <>
                <button
                  onClick={() => setShowProfile(true)}
                  className="flex items-center gap-3 px-2 py-1.5 rounded-lg hover:bg-slate-700 transition-colors group"
                  title="View profile"
                >
                  <div className="w-8 h-8 bg-sky-500/10 border border-sky-500/30 group-hover:border-sky-400/50 rounded-lg flex items-center justify-center flex-shrink-0 transition-colors">
                    <span className="text-sky-400 text-xs font-bold">
                      {user && user.username
                        ? user.username[0].toUpperCase()
                        : "U"}
                    </span>
                  </div>
                  <div className="text-left">
                    <p className="text-white text-sm font-medium leading-tight">
                      {user && user.username}
                    </p>
                    <p className="text-slate-500 text-xs leading-tight group-hover:text-slate-400 transition-colors">
                      {roleDisplay()}
                    </p>
                  </div>
                </button>

                <button
                  onClick={onLogout}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm text-slate-400 hover:text-red-400 hover:bg-red-500/10 transition-colors"
                >
                  <LogOut className="w-4 h-4" />
                  <span>Sign Out</span>
                </button>
              </>
            )}
          </div>
        </header>

        {/* Guest banner */}
        {isGuest && (
          <div className="bg-sky-500/10 border-b border-sky-500/20 px-4 py-2 flex items-center justify-between">
            <p className="text-sky-400 text-xs">
              Viewing as guest — sign in for full access including scanning,
              alerts, and schedules
            </p>
            <button
              onClick={() => setShowLogin(true)}
              className="px-3 py-1 bg-sky-500 hover:bg-sky-400 text-white rounded text-xs font-semibold transition-colors"
            >
              Sign In
            </button>
          </div>
        )}

        <main className="flex-1 p-6 overflow-auto">{children}</main>
      </div>

      {showProfile && (
        <ProfileModal user={user} onClose={() => setShowProfile(false)} />
      )}

      {showLogin && (
        <Login
          onLogin={() => {
            setShowLogin(false);
            window.location.reload();
          }}
          onClose={() => setShowLogin(false)}
        />
      )}
    </div>
  );
}
