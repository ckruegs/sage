import React, { useState, useEffect } from "react";
import {
  X,
  Globe,
  Clock,
  Shield,
  Server,
  Copy,
  Check,
  ChevronDown,
  ChevronUp,
  AlertTriangle,
} from "lucide-react";
import { format, formatDistanceToNow } from "date-fns";
import { hostsService, orgService } from "../services/api";
import useTeams from "../hooks/useTeams";
import ConfirmDialog from "./ui/ConfirmDialog";

function ExpiryBar({ notBefore, notAfter }) {
  const now = Date.now() / 1000;
  const total = notAfter - notBefore;
  const elapsed = now - notBefore;
  const pct = Math.min(100, Math.max(0, (elapsed / total) * 100));
  const expired = now > notAfter;
  const daysLeft = Math.floor((notAfter - now) / 86400);

  const barColor = expired
    ? "bg-red-500"
    : daysLeft < 7
      ? "bg-orange-500"
      : daysLeft < 30
        ? "bg-amber-500"
        : "bg-emerald-500";

  return (
    <div>
      <div className="flex items-center justify-between mb-1.5">
        <span className="text-slate-500 text-xs">Certificate Lifetime</span>
        <span
          className={`text-xs font-medium ${expired ? "text-red-400" : daysLeft < 30 ? "text-amber-400" : "text-emerald-400"}`}
        >
          {expired ? "Expired" : `${daysLeft} days remaining`}
        </span>
      </div>
      <div className="h-1.5 bg-slate-700 rounded-full overflow-hidden">
        <div
          className={`h-full rounded-full transition-all ${barColor}`}
          style={{ width: `${pct}%` }}
        />
      </div>
      <div className="flex justify-between mt-1">
        <span className="text-slate-600 text-xs">
          {format(new Date(notBefore * 1000), "MMM d, yyyy")}
        </span>
        <span className="text-slate-600 text-xs">
          {format(new Date(notAfter * 1000), "MMM d, yyyy")}
        </span>
      </div>
    </div>
  );
}

function CopyButton({ value, label }) {
  const [copied, setCopied] = useState(false);
  const copy = () => {
    navigator.clipboard.writeText(value);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };
  return (
    <button
      onClick={copy}
      className="ml-1 text-slate-600 hover:text-slate-400 transition-colors flex-shrink-0"
      title={`Copy ${label}`}
    >
      {copied ? (
        <Check className="w-3 h-3 text-emerald-400" />
      ) : (
        <Copy className="w-3 h-3" />
      )}
    </button>
  );
}

function Field({ label, value, mono = false }) {
  if (!value) return null;
  return (
    <div>
      <p className="text-slate-500 text-xs mb-0.5">{label}</p>
      <div className="flex items-start gap-1">
        <p
          className={`text-white text-sm break-all flex-1 ${mono ? "font-mono text-xs" : ""}`}
        >
          {value}
        </p>
        <CopyButton value={value} label={label} />
      </div>
    </div>
  );
}

