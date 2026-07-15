import React, { useState, useEffect } from "react";
import { Search, ChevronUp, ChevronDown, Globe } from "lucide-react";
import { formatDistanceToNow } from "date-fns";

function StatusBadge({ cert }) {
  if (!cert)
    return (
      <span className="px-2 py-0.5 rounded-full text-xs bg-slate-700 text-slate-400">
        No cert
      </span>
    );
  const now = Date.now() / 1000;
  const soon = now + 30 * 24 * 60 * 60;
  if (cert.not_after < now)
    return (
      <span className="px-2 py-0.5 rounded-full text-xs bg-red-500/20 text-red-400 border border-red-500/30">
        Expired
      </span>
    );
  if (cert.not_after < soon)
    return (
      <span className="px-2 py-0.5 rounded-full text-xs bg-amber-500/20 text-amber-400 border border-amber-500/30">
        Expiring Soon
      </span>
    );
  return (
    <span className="px-2 py-0.5 rounded-full text-xs bg-emerald-500/20 text-emerald-400 border border-emerald-500/30">
      Valid
    </span>
  );
}

export default function HostList({ hosts, onSelect, initialFilter }) {
  const [search, setSearch] = useState("");
  const [sortKey, setSortKey] = useState("scan_time");
  const [sortDir, setSortDir] = useState("desc");
  const [filter, setFilter] = useState(initialFilter || "all");

  useEffect(() => {
    setFilter(initialFilter || "all");
  }, [initialFilter]);

  const handleSort = (key) => {
    if (sortKey === key) setSortDir((d) => (d === "asc" ? "desc" : "asc"));
    else {
      setSortKey(key);
      setSortDir("asc");
    }
  };

  const filtered = (hosts || [])
    .filter((h) => h.hostname?.toLowerCase().includes(search.toLowerCase()))
    .filter((h) => {
      if (filter === "all") return true;
      const cert = h.certificates?.[0];
      if (!cert) return filter === "unknown";
      const now = Date.now() / 1000;
      if (filter === "expired") return cert.not_after < now;
      if (filter === "expiring")
        return (
          cert.not_after >= now && cert.not_after < now + 30 * 24 * 60 * 60
        );
      if (filter === "valid") return cert.not_after >= now + 30 * 24 * 60 * 60;
      return true;
    })
    .sort((a, b) => {
      let av = a[sortKey],
        bv = b[sortKey];
      if (sortKey === "scan_time") {
        av = new Date(av);
        bv = new Date(bv);
      }
      if (av < bv) return sortDir === "asc" ? -1 : 1;
      if (av > bv) return sortDir === "asc" ? 1 : -1;
      return 0;
    });

  const SortIcon = ({ col }) =>
    sortKey === col ? (
      sortDir === "asc" ? (
        <ChevronUp className="w-3 h-3" />
      ) : (
        <ChevronDown className="w-3 h-3" />
      )
    ) : (
      <ChevronUp className="w-3 h-3 opacity-20" />
    );

  const filters = ["all", "valid", "expiring", "expired"];

  return (
    <div className="bg-slate-800 border border-slate-700 rounded-xl">
      <div className="flex flex-col sm:flex-row items-start sm:items-center gap-3 p-4 border-b border-slate-700">
        <div className="relative flex-1 w-full">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-slate-500" />
          <input
            type="text"
            placeholder="Search hosts..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="w-full bg-slate-900 border border-slate-600 rounded-lg pl-9 pr-3 py-2 text-sm text-white placeholder-slate-500 focus:outline-none focus:border-sky-500 transition-colors"
          />
        </div>
        <div className="flex gap-1">
          {filters.map((f) => (
            <button
              key={f}
              onClick={() => setFilter(f)}
              className={`px-3 py-1.5 rounded-lg text-xs font-medium transition-colors capitalize ${
                filter === f
                  ? "bg-sky-500/20 text-sky-400 border border-sky-500/30"
                  : "text-slate-400 hover:text-white hover:bg-slate-700"
              }`}
            >
              {f}
            </button>
          ))}
        </div>
      </div>

      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-slate-700">
              {[
                ["hostname", "Host"],
                ["scan_time", "Last Scan"],
              ].map(([key, label]) => (
                <th
                  key={key}
                  onClick={() => handleSort(key)}
                  className="text-left px-4 py-3 text-slate-400 font-medium cursor-pointer hover:text-white select-none"
                >
                  <span className="flex items-center gap-1">
                    {label}
                    <SortIcon col={key} />
                  </span>
                </th>
              ))}
              <th className="text-left px-4 py-3 text-slate-400 font-medium">
                Status
              </th>
              <th className="text-left px-4 py-3 text-slate-400 font-medium">
                IPs
              </th>
              <th className="text-left px-4 py-3 text-slate-400 font-medium">
                Owner
              </th>
            </tr>
          </thead>
          <tbody>
            {filtered.length === 0 ? (
              <tr>
                <td colSpan={4} className="text-center py-12 text-slate-500">
                  No hosts found
                </td>
              </tr>
            ) : (
              filtered.map((host, index) => (
                <tr
                  key={`${host.hostname}-${index}`}
                  onClick={() => onSelect(host)}
                  className="border-b border-slate-700/50 hover:bg-slate-700/30 cursor-pointer transition-colors"
                >
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2">
                      <Globe className="w-4 h-4 text-slate-500 flex-shrink-0" />
                      <span className="text-white font-medium">
                        {host.hostname}
                      </span>
                    </div>
                  </td>
                  <td className="px-4 py-3 text-slate-400">
                    {host.scan_time
                      ? formatDistanceToNow(new Date(host.scan_time), {
                          addSuffix: true,
                        })
                      : "—"}
                  </td>
                  <td className="px-4 py-3">
                    <StatusBadge cert={host.certificates?.[0]} />
                  </td>
                  <td className="px-4 py-3 text-slate-500 text-xs">
                    {host.ips?.length || 0} IP
                    {host.ips?.length !== 1 ? "s" : ""}
                  </td>
                  <td className="px-4 py-3">
                    {host.owner_id ? (
                      <span className="text-xs text-sky-400">
                        {host.owner_username || "Claimed"}
                      </span>
                    ) : host.owner_team_id ? (
                      <span className="text-xs text-emerald-400">Team</span>
                    ) : (
                      <span className="text-xs text-slate-500">Unclaimed</span>
                    )}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      <div className="px-4 py-3 text-xs text-slate-500 border-t border-slate-700">
        {filtered.length} of {hosts?.length || 0} hosts
      </div>
    </div>
  );
}
