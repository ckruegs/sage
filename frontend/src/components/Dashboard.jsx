import React, { useState, useEffect, useCallback } from "react";
import { hostsService, statsService, orgService } from "../services/api";
import StatsCards from "./StatsCards";
import HostDetail from "./HostDetail";
import useTeams from "../hooks/useTeams";
import {
  RefreshCw,
  Download,
  AlertTriangle,
  Clock,
  ShieldCheck,
  ShieldOff,
  Globe,
  Users,
} from "lucide-react";
import {
  BarChart,
  Bar,
  XAxis,
  YAxis,
  Tooltip,
  ResponsiveContainer,
  Cell,
  PieChart,
  Pie,
} from "recharts";
import { format, formatDistanceToNow } from "date-fns";

function ExpiryTimeline({ hosts }) {
  const now = Date.now() / 1000;
  const buckets = [
    { label: "Expired", max: 0, color: "#ef4444" },
    { label: "< 7d", max: 7, color: "#f97316" },
    { label: "7–30d", max: 30, color: "#eab308" },
    { label: "30–90d", max: 90, color: "#3b82f6" },
    { label: "> 90d", max: Infinity, color: "#22c55e" },
  ];

  const data = buckets.map((b) => {
    const count = hosts.filter((h) => {
      const cert = h.certificates?.[0];
      if (!cert) return false;
      const daysLeft = (cert.not_after - now) / 86400;
      if (b.max === 0) return daysLeft <= 0;
      if (b.max === 7) return daysLeft > 0 && daysLeft <= 7;
      if (b.max === 30) return daysLeft > 7 && daysLeft <= 30;
      if (b.max === 90) return daysLeft > 30 && daysLeft <= 90;
      return daysLeft > 90;
    }).length;
    return { ...b, count };
  });

  return (
    <div className="bg-slate-800 border border-slate-700 rounded-xl p-4">
      <div className="flex items-center gap-2 mb-4">
        <Clock className="w-4 h-4 text-slate-400" />
        <h3 className="text-sm font-medium text-slate-300">Expiry Timeline</h3>
        <span className="ml-auto text-xs text-slate-500">
          {hosts.length} certs
        </span>
      </div>
      <div className="h-32">
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={data} barCategoryGap="25%">
            <XAxis
              dataKey="label"
              tick={{ fill: "#94a3b8", fontSize: 11 }}
              axisLine={false}
              tickLine={false}
            />
            <YAxis
              tick={{ fill: "#94a3b8", fontSize: 11 }}
              axisLine={false}
              tickLine={false}
              allowDecimals={false}
              width={20}
            />
            <Tooltip
              contentStyle={{
                background: "#1e293b",
                border: "1px solid #334155",
                borderRadius: 8,
              }}
              labelStyle={{ color: "#f8fafc", fontSize: 12 }}
              itemStyle={{ color: "#94a3b8", fontSize: 12 }}
              cursor={{ fill: "rgba(255,255,255,0.05)" }}
            />
            <Bar dataKey="count" radius={[4, 4, 0, 0]}>
              {data.map((entry, i) => (
                <Cell key={i} fill={entry.color} />
              ))}
            </Bar>
          </BarChart>
        </ResponsiveContainer>
      </div>
      <div className="flex flex-wrap gap-3 mt-2">
        {data.map((d, i) => (
          <div key={i} className="flex items-center gap-1.5">
            <div
              className="w-2 h-2 rounded-full"
              style={{ background: d.color }}
            />
            <span className="text-xs text-slate-400">{d.label}</span>
            <span className="text-xs font-semibold" style={{ color: d.color }}>
              {d.count}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}

function CertInventory({ hosts }) {
  const now = Date.now() / 1000;
  const valid = hosts.filter((h) => {
    const c = h.certificates?.[0];
    return c && c.not_after > now + 30 * 86400;
  }).length;
  const expiring = hosts.filter((h) => {
    const c = h.certificates?.[0];
    return c && c.not_after > now && c.not_after <= now + 30 * 86400;
  }).length;
  const expired = hosts.filter((h) => {
    const c = h.certificates?.[0];
    return c && c.not_after <= now;
  }).length;
  const noCert = hosts.filter((h) => !h.certificates?.length).length;
  const total = hosts.length;

  const data = [
    { name: "Valid", value: valid, color: "#22c55e" },
    { name: "Expiring", value: expiring, color: "#eab308" },
    { name: "Expired", value: expired, color: "#ef4444" },
    { name: "No Cert", value: noCert, color: "#475569" },
  ].filter((d) => d.value > 0);

  return (
    <div className="bg-slate-800 border border-slate-700 rounded-xl p-4">
      <div className="flex items-center gap-2 mb-4">
        <ShieldCheck className="w-4 h-4 text-slate-400" />
        <h3 className="text-sm font-medium text-slate-300">
          Certificate Inventory
        </h3>
        <span className="ml-auto text-xs text-slate-500">{total} hosts</span>
      </div>
      <div className="flex items-center gap-4">
        <div className="w-28 h-28 flex-shrink-0">
          <ResponsiveContainer width="100%" height="100%">
            <PieChart>
              <Pie
                data={data}
                cx="50%"
                cy="50%"
                innerRadius={30}
                outerRadius={52}
                paddingAngle={2}
                dataKey="value"
                strokeWidth={0}
              >
                {data.map((entry, i) => (
                  <Cell key={i} fill={entry.color} />
                ))}
              </Pie>
              <Tooltip
                contentStyle={{
                  background: "#1e293b",
                  border: "1px solid #334155",
                  borderRadius: 8,
                }}
                itemStyle={{ color: "#94a3b8", fontSize: 12 }}
              />
            </PieChart>
          </ResponsiveContainer>
        </div>
        <div className="flex-1 space-y-2">
          {[
            { label: "Valid", count: valid, color: "#22c55e" },
            { label: "Expiring Soon", count: expiring, color: "#eab308" },
            { label: "Expired", count: expired, color: "#ef4444" },
            { label: "No Certificate", count: noCert, color: "#475569" },
          ].map((item, i) => (
            <div key={i} className="flex items-center gap-2">
              <div
                className="w-2 h-2 rounded-full flex-shrink-0"
                style={{ background: item.color }}
              />
              <span className="text-xs text-slate-400 flex-1">
                {item.label}
              </span>
              <span className="text-xs font-semibold text-white">
                {item.count}
              </span>
              <div className="w-16 h-1.5 bg-slate-700 rounded-full overflow-hidden">
                <div
                  className="h-full rounded-full"
                  style={{
                    width: total ? `${(item.count / total) * 100}%` : "0%",
                    background: item.color,
                  }}
                />
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function TopExpiring({ hosts, onSelect }) {
  const now = Date.now() / 1000;
  const expiring = hosts
    .filter((h) => h.certificates?.[0] && h.certificates[0].not_after > now)
    .sort((a, b) => a.certificates[0].not_after - b.certificates[0].not_after)
    .slice(0, 5);

  return (
    <div className="bg-slate-800 border border-slate-700 rounded-xl p-4">
      <div className="flex items-center gap-2 mb-4">
        <AlertTriangle className="w-4 h-4 text-amber-400" />
        <h3 className="text-sm font-medium text-slate-300">Soonest Expiring</h3>
      </div>
      {expiring.length === 0 ? (
        <p className="text-slate-500 text-xs text-center py-4">
          No expiring certificates
        </p>
      ) : (
        <div className="space-y-2">
          {expiring.map((h) => {
            const cert = h.certificates[0];
            const daysLeft = Math.floor((cert.not_after - now) / 86400);
            const color =
              daysLeft < 7
                ? "text-red-400"
                : daysLeft < 30
                  ? "text-amber-400"
                  : "text-slate-300";
            const barColor =
              daysLeft < 7 ? "#ef4444" : daysLeft < 30 ? "#eab308" : "#3b82f6";
            return (
              <button
                key={h.hostname}
                onClick={() => onSelect(h)}
                className="w-full flex items-center gap-3 hover:bg-slate-700/30 rounded-lg px-2 py-1 transition-colors text-left"
              >
                <Globe className="w-3.5 h-3.5 text-slate-500 flex-shrink-0" />
                <div className="flex-1 min-w-0">
                  <div className="flex items-center justify-between mb-0.5">
                    <span className="text-white text-xs font-medium truncate">
                      {h.hostname}
                    </span>
                    <span
                      className={`text-xs font-semibold ml-2 flex-shrink-0 ${color}`}
                    >
                      {daysLeft}d
                    </span>
                  </div>
                  <div className="flex items-center gap-2">
                    <div className="flex-1 h-1 bg-slate-700 rounded-full overflow-hidden">
                      <div
                        className="h-full rounded-full"
                        style={{
                          width: `${Math.min(100, (daysLeft / 90) * 100)}%`,
                          background: barColor,
                        }}
                      />
                    </div>
                    {h.owner_team_id ? (
                      <span className="text-xs text-emerald-400 flex-shrink-0">
                        Team
                      </span>
                    ) : h.owner_username ? (
                      <span className="text-xs text-sky-400 flex-shrink-0">
                        {h.owner_username}
                      </span>
                    ) : (
                      <span className="text-xs text-slate-500 flex-shrink-0">
                        Unclaimed
                      </span>
                    )}
                  </div>
                </div>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
function OwnershipCoverage({ hosts }) {
  const total = hosts.length;
  const teamOwned = hosts.filter((h) => h.owner_team_id).length;
  const unclaimed = total - teamOwned;
  const pctTeam = total ? Math.round((teamOwned / total) * 100) : 0;
  const pctUnclaimed = total ? Math.round((unclaimed / total) * 100) : 0;

  return (
    <div className="bg-slate-800 border border-slate-700 rounded-xl p-4">
      <div className="flex items-center gap-2 mb-4">
        <Users className="w-4 h-4 text-slate-400" />
        <h3 className="text-sm font-medium text-slate-300">
          Ownership Coverage
        </h3>
        <span className="ml-auto text-xs text-slate-500">{total} total</span>
      </div>
      <div className="space-y-3">
        {[
          {
            label: "Team Owned",
            count: teamOwned,
            pct: pctTeam,
            color: "#22c55e",
            icon: Users,
          },
          {
            label: "Unclaimed",
            count: unclaimed,
            pct: pctUnclaimed,
            color: "#475569",
            icon: ShieldOff,
          },
        ].map((item, i) => {
          const Icon = item.icon;
          return (
            <div key={i}>
              <div className="flex items-center justify-between mb-1">
                <div className="flex items-center gap-1.5">
                  <Icon className="w-3 h-3" style={{ color: item.color }} />
                  <span className="text-xs text-slate-400">{item.label}</span>
                </div>
                <div className="flex items-center gap-2">
                  <span className="text-xs text-slate-500">{item.count}</span>
                  <span
                    className="text-xs font-semibold"
                    style={{ color: item.color }}
                  >
                    {item.pct}%
                  </span>
                </div>
              </div>
              <div className="w-full h-1.5 bg-slate-700 rounded-full overflow-hidden">
                <div
                  className="h-full rounded-full transition-all"
                  style={{ width: `${item.pct}%`, background: item.color }}
                />
              </div>
            </div>
          );
        })}
      </div>

      {/* Coverage score */}
      <div className="mt-4 pt-3 border-t border-slate-700">
        <div className="flex items-center justify-between">
          <span className="text-xs text-slate-400">Coverage Score</span>
          <span
            className={`text-sm font-bold ${pctTeam >= 80 ? "text-emerald-400" : pctTeam >= 50 ? "text-amber-400" : "text-red-400"}`}
          >
            {pctTeam}%
          </span>
        </div>
        <p className="text-slate-600 text-xs mt-1">
          {pctTeam >= 80
            ? "Good coverage — most certs have team ownership"
            : pctTeam >= 50
              ? "Moderate coverage — consider claiming unclaimed certs"
              : "Low coverage — many certs are unclaimed"}
        </p>
      </div>
    </div>
  );
}
export default function Dashboard({ user }) {
  const [hosts, setHosts] = useState([]);
  const [stats, setStats] = useState(null);
  const [selectedHost, setSelectedHost] = useState(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [activeFilter, setActiveFilter] = useState("all");
  const teams = useTeams(user);
  const [selectedTeam, setSelectedTeam] = useState(null);
  const [orgs, setOrgs] = useState([]);
  const [selectedOrg, setSelectedOrg] = useState(null);

  useEffect(() => {
    if (user?.is_super_admin) {
      orgService.listOrgs().then((data) => setOrgs(data || []));
    }
  }, [user]);

  const loadData = useCallback(
    async (silent = false) => {
      if (!silent) setLoading(true);
      else setRefreshing(true);
      try {
        const [hostsData, statsData] = await Promise.all([
          hostsService.getAll(selectedTeam, selectedOrg),
          statsService.get(selectedTeam, selectedOrg),
        ]);
        setHosts(hostsData || []);
        setStats(statsData);
      } catch (err) {
        console.error("Failed to load data:", err);
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [selectedTeam, selectedOrg],
  );

  useEffect(() => {
    loadData();
    const interval = setInterval(() => loadData(true), 30000);
    return () => clearInterval(interval);
  }, [loadData]);

  const filteredHosts = hosts.filter((h) => {
    if (activeFilter === "all") return true;
    const cert = h.certificates?.[0];
    const now = Date.now() / 1000;
    if (activeFilter === "expired") return cert && cert.not_after < now;
    if (activeFilter === "expiring")
      return cert && cert.not_after > now && cert.not_after < now + 30 * 86400;
    if (activeFilter === "valid")
      return cert && cert.not_after > now + 30 * 86400;
    return true;
  });

  const handleExportPDF = () => {
    window.print();
  };

  return (
    <div className="max-w-7xl mx-auto space-y-6 print:space-y-4">
      {/* Header */}
      <div className="flex items-center justify-between print:hidden">
        <div>
          <h2 className="text-xl font-bold text-white">Dashboard</h2>
          <p className="text-slate-400 text-sm mt-0.5">
            Certificate health overview
          </p>
        </div>
        <div className="flex items-center gap-2">
          {user?.is_super_admin && orgs.length > 0 && (
            <select
              value={selectedOrg || ""}
              onChange={(e) => setSelectedOrg(e.target.value || null)}
              className="bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-white text-sm focus:outline-none focus:border-sky-500"
            >
              <option value="">All Organizations</option>
              {orgs.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.name}
                </option>
              ))}
            </select>
          )}
          {teams.length > 1 && !user?.is_super_admin && (
            <select
              value={selectedTeam || ""}
              onChange={(e) => setSelectedTeam(e.target.value || null)}
              className="bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-white text-sm focus:outline-none focus:border-sky-500"
            >
              <option value="">All Teams</option>
              {teams.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </select>
          )}
          <button
            onClick={() => loadData(true)}
            disabled={refreshing}
            className="flex items-center gap-2 px-3 py-2 bg-slate-800 border border-slate-700 rounded-lg text-slate-400 hover:text-white hover:border-slate-600 transition-colors text-sm"
          >
            <RefreshCw
              className={`w-4 h-4 ${refreshing ? "animate-spin" : ""}`}
            />
            Refresh
          </button>
          <button
            onClick={handleExportPDF}
            className="flex items-center gap-2 px-3 py-2 bg-slate-800 border border-slate-700 rounded-lg text-slate-400 hover:text-white hover:border-slate-600 transition-colors text-sm"
          >
            <Download className="w-4 h-4" />
            Export PDF
          </button>
        </div>
      </div>

      {/* Print header — only shows when printing */}
      <div className="hidden print:block mb-4">
        <h1 className="text-2xl font-bold text-black">
          Sage Certificate Dashboard
        </h1>
        <p className="text-gray-500 text-sm">
          Generated {format(new Date(), "MMMM d, yyyy 'at' h:mm a")}
        </p>
      </div>

      <StatsCards
        stats={stats}
        activeFilter={activeFilter}
        onFilter={setActiveFilter}
      />

      {!loading && (
        <>
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
            <ExpiryTimeline hosts={filteredHosts} />
            <CertInventory hosts={filteredHosts} />
          </div>
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
            <TopExpiring hosts={filteredHosts} onSelect={setSelectedHost} />
            <OwnershipCoverage hosts={filteredHosts} />
          </div>
        </>
      )}

      {loading && (
        <div className="bg-slate-800 border border-slate-700 rounded-xl flex items-center justify-center py-20">
          <div className="flex items-center gap-3 text-slate-400">
            <div className="w-5 h-5 border-2 border-sky-500 border-t-transparent rounded-full animate-spin" />
            Loading...
          </div>
        </div>
      )}

      <HostDetail
        host={selectedHost}
        onClose={() => setSelectedHost(null)}
        user={user}
        onHostUpdated={() => loadData(true)}
      />
    </div>
  );
}