function CertCard({ cert, index, chainLength }) {
  const [showAllSANs, setShowAllSANs] = useState(false);
  const now = Date.now() / 1000;
  const expired = cert.not_after < now;
  const daysLeft = Math.floor((cert.not_after - now) / 86400);
  const expiringSoon = !expired && daysLeft < 30;

  const chainLabel =
    chainLength === 1
      ? "Leaf Certificate"
      : index === 0
        ? "Leaf Certificate"
        : index === chainLength - 1
          ? "Root Certificate"
          : `Intermediate ${index}`;

  const statusColor = expired
    ? "text-red-400 bg-red-500/10 border-red-500/20"
    : expiringSoon
      ? "text-amber-400 bg-amber-500/10 border-amber-500/20"
      : "text-emerald-400 bg-emerald-500/10 border-emerald-500/20";

  const statusLabel = expired
    ? "Expired"
    : expiringSoon
      ? `${daysLeft}d left`
      : `Valid · ${daysLeft}d`;
  const visibleSANs = showAllSANs
    ? cert.dns_names
    : cert.dns_names?.slice(0, 6);

  return (
    <div className="bg-slate-900 border border-slate-700 rounded-xl p-4 space-y-4">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <span className="text-slate-400 text-xs font-medium">
            {chainLabel}
          </span>
          {index === 0 && expired && (
            <AlertTriangle className="w-3.5 h-3.5 text-red-400" />
          )}
          {index === 0 && expiringSoon && (
            <AlertTriangle className="w-3.5 h-3.5 text-amber-400" />
          )}
        </div>
        <span
          className={`px-2 py-0.5 rounded-full text-xs border ${statusColor}`}
        >
          {statusLabel}
        </span>
      </div>

      <ExpiryBar notBefore={cert.not_before} notAfter={cert.not_after} />

      <div className="space-y-3">
        <Field label="Subject" value={cert.subject} />
        <Field label="Issuer" value={cert.issuer} />
        <Field label="Serial Number" value={cert.serial_number} mono />
        <Field label="Signature Algorithm" value={cert.signature_algorithm} />
      </div>

      {cert.dns_names?.length > 0 && (
        <div>
          <p className="text-slate-500 text-xs mb-1.5">
            Subject Alternative Names ({cert.dns_names.length})
          </p>
          <div className="flex flex-wrap gap-1">
            {visibleSANs.map((name) => (
              <span
                key={name}
                className="px-2 py-0.5 bg-slate-800 border border-slate-700 rounded text-xs text-slate-300 font-mono"
              >
                {name}
              </span>
            ))}
          </div>
          {cert.dns_names.length > 6 && (
            <button
              onClick={() => setShowAllSANs((p) => !p)}
              className="flex items-center gap-1 mt-2 text-xs text-sky-400 hover:text-sky-300 transition-colors"
            >
              {showAllSANs ? (
                <ChevronUp className="w-3 h-3" />
              ) : (
                <ChevronDown className="w-3 h-3" />
              )}
              {showAllSANs
                ? "Show less"
                : `Show ${cert.dns_names.length - 6} more`}
            </button>
          )}
        </div>
      )}

      <button
        onClick={() =>
          navigator.clipboard.writeText(JSON.stringify(cert, null, 2))
        }
        className="flex items-center gap-1.5 text-xs text-slate-500 hover:text-slate-300 transition-colors pt-1 border-t border-slate-700/50 w-full"
      >
        <Copy className="w-3 h-3" />
        Copy full JSON
      </button>
    </div>
  );
}

export default function HostDetail({ host, onClose, user, onHostUpdated }) {
  const [claiming, setClaiming] = useState(false);
  const [claimError, setClaimError] = useState(null);
  const [showClaimModal, setShowClaimModal] = useState(false);
  const [claimTeamId, setClaimTeamId] = useState("");
  const [deleting, setDeleting] = useState(false);
  const [confirm, setConfirm] = useState(null);
  const [showAssignModal, setShowAssignModal] = useState(false);
  const [assignType, setAssignType] = useState("team");
  const [assignUserId, setAssignUserId] = useState("");
  const [assignTeamId, setAssignTeamId] = useState("");
  const [assignError, setAssignError] = useState("");
  const [assigning, setAssigning] = useState(false);
  const [orgUsers, setOrgUsers] = useState([]);
  const [orgUsersLoading, setOrgUsersLoading] = useState(false);
  const [certOrgTeams, setCertOrgTeams] = useState([]);
  const teams = useTeams(user);

  useEffect(() => {
    if (!showAssignModal || !host) return;
    const orgId = user?.is_super_admin ? host.org_id : user?.org_id;
    if (!orgId) return;
    setOrgUsersLoading(true);
    Promise.all([
      orgService.listUsers(orgId).catch(() => []),
      orgService.listTeams(orgId).catch(() => []),
    ])
      .then(([users, fetchedTeams]) => {
        setOrgUsers(users || []);
        setCertOrgTeams(fetchedTeams || []);
      })
      .finally(() => setOrgUsersLoading(false));
  }, [showAssignModal, host, user]);

  useEffect(() => {
    if (!showClaimModal || !host) return;
    const orgId = user.is_super_admin ? host.org_id : user.org_id;
    if (!orgId) return;
    orgService
      .listTeams(orgId)
      .then((data) => setCertOrgTeams(data || []))
      .catch(() => setCertOrgTeams([]));
  }, [showClaimModal, host, user]);

  if (!host) return null;

  const isUnclaimed = !host.owner_id && !host.owner_team_id;
  const isAdmin = user?.is_super_admin || user?.roles?.includes("org_admin");

  const canModify =
    isAdmin ||
    (host.owner_team_id && teams.some((t) => t.id === host.owner_team_id));

  const handleClaim = async () => {
    setClaiming(true);
    setClaimError(null);
    try {
      await hostsService.claim(host.hostname, "team", claimTeamId);
      setShowClaimModal(false);
      onHostUpdated?.();
    } catch (err) {
      setClaimError(err.response?.data?.error || "Failed to assign");
    } finally {
      setClaiming(false);
    }
  };

  const handleDelete = () => {
    setConfirm({
      title: "Delete Certificate",
      message: `Remove ${host.hostname} from the certificate inventory? This cannot be undone.`,
      confirmLabel: "Delete",
      danger: true,
      onConfirm: async () => {
        setConfirm(null);
        setDeleting(true);
        try {
          await hostsService.delete(host.hostname);
          onHostUpdated?.();
          onClose();
        } catch (err) {
          alert(err.response?.data?.error || "Failed to delete");
        } finally {
          setDeleting(false);
        }
      },
    });
  };

  const handleUnclaim = () => {
    setConfirm({
      title: "Release Ownership",
      message: `Release team ownership of ${host.hostname}? It will become unclaimed.`,
      confirmLabel: "Release",
      danger: false,
      onConfirm: async () => {
        setConfirm(null);
        try {
          await hostsService.unclaim(host.hostname);
          onHostUpdated?.();
          onClose();
        } catch (err) {
          alert(err.response?.data?.error || "Failed to unclaim");
        }
      },
    });
  };

  const handleAssign = async () => {
    setAssignError("");
    if (!assignTeamId) {
      setAssignError("Please select a team");
      return;
    }
    setAssigning(true);
    try {
      await hostsService.assign(host.hostname, "team", undefined, assignTeamId);
      setShowAssignModal(false);
      onHostUpdated?.();
    } catch (err) {
      setAssignError(err.response?.data?.error || "Failed to assign");
    } finally {
      setAssigning(false);
    }
  };

  const primaryCert = host.certificates?.[0];
  const now = Date.now() / 1000;
  const expired = primaryCert && primaryCert.not_after < now;
  const daysLeft = primaryCert
    ? Math.floor((primaryCert.not_after - now) / 86400)
    : null;
  const expiringSoon = primaryCert && !expired && daysLeft < 30;

  return (
    <>
      <div
        className="fixed inset-0 bg-black/50 backdrop-blur-sm z-40"
        onClick={onClose}
      />
      <div className="fixed right-0 top-0 h-full w-full max-w-lg bg-slate-800 border-l border-slate-700 z-50 flex flex-col shadow-2xl">
        {/* Header */}
        <div className="flex items-center justify-between px-5 py-4 border-b border-slate-700">
          <div className="flex items-center gap-3 min-w-0">
            <div
              className={`w-9 h-9 rounded-lg flex items-center justify-center flex-shrink-0 border ${
                expired
                  ? "bg-red-500/10 border-red-500/20"
                  : expiringSoon
                    ? "bg-amber-500/10 border-amber-500/20"
                    : "bg-sky-500/10 border-sky-500/20"
              }`}
            >
              <Globe
                className={`w-4 h-4 ${expired ? "text-red-400" : expiringSoon ? "text-amber-400" : "text-sky-400"}`}
              />
            </div>
            <div className="min-w-0">
              <h2 className="text-white font-semibold truncate">
                {host.hostname}
              </h2>
              <p className="text-slate-400 text-xs">
                {host.ips?.length || 0} IP{host.ips?.length !== 1 ? "s" : ""} ·{" "}
                {host.certificates?.length || 0} cert
                {host.certificates?.length !== 1 ? "s" : ""} in chain
              </p>
            </div>
          </div>
          <button
            onClick={onClose}
            className="text-slate-400 hover:text-white transition-colors ml-3 flex-shrink-0"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-4">
          {/* Quick stats */}
          <div className="grid grid-cols-3 gap-3">
            <div className="bg-slate-900 border border-slate-700 rounded-xl p-3">
              <div className="flex items-center gap-1.5 mb-1">
                <Clock className="w-3.5 h-3.5 text-slate-500" />
                <span className="text-slate-500 text-xs">Last Scan</span>
              </div>
              <p className="text-white text-xs font-medium">
                {host.scan_time
                  ? formatDistanceToNow(new Date(host.scan_time), {
                      addSuffix: true,
                    })
                  : "—"}
              </p>
            </div>
            <div className="bg-slate-900 border border-slate-700 rounded-xl p-3">
              <div className="flex items-center gap-1.5 mb-1">
                <Shield className="w-3.5 h-3.5 text-slate-500" />
                <span className="text-slate-500 text-xs">Scans</span>
              </div>
              <p className="text-white text-xs font-medium">
                {host.metadata?.scan_count || 0}
              </p>
            </div>
            <div className="bg-slate-900 border border-slate-700 rounded-xl p-3">
              <div className="flex items-center gap-1.5 mb-1">
                <Server className="w-3.5 h-3.5 text-slate-500" />
                <span className="text-slate-500 text-xs">IPs</span>
              </div>
              <p className="text-white text-xs font-medium">
                {host.ips?.length || 0}
              </p>
            </div>
          </div>

          {/* Ownership */}
          <div className="bg-slate-900 border border-slate-700 rounded-xl p-4 flex items-center justify-between">
            <div>
              <p className="text-slate-500 text-xs mb-0.5">Ownership</p>
              <p className="text-white text-sm font-medium">
                {host.owner_team_id ? "Team Owned" : "Unclaimed"}
              </p>
              {host.owner_username && (
                <p className="text-slate-500 text-xs mt-0.5">
                  Contact: {host.owner_username}
                </p>
              )}
            </div>
            <div className="flex gap-2">
              {isUnclaimed && !isAdmin && (
                <button
                  onClick={() => {
                    setClaimTeamId("");
                    setShowClaimModal(true);
                  }}
                  className="px-3 py-1.5 bg-sky-500 hover:bg-sky-400 text-white rounded-lg text-xs font-semibold transition-colors"
                >
                  Assign to Team
                </button>
              )}
              {isAdmin && (
                <button
                  onClick={() => {
                    setAssignType("team");
                    setAssignUserId("");
                    setAssignTeamId("");
                    setAssignError("");
                    setShowAssignModal(true);
                  }}
                  className="px-3 py-1.5 bg-sky-500/10 hover:bg-sky-500/20 text-sky-400 border border-sky-500/20 rounded-lg text-xs font-semibold transition-colors"
                >
                  Assign
                </button>
              )}
              {!isUnclaimed && canModify && (
                <button
                  onClick={handleUnclaim}
                  className="px-3 py-1.5 bg-slate-700 hover:bg-slate-600 text-slate-300 border border-slate-600 rounded-lg text-xs font-semibold transition-colors"
                >
                  Release
                </button>
              )}
              {canModify && (
                <button
                  onClick={handleDelete}
                  disabled={deleting}
                  className="px-3 py-1.5 bg-red-500/10 hover:bg-red-500/20 text-red-400 border border-red-500/20 rounded-lg text-xs font-semibold transition-colors disabled:opacity-50"
                >
                  {deleting ? "Deleting..." : "Delete"}
                </button>
              )}
            </div>
          </div>

          {/* Assign to Team modal (for non-admins) */}
          {showClaimModal && (
            <div className="bg-slate-900 border border-sky-500/30 rounded-xl p-4 space-y-3">
              <p className="text-white text-sm font-medium">Assign to team</p>
              <select
                value={claimTeamId}
                onChange={(e) => setClaimTeamId(e.target.value)}
                className="w-full bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-white text-sm focus:outline-none focus:border-sky-500"
              >
                <option value="">Select a team</option>
                {certOrgTeams.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name}
                  </option>
                ))}
              </select>
              {claimError && (
                <p className="text-red-400 text-xs">{claimError}</p>
              )}
              <div className="flex gap-2">
                <button
                  onClick={handleClaim}
                  disabled={claiming || !claimTeamId}
                  className="flex-1 py-2 bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/40 text-white rounded-lg text-xs font-semibold transition-colors"
                >
                  {claiming ? "Assigning..." : "Assign to Team"}
                </button>
                <button
                  onClick={() => setShowClaimModal(false)}
                  className="flex-1 py-2 bg-slate-800 hover:bg-slate-700 text-slate-400 rounded-lg text-xs font-medium transition-colors"
                >
                  Cancel
                </button>
              </div>
            </div>
          )}

          {/* Admin assign modal */}
          {showAssignModal && (
            <div className="bg-slate-900 border border-sky-500/30 rounded-xl p-4 space-y-3">
              <p className="text-white text-sm font-medium">Assign ownership</p>
              <div className="flex gap-2">
                <button
                  onClick={() => setAssignType("team")}
                  className={`flex-1 py-2 rounded-lg text-xs font-medium transition-colors ${assignType === "team" ? "bg-sky-500 text-white" : "bg-slate-800 text-slate-400 hover:text-white"}`}
                >
                  Assign to team
                </button>
              </div>

              {assignType === "team" && (
                <select
                  value={assignTeamId}
                  onChange={(e) => setAssignTeamId(e.target.value)}
                  className="w-full bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-white text-sm focus:outline-none focus:border-sky-500"
                >
                  <option value="">Select a team</option>
                  {certOrgTeams.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name}
                    </option>
                  ))}
                </select>
              )}

              {assignError && (
                <p className="text-red-400 text-xs">{assignError}</p>
              )}

              <div className="flex gap-2">
                <button
                  onClick={handleAssign}
                  disabled={
                    assigning ||
                    (assignType === "team" && !assignTeamId) ||
                    (assignType === "user" && !assignUserId)
                  }
                  className="flex-1 py-2 bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/40 text-white rounded-lg text-xs font-semibold transition-colors"
                >
                  {assigning ? "Assigning..." : "Confirm"}
                </button>
                <button
                  onClick={() => setShowAssignModal(false)}
                  className="flex-1 py-2 bg-slate-800 hover:bg-slate-700 text-slate-400 rounded-lg text-xs font-medium transition-colors"
                >
                  Cancel
                </button>
              </div>
            </div>
          )}

          {/* IP addresses */}
          {host.ips?.length > 0 && (
            <div className="bg-slate-900 border border-slate-700 rounded-xl p-4">
              <p className="text-slate-400 text-xs font-medium mb-2">
                IP Addresses
              </p>
              <div className="flex flex-wrap gap-2">
                {host.ips.map((ip) => (
                  <div
                    key={ip}
                    className="flex items-center gap-1 px-2 py-1 bg-slate-800 border border-slate-700 rounded-lg"
                  >
                    <span className="text-xs text-slate-300 font-mono">
                      {ip}
                    </span>
                    <CopyButton value={ip} label="IP" />
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* Certificates */}
          <div>
            <h3 className="text-slate-400 text-sm font-medium mb-3">
              Certificate Chain ({host.certificates?.length || 0})
            </h3>
            {host.certificates?.length > 0 ? (
              <div className="space-y-3">
                {host.certificates.map((cert, i) => (
                  <CertCard
                    key={i}
                    cert={cert}
                    index={i}
                    chainLength={host.certificates.length}
                  />
                ))}
              </div>
            ) : (
              <div className="text-center py-8 text-slate-500 text-sm bg-slate-900 border border-slate-700 rounded-xl">
                No certificate data available
              </div>
            )}
          </div>
        </div>
      </div>

      {confirm && (
        <ConfirmDialog
          title={confirm.title}
          message={confirm.message}
          confirmLabel={confirm.confirmLabel}
          danger={confirm.danger}
          onConfirm={confirm.onConfirm}
          onCancel={() => setConfirm(null)}
        />
      )}
    </>
  );
}
