import React, { useState, useEffect, useCallback } from "react";
import {
  hostsService,
  exclusionService,
  orgService,
  statsService,
} from "../services/api";
import HostDetail from "./HostDetail";
import ConfirmDialog from "./ui/ConfirmDialog";
import useTeams from "../hooks/useTeams";
import useScanJobs from "../hooks/useScanJobs";
import {
  Search,
  Scan,
  Download,
  Globe,
  ShieldCheck,
  ShieldOff,
  AlertTriangle,
  X,
} from "lucide-react";
import { format } from "date-fns";

export default function Certificates({ user }) {
  const [hosts, setHosts] = useState([]);
  const [loading, setLoading] = useState(true);
  const [selectedHost, setSelectedHost] = useState(null);
  const [filter, setFilter] = useState("all");
  const [search, setSearch] = useState("");
  const [deleteDialog, setDeleteDialog] = useState(null);
  const [selectedOrg, setSelectedOrg] = useState(null);
  const [orgs, setOrgs] = useState([]);
  const [selectedTeam, setSelectedTeam] = useState(null);
  const teams = useTeams(user);
  const isGuest = user?.is_guest;

  const [scanInput, setScanInput] = useState("");
  const [scanLoading, setScanLoading] = useState(false);
  const [scanMsg, setScanMsg] = useState(null);
  const [suggestions, setSuggestions] = useState([]);
  const [showSuggestions, setShowSuggestions] = useState(false);
  const { jobs: scanJobs, clearJob } = useScanJobs();
  const [activeJobId, setActiveJobId] = useState(null);

  useEffect(() => {
    if (user?.is_super_admin) {
      orgService.listOrgs().then((data) => {
        setOrgs(data || []);
        if (data?.length > 0 && !selectedOrg) {
          setSelectedOrg(data[0].id);
        }
      });
    }
  }, [user]);

  const loadData = useCallback(
    async (silent = false) => {
      if (!silent) setLoading(true);
      try {
        const data = await hostsService.getAll(selectedTeam, selectedOrg);
        setHosts(data || []);
      } catch (err) {
        console.error("Failed to load hosts:", err);
      } finally {
        setLoading(false);
      }
    },
    [selectedTeam, selectedOrg],
  );

  useEffect(() => {
    loadData();
  }, [loadData]);

  const handleScan = async () => {
    if (!scanInput.trim()) return;
    if (user?.is_super_admin && !selectedOrg) {
      setScanMsg({ type: "error", text: "Please select an organization before scanning." });
      return;
    }
    setScanLoading(true);
    setScanMsg(null);
    setShowSuggestions(false);
    const input = scanInput.trim();
    const isRange = input.includes("/") || input.startsWith("*.");
    try {
      if (isRange) {
        await hostsService.scanRange(input, null, selectedOrg || undefined);
        setScanMsg({ type: "success", text: `Range scan started for ${input}` });
        setScanInput("");
        setTimeout(() => loadData(true), 3000);
      } else {
        const res = await hostsService.scan(input, null, selectedOrg || undefined);
        setActiveJobId(res.job_id);
        setScanInput("");
      }
    } catch (err) {
      setScanMsg({
        type: "error",
        text: err.response?.data?.error || "Scan failed",
      });
    } finally {
      setScanLoading(false);
    }
  };

  const handleCancelScan = async () => {
    if (!activeJobId) return;
    try {
      await hostsService.cancelScan(activeJobId);
    } catch {
      // already finished
    }
  };

  useEffect(() => {
    if (!activeJobId) return;
    const job = scanJobs[activeJobId];
    if (!job) return;
    if (job.status === "completed") {
      setScanMsg({ type: "success", text: `Scan complete: ${job.host}` });
      loadData(true);
      const id = activeJobId;
      setActiveJobId(null);
      clearJob(id);
    } else if (job.status === "failed") {
      setScanMsg({ type: "error", text: `Scan failed: ${job.error || "unknown error"}` });
      const id = activeJobId;
      setActiveJobId(null);
      clearJob(id);
    } else if (job.status === "cancelled") {
      setScanMsg({ type: "error", text: `Scan cancelled for ${job.host}` });
      const id = activeJobId;
      setActiveJobId(null);
      clearJob(id);
    }
  }, [scanJobs, activeJobId, clearJob, loadData]);

  const handleDeleteCert = (host, e) => {
    e.stopPropagation();
    const isAdmin = user?.is_super_admin || (user?.roles && user.roles.includes("org_admin"));
    const canDelete =
      isAdmin ||
      (host.owner_id && host.owner_id === user?.id) ||
      (host.owner_team_id && teams.some((t) => t.id === host.owner_team_id));
    if (!canDelete) {
      alert("You must claim this certificate before deleting it.");
      return;
    }
    setDeleteDialog({ host, exclude: false });
  };

  const confirmDelete = async () => {
    const { host, exclude } = deleteDialog;
    setDeleteDialog(null);
    try {
      await hostsService.delete(host.hostname);
      setHosts((prev) => prev.filter((h) => h.hostname !== host.hostname));
      if (exclude && (selectedOrg || user?.org_id)) {
        await exclusionService.create(
          selectedOrg || user?.org_id,
          host.hostname,
          "Excluded during certificate deletion",
        );
      }
    } catch (err) {
      alert(err.response?.data?.error || "Failed to delete certificate");
    }
  };

  const handleExportCSV = () => {
    const rows = [
      ["Hostname", "Status", "Days Left", "Expiry Date", "Issuer", "Owner", "Team", "Last Scanned", "IPs"],
      ...filteredHosts.map((h) => {
        const cert = h.certificates && h.certificates[0];
        const now = Date.now() / 1000;
        const daysLeft = cert ? Math.floor((cert.not_after - now) / 86400) : "";
        const status = !cert
          ? "No Cert"
          : cert.not_after < now
            ? "Expired"
            : daysLeft < 30
              ? "Expiring Soon"
              : "Valid";
        return [
          h.hostname,
          status,
          daysLeft,
          cert ? format(new Date(cert.not_after * 1000), "yyyy-MM-dd") : "",
          cert ? cert.issuer || "" : "",
          h.owner_username || "",
          h.owner_team_name || "",
          h.scan_time ? format(new Date(h.scan_time), "yyyy-MM-dd HH:mm") : "",
          (h.ips || []).join("; "),
        ];
      }),
    ];
    const csv = rows.map((r) => r.map((v) => `"${v}"`).join(",")).join("\n");
    const blob = new Blob([csv], { type: "text/csv" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `sage-certificates-${format(new Date(), "yyyy-MM-dd")}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const now = Date.now() / 1000;

  const filteredHosts = hosts.filter((h) => {
    const cert = h.certificates && h.certificates[0];
    const matchesSearch =
      !search ||
      (h.hostname && h.hostname.toLowerCase().includes(search.toLowerCase())) ||
      (h.ips && h.ips.some((ip) => ip.includes(search)));

    if (!matchesSearch) return false;
    if (filter === "all") return true;
    if (filter === "expired") return cert && cert.not_after < now;
    if (filter === "expiring") return cert && cert.not_after > now && cert.not_after < now + 30 * 86400;
    if (filter === "valid") return cert && cert.not_after > now + 30 * 86400;
    if (filter === "unclaimed") return !h.owner_id && !h.owner_team_id;
    return true;
  });

  const certStatus = (h) => {
    const cert = h.certificates && h.certificates[0];
    const now = Date.now() / 1000;
    if (!cert) return { label: "No Cert", color: "text-slate-500", icon: ShieldOff };
    if (cert.not_after < now) return { label: "Expired", color: "text-red-400", icon: ShieldOff };
    const daysLeft = Math.floor((cert.not_after - now) / 86400);
    if (daysLeft < 7) return { label: `${daysLeft}d`, color: "text-orange-400", icon: AlertTriangle };
    if (daysLeft < 30) return { label: `${daysLeft}d`, color: "text-amber-400", icon: AlertTriangle };
    return { label: `${daysLeft}d`, color: "text-emerald-400", icon: ShieldCheck };
  };

  return (
    <div className="max-w-7xl mx-auto space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-xl font-bold text-white">Certificates</h2>
          <p className="text-slate-400 text-sm mt-0.5">
            {isGuest ? "Viewing certificate inventory" : "Scan, manage and monitor TLS certificates"}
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
                <option key={o.id} value={o.id}>{o.name}</option>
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
                <option key={t.id} value={t.id}>{t.name}</option>
              ))}
            </select>
          )}
        </div>
      </div>

      {/* Scan input — hidden for guests */}
      {!isGuest && (
        <div className="bg-slate-800 border border-slate-700 rounded-xl p-4">
          <h3 className="text-sm font-medium text-slate-300 mb-3">Scan a Host</h3>
          <div className="flex gap-2">
            <div className="relative flex-1">
              <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-slate-500" />
              <input
                type="text"
                placeholder="example.com or 192.168.1.0/24"
                value={scanInput}
                onChange={(e) => {
                  const val = e.target.value;
                  setScanInput(val);
                  if (val.trim().length > 0) {
                    const matches = (hosts || [])
                      .filter((h) => h.hostname && h.hostname.toLowerCase().includes(val.toLowerCase()))
                      .slice(0, 6);
                    setSuggestions(matches);
                    setShowSuggestions(matches.length > 0);
                  } else {
                    setSuggestions([]);
                    setShowSuggestions(false);
                  }
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter") { setShowSuggestions(false); handleScan(); }
                  if (e.key === "Escape") setShowSuggestions(false);
                }}
                onBlur={() => setTimeout(() => setShowSuggestions(false), 150)}
                onFocus={() => { if (suggestions.length > 0) setShowSuggestions(true); }}
                disabled={!!activeJobId}
                className="w-full bg-slate-900 border border-slate-600 rounded-lg pl-9 pr-3 py-2.5 text-sm text-white placeholder-slate-500 focus:outline-none focus:border-sky-500 transition-colors disabled:opacity-50"
              />
              {showSuggestions && (
                <div className="absolute top-full left-0 right-0 mt-1 bg-slate-800 border border-slate-700 rounded-lg shadow-xl z-20 overflow-hidden">
                  {suggestions.map((h) => {
                    const cert = h.certificates && h.certificates[0];
                    const now = Date.now() / 1000;
                    const daysLeft = cert ? Math.floor((cert.not_after - now) / 86400) : null;
                    const expired = cert && cert.not_after < now;
                    const color = !cert ? "text-slate-500" : expired ? "text-red-400" : daysLeft < 30 ? "text-amber-400" : "text-emerald-400";
                    return (
                      <button
                        key={h.hostname}
                        onMouseDown={() => {
                          setScanInput(h.hostname);
                          setShowSuggestions(false);
                          setSelectedHost(h);
                        }}
                        className="w-full flex items-center justify-between px-4 py-2.5 hover:bg-slate-700/50 transition-colors text-left"
                      >
                        <div className="flex items-center gap-2">
                          <Globe className="w-3.5 h-3.5 text-slate-500 flex-shrink-0" />
                          <span className="text-white text-sm">{h.hostname}</span>
                          {h.owner_username && (
                            <span className="text-slate-500 text-xs">· {h.owner_username}</span>
                          )}
                        </div>
                        <span className={`text-xs ${color}`}>
                          {!cert ? "No cert" : expired ? "Expired" : `${daysLeft}d`}
                        </span>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
            <button
              onClick={() => { setShowSuggestions(false); handleScan(); }}
              disabled={scanLoading || !!activeJobId || !scanInput.trim()}
              className="flex items-center gap-2 px-4 py-2.5 bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/40 text-white rounded-lg text-sm font-semibold transition-colors"
            >
              {scanLoading ? (
                <>
                  <div className="w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin" />
                  Starting...
                </>
              ) : (
                <>
                  <Scan className="w-4 h-4" />
                  Scan
                </>
              )}
            </button>
          </div>

          {activeJobId && scanJobs[activeJobId] && (
            <div className="mt-3">
              <div className="flex items-center justify-between mb-1.5">
                <span className="text-xs text-slate-400 capitalize">
                  {scanJobs[activeJobId].host} — {scanJobs[activeJobId].stage}
                </span>
                <button
                  onClick={handleCancelScan}
                  className="text-xs text-red-400 hover:text-red-300 font-medium transition-colors"
                >
                  Cancel
                </button>
              </div>
              <div className="w-full h-1.5 bg-slate-700 rounded-full overflow-hidden">
                <div
                  className="h-full bg-sky-500 rounded-full transition-all duration-300"
                  style={{ width: `${scanJobs[activeJobId].progress}%` }}
                />
              </div>
            </div>
          )}

          {scanMsg && (
            <p className={`mt-2 text-sm ${scanMsg.type === "success" ? "text-emerald-400" : "text-red-400"}`}>
              {scanMsg.text}
            </p>
          )}
        </div>
      )}

      {/* Filters */}
      <div className="flex items-center gap-2 flex-wrap">
        <Search className="w-4 h-4 text-slate-500" />
        <input
          type="text"
          placeholder="Search hostname or IP..."
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          className="bg-slate-800 border border-slate-700 rounded-lg px-3 py-1.5 text-sm text-white placeholder-slate-500 focus:outline-none focus:border-sky-500 w-56"
        />
        {search && (
          <button onClick={() => setSearch("")} className="text-slate-500 hover:text-white">
            <X className="w-4 h-4" />
          </button>
        )}
        <div className="flex items-center gap-1 ml-2">
          {[
            { key: "all", label: "All" },
            { key: "valid", label: "Valid" },
            { key: "expiring", label: "Expiring" },
            { key: "expired", label: "Expired" },
            { key: "unclaimed", label: "Unclaimed" },
          ].map(({ key, label }) => (
            <button
              key={key}
              onClick={() => setFilter(key)}
              className={`px-3 py-1.5 rounded-lg text-xs font-medium transition-colors ${
                filter === key
                  ? "bg-sky-500 text-white"
                  : "bg-slate-800 border border-slate-700 text-slate-400 hover:text-white"
              }`}
            >
              {label}
            </button>
          ))}
        </div>
        <span className="ml-auto text-slate-500 text-xs">
          {filteredHosts.length} of {hosts.length} certificates
        </span>
      </div>

      {/* Certificate table */}
      {loading ? (
        <div className="bg-slate-800 border border-slate-700 rounded-xl flex items-center justify-center py-20">
          <div className="flex items-center gap-3 text-slate-400">
            <div className="w-5 h-5 border-2 border-sky-500 border-t-transparent rounded-full animate-spin" />
            Loading certificates...
          </div>
        </div>
      ) : filteredHosts.length === 0 ? (
        <div className="bg-slate-800 border border-slate-700 rounded-xl flex flex-col items-center justify-center py-20 gap-3">
          <Globe className="w-10 h-10 text-slate-600" />
          <p className="text-slate-400 text-sm">No certificates found</p>
        </div>
      ) : (
        <div className="bg-slate-800 border border-slate-700 rounded-xl overflow-hidden">
          <table className="w-full">
            <thead>
              <tr className="border-b border-slate-700">
                <th className="text-left px-4 py-3 text-slate-400 font-medium text-xs">Hostname</th>
                <th className="text-left px-4 py-3 text-slate-400 font-medium text-xs">Status</th>
                <th className="text-left px-4 py-3 text-slate-400 font-medium text-xs">Expiry</th>
                <th className="text-left px-4 py-3 text-slate-400 font-medium text-xs">Issuer</th>
                <th className="text-left px-4 py-3 text-slate-400 font-medium text-xs">Owner</th>
                <th className="text-left px-4 py-3 text-slate-400 font-medium text-xs">Last Scan</th>
                <th className="px-4 py-3 text-right">
                  <button
                    onClick={handleExportCSV}
                    className="flex items-center gap-1 px-2 py-1 bg-slate-700 hover:bg-slate-600 text-slate-400 hover:text-white rounded text-xs transition-colors ml-auto"
                  >
                    <Download className="w-3 h-3" />
                    CSV
                  </button>
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-700/50">
              {filteredHosts.map((h) => {
                const cert = h.certificates && h.certificates[0];
                const now = Date.now() / 1000;
                const daysLeft = cert ? Math.floor((cert.not_after - now) / 86400) : null;
                const expired = cert && cert.not_after < now;
                const expiringSoon = cert && !expired && daysLeft < 30;
                const status = certStatus(h);
                const StatusIcon = status.icon;

                return (
                  <tr
                    key={h.hostname}
                    onClick={() => setSelectedHost(h)}
                    className="hover:bg-slate-700/30 cursor-pointer transition-colors"
                  >
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-2">
                        <Globe className="w-3.5 h-3.5 text-slate-500 flex-shrink-0" />
                        <span className="text-white text-sm font-medium">{h.hostname}</span>
                      </div>
                      {h.ips && h.ips.length > 0 && (
                        <p className="text-slate-500 text-xs mt-0.5 pl-5">
                          {h.ips.slice(0, 2).join(", ")}
                          {h.ips.length > 2 ? ` +${h.ips.length - 2}` : ""}
                        </p>
                      )}
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-1.5">
                        <StatusIcon className={`w-3.5 h-3.5 ${status.color}`} />
                        <span className={`text-xs font-medium ${status.color}`}>{status.label}</span>
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      {cert ? (
                        <div>
                          <p className={`text-xs font-medium ${expired ? "text-red-400" : expiringSoon ? "text-amber-400" : "text-slate-300"}`}>
                            {format(new Date(cert.not_after * 1000), "MMM d, yyyy")}
                          </p>
                          <p className="text-slate-500 text-xs">
                            {expired ? "Expired" : `${daysLeft}d left`}
                          </p>
                        </div>
                      ) : (
                        <span className="text-slate-500 text-xs">—</span>
                      )}
                    </td>
                    <td className="px-4 py-3">
                      <span className="text-slate-400 text-xs truncate max-w-32 block">
                        {cert ? cert.issuer || "—" : "—"}
                      </span>
                    </td>
                    <td className="px-4 py-3">
                      {h.owner_team_id ? (
                        <span className="text-xs text-emerald-400">{h.owner_team_name || "Team"}</span>
                      ) : (
                        <span className="text-xs text-slate-500">Unclaimed</span>
                      )}
                    </td>
                    <td className="px-4 py-3">
                      <span className="text-slate-500 text-xs">
                        {h.scan_time ? format(new Date(h.scan_time), "MMM d") : "—"}
                      </span>
                    </td>
                    <td className="px-4 py-3">
                      {!isGuest && (
                        <button
                          onClick={(e) => handleDeleteCert(h, e)}
                          className="p-1 text-slate-600 hover:text-red-400 transition-colors"
                        >
                          <X className="w-3.5 h-3.5" />
                        </button>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}

      {selectedHost && (
        <HostDetail
          host={selectedHost}
          onClose={() => setSelectedHost(null)}
          user={user}
          onHostUpdated={() => loadData(true)}
        />
      )}

      {deleteDialog && (
        <ConfirmDialog
          title="Delete Certificate"
          message={`Remove ${deleteDialog.host.hostname} from the certificate inventory?`}
          confirmLabel="Delete"
          danger={true}
          onConfirm={confirmDelete}
          onCancel={() => setDeleteDialog(null)}
        />
      )}
    </div>
  );
}