import React, { useState, useEffect } from "react";
import { scheduleService, orgService } from "../services/api";
import {
  Plus,
  Play,
  Trash2,
  ToggleLeft,
  ToggleRight,
  Clock,
  X,
  ChevronDown,
  ChevronUp,
} from "lucide-react";

function Modal({ title, onClose, children }) {
  return (
    <div className="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4">
      <div className="bg-slate-800 border border-slate-700 rounded-2xl w-full max-w-lg shadow-2xl max-h-[90vh] overflow-y-auto">
        <div className="flex items-center justify-between px-5 py-4 border-b border-slate-700 sticky top-0 bg-slate-800">
          <h3 className="text-white font-semibold">{title}</h3>
          <button
            onClick={onClose}
            className="text-slate-400 hover:text-white transition-colors"
          >
            <X className="w-5 h-5" />
          </button>
        </div>
        <div className="p-5">{children}</div>
      </div>
    </div>
  );
}

function Field({ label, children, hint }) {
  return (
    <div className="mb-4">
      <label className="block text-sm text-slate-400 mb-1.5">{label}</label>
      {children}
      {hint && <p className="text-slate-500 text-xs mt-1">{hint}</p>}
    </div>
  );
}

function StatusBadge({ status }) {
  const colors = {
    running: "bg-sky-500/20 text-sky-400 border-sky-500/30",
    completed: "bg-emerald-500/20 text-emerald-400 border-emerald-500/30",
    failed: "bg-red-500/20 text-red-400 border-red-500/30",
  };
  return (
    <span
      className={`px-2 py-0.5 rounded-full text-xs border ${colors[status] || "bg-slate-700 text-slate-400"}`}
    >
      {status}
    </span>
  );
}

export default function Schedules({ user }) {
  const [orgs, setOrgs] = useState([]);
  const [selectedOrg, setSelectedOrg] = useState(null);
  const [schedules, setSchedules] = useState([]);
  const [loading, setLoading] = useState(true);
  const [modal, setModal] = useState(null);
  const [expandedRuns, setExpandedRuns] = useState(null);
  const [runs, setRuns] = useState([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [runningSchedule, setRunningSchedule] = useState(null);
  const [form, setForm] = useState({
    name: "",
    targets: "",
    exclusions: "",
    ports: "443",
    interval: "24h",
    mode: "normal",
    concurrency: 5,
    alert_days: "90,30,14,7,1",
    enabled: true,
    team_id: "",
    window_enabled: false,
    window_timezone: "America/Chicago",
    window_days: "mon,tue,wed,thu,fri",
    window_start: "02:00",
    window_end: "06:00",
  });

  useEffect(() => {
    if (user?.is_super_admin) {
      orgService
        .listOrgs()
        .then((data) => {
          setOrgs(data || []);
          if (data?.length > 0) setSelectedOrg(data[0]);
        })
        .finally(() => setLoading(false));
    } else {
      // Non-super-admin: use their own org
      setSelectedOrg({ id: user?.org_id, name: "My Organization" });
      setLoading(false);
    }
  }, [user]);

  useEffect(() => {
    if (!selectedOrg) return;
    scheduleService
      .list(selectedOrg.id)
      .then((data) => setSchedules(data || []));
  }, [selectedOrg]);

  const openCreate = () => {
    setModal("create");
    setError("");
  };
  const closeModal = () => {
    setModal(null);
    setError("");
  };

  const handleCreate = async () => {
    setSaving(true);
    setError("");
    try {
      const data = {
        name: form.name,
        targets: form.targets
          .split("\n")
          .map((t) => t.trim())
          .filter(Boolean),
        exclusions: form.exclusions
          .split("\n")
          .map((t) => t.trim())
          .filter(Boolean),
        ports: form.ports
          .split(",")
          .map((p) => parseInt(p.trim()))
          .filter(Boolean),
        interval: form.interval,
        mode: form.mode,
        concurrency: parseInt(form.concurrency),
        alert_days: form.alert_days
          .split(",")
          .map((d) => parseInt(d.trim()))
          .filter(Boolean),
        enabled: form.enabled,
        team_id: form.team_id || undefined,
        window: {
          enabled: form.window_enabled,
          timezone: form.window_timezone,
          days: form.window_days.split(",").map((d) => d.trim()),
          start_time: form.window_start,
          end_time: form.window_end,
        },
      };
      const created = await scheduleService.create(selectedOrg.id, data);
      setSchedules((prev) => [created, ...prev]);
      closeModal();
    } catch (err) {
      setError(err.response?.data?.error || "Failed to create schedule");
    } finally {
      setSaving(false);
    }
  };

  const handleToggle = async (schedule) => {
    try {
      await scheduleService.toggle(
        selectedOrg.id,
        schedule.id,
        !schedule.enabled,
      );
      setSchedules((prev) =>
        prev.map((s) =>
          s.id === schedule.id ? { ...s, enabled: !s.enabled } : s,
        ),
      );
    } catch (err) {
      alert(err.response?.data?.error || "Failed to toggle schedule");
    }
  };

  const handleRunNow = async (schedule) => {
    setRunningSchedule(schedule.id);

    try {
      await scheduleService.runNow(selectedOrg.id, schedule.id);
      setTimeout(async () => {
        try {
          const scheduleData = await scheduleService.list(selectedOrg.id);
          console.log("Refreshed schedules:", scheduleData);
          setSchedules(scheduleData || []);
          if (expandedRuns === schedule.id) {
            const runsData = await scheduleService.listRuns(
              selectedOrg.id,
              schedule.id,
            );
            setRuns(runsData || []);
          }
        } catch (e) {
          console.error("Refresh failed", e);
        } finally {
          setRunningSchedule(null);
        }
      }, 5000);
    } catch (err) {
      setRunningSchedule(null);
      console.error("Run failed:", err.response?.data || err.message);
    }
  };

  const handleDelete = async (schedule) => {
    if (!window.confirm(`Delete schedule "${schedule.name}"?`)) return;
    try {
      await scheduleService.delete(selectedOrg.id, schedule.id);
      setSchedules((prev) => prev.filter((s) => s.id !== schedule.id));
    } catch (err) {
      alert(err.response?.data?.error || "Failed to delete schedule");
    }
  };

  const handleViewRuns = async (schedule) => {
    if (expandedRuns === schedule.id) {
      setExpandedRuns(null);
      return;
    }
    const data = await scheduleService.listRuns(selectedOrg.id, schedule.id);
    setRuns(data || []);
    setExpandedRuns(schedule.id);
  };

  const setF = (key, val) => setForm((prev) => ({ ...prev, [key]: val }));

  if (loading)
    return (
      <div className="flex items-center justify-center py-20 text-slate-400">
        <div className="w-5 h-5 border-2 border-sky-500 border-t-transparent rounded-full animate-spin mr-3" />
        Loading...
      </div>
    );

  return (
    <div className="max-w-7xl mx-auto">
      <div className="flex items-center justify-between mb-6">
        <div>
          <h2 className="text-xl font-bold text-white">Scheduled Scans</h2>
          <p className="text-slate-400 text-sm mt-0.5">
            Automate certificate scanning on a schedule
          </p>
        </div>
        <div className="flex items-center gap-3">
          {user?.is_super_admin && orgs.length > 0 && (
            <select
              value={selectedOrg?.id || ""}
              onChange={(e) =>
                setSelectedOrg(orgs.find((o) => o.id === e.target.value))
              }
              className="bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-white text-sm focus:outline-none focus:border-sky-500"
            >
              {orgs.map((org) => (
                <option key={org.id} value={org.id}>
                  {org.name}
                </option>
              ))}
            </select>
          )}
          <button
            onClick={openCreate}
            className="flex items-center gap-2 px-4 py-2 bg-sky-500 hover:bg-sky-400 text-white rounded-lg text-sm font-semibold transition-colors"
          >
            <Plus className="w-4 h-4" /> New Schedule
          </button>
        </div>
      </div>

      {schedules.length === 0 ? (
        <div className="bg-slate-800 border border-slate-700 rounded-xl flex items-center justify-center py-20">
          <div className="text-center">
            <Clock className="w-10 h-10 text-slate-600 mx-auto mb-3" />
            <p className="text-slate-400 text-sm">No schedules yet</p>
            <p className="text-slate-500 text-xs mt-1">
              Create a schedule to automate certificate scanning
            </p>
          </div>
        </div>
      ) : (
        <div className="space-y-3">
          {schedules.map((schedule) => (
            <div
              key={schedule.id}
              className="bg-slate-800 border border-slate-700 rounded-xl overflow-hidden"
            >
              <div className="flex items-center gap-4 px-4 py-4">
                <button
                  onClick={() => handleToggle(schedule)}
                  className="flex-shrink-0"
                >
                  {schedule.enabled ? (
                    <ToggleRight className="w-6 h-6 text-sky-400" />
                  ) : (
                    <ToggleLeft className="w-6 h-6 text-slate-500" />
                  )}
                </button>

                <div className="flex-1 min-w-0">
                  <div className="flex items-center gap-2 mb-1">
                    <p className="text-white font-medium">{schedule.name}</p>
                    <span
                      className={`px-2 py-0.5 rounded-full text-xs border ${
                        schedule.enabled
                          ? "bg-emerald-500/20 text-emerald-400 border-emerald-500/30"
                          : "bg-slate-700 text-slate-500 border-slate-600"
                      }`}
                    >
                      {schedule.enabled ? "Active" : "Paused"}
                    </span>
                    <span className="px-2 py-0.5 rounded-full text-xs bg-slate-700 text-slate-400 border border-slate-600">
                      {schedule.interval}
                    </span>
                    <span className="px-2 py-0.5 rounded-full text-xs bg-slate-700 text-slate-400 border border-slate-600">
                      {schedule.mode}
                    </span>
                  </div>
                  <p className="text-slate-500 text-xs">
                    {schedule.targets?.length || 0} targets ·{" "}
                    {schedule.ports?.join(", ")} ·{" "}
                    {schedule.last_run
                      ? `Last run: ${new Date(schedule.last_run).toLocaleString()}`
                      : "Never run"}{" "}
                    ·{" "}
                    {schedule.next_run
                      ? `Next: ${new Date(schedule.next_run).toLocaleString()}`
                      : ""}
                  </p>
                </div>

                <div className="flex items-center gap-2 flex-shrink-0">
                  <button
                    onClick={() => handleViewRuns(schedule)}
                    className="flex items-center gap-1 px-3 py-1.5 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded-lg text-xs transition-colors"
                  >
                    History
                    {expandedRuns === schedule.id ? (
                      <ChevronUp className="w-3 h-3" />
                    ) : (
                      <ChevronDown className="w-3 h-3" />
                    )}
                  </button>
                  <button
                    onClick={() => handleRunNow(schedule)}
                    disabled={runningSchedule === schedule.id}
                    className="flex items-center gap-1 px-3 py-1.5 bg-sky-500/20 hover:bg-sky-500/30 text-sky-400 rounded-lg text-xs transition-colors"
                  >
                    {runningSchedule === schedule.id ? (
                      <>
                        <div className="w-3 h-3 border border-sky-400 border-t-transparent rounded-full animate-spin" />
                        Running...
                      </>
                    ) : (
                      <>
                        <Play className="w-3 h-3" /> Run Now
                      </>
                    )}
                  </button>
                  <button
                    onClick={() => handleDelete(schedule)}
                    className="p-1.5 text-slate-500 hover:text-red-400 transition-colors"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                </div>
              </div>

              {expandedRuns === schedule.id && (
                <div className="border-t border-slate-700 px-4 py-3">
                  <p className="text-slate-400 text-xs font-medium mb-2">
                    Recent Runs
                  </p>
                  {runs.length === 0 ? (
                    <p className="text-slate-500 text-xs">No runs yet</p>
                  ) : (
                    <div className="space-y-2">
                      {runs.map((run) => (
                        <div
                          key={run.id}
                          className="flex items-center gap-3 text-xs"
                        >
                          <StatusBadge status={run.status} />
                          <span className="text-slate-400">
                            {new Date(run.started_at).toLocaleString()}
                          </span>
                          <span className="text-slate-500">
                            {run.triggered_by}
                          </span>
                          <span className="text-emerald-400">
                            {run.successful} ok
                          </span>
                          {run.failed > 0 && (
                            <span className="text-red-400">
                              {run.failed} failed
                            </span>
                          )}
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </div>
          ))}
        </div>
      )}

      {modal === "create" && (
        <Modal title="New Schedule" onClose={closeModal}>
          <Field label="Name">
            <input
              type="text"
              value={form.name}
              onChange={(e) => setF("name", e.target.value)}
              placeholder="Production Web Servers"
              className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-white text-sm focus:outline-none focus:border-sky-500"
            />
          </Field>

          <Field
            label="Targets"
            hint="One per line. Hostnames, IPs, or CIDR ranges (e.g. 192.168.1.0/24)"
          >
            <textarea
              value={form.targets}
              onChange={(e) => setF("targets", e.target.value)}
              placeholder={"example.com\nmail.example.com\n192.168.1.0/24"}
              rows={4}
              className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-white text-sm focus:outline-none focus:border-sky-500 font-mono"
            />
          </Field>

          <Field label="Exclusions" hint="IPs or CIDRs to skip (one per line)">
            <textarea
              value={form.exclusions}
              onChange={(e) => setF("exclusions", e.target.value)}
              placeholder={"192.168.1.100\n10.0.0.0/8"}
              rows={2}
              className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-white text-sm focus:outline-none focus:border-sky-500 font-mono"
            />
          </Field>

          <div className="grid grid-cols-2 gap-3">
            <Field label="Interval">
              <select
                value={form.interval}
                onChange={(e) => setF("interval", e.target.value)}
                className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-white text-sm focus:outline-none focus:border-sky-500"
              >
                <option value="1h">Every hour</option>
                <option value="6h">Every 6 hours</option>
                <option value="12h">Every 12 hours</option>
                <option value="24h">Daily</option>
                <option value="168h">Weekly</option>
                <option value="720h">Monthly</option>
              </select>
            </Field>

            <Field label="Scan Mode">
              <select
                value={form.mode}
                onChange={(e) => setF("mode", e.target.value)}
                className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-white text-sm focus:outline-none focus:border-sky-500"
              >
                <option value="normal">Normal (10 req/s)</option>
                <option value="slow">Slow (1 req/s)</option>
              </select>
            </Field>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <Field label="Ports" hint="Comma separated">
              <input
                type="text"
                value={form.ports}
                onChange={(e) => setF("ports", e.target.value)}
                placeholder="443,8443"
                className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-white text-sm focus:outline-none focus:border-sky-500"
              />
            </Field>

            <Field label="Concurrency">
              <input
                type="number"
                value={form.concurrency}
                onChange={(e) => setF("concurrency", e.target.value)}
                min={1}
                max={20}
                className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-white text-sm focus:outline-none focus:border-sky-500"
              />
            </Field>
          </div>

          <Field
            label="Alert Days"
            hint="Days before expiry to alert (comma separated)"
          >
            <input
              type="text"
              value={form.alert_days}
              onChange={(e) => setF("alert_days", e.target.value)}
              placeholder="90,30,14,7,1"
              className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-white text-sm focus:outline-none focus:border-sky-500"
            />
          </Field>

          <div className="border border-slate-700 rounded-lg p-3 mb-4">
            <div className="flex items-center justify-between mb-3">
              <span className="text-slate-300 text-sm font-medium">
                Scan Window
              </span>
              <button
                type="button"
                onClick={() => setF("window_enabled", !form.window_enabled)}
                className={`text-xs px-2 py-1 rounded ${form.window_enabled ? "bg-sky-500/20 text-sky-400" : "bg-slate-700 text-slate-400"}`}
              >
                {form.window_enabled ? "Enabled" : "Disabled"}
              </button>
            </div>
            {form.window_enabled && (
              <div className="space-y-3">
                <Field label="Timezone">
                  <input
                    type="text"
                    value={form.window_timezone}
                    onChange={(e) => setF("window_timezone", e.target.value)}
                    placeholder="America/Chicago"
                    className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2 text-white text-sm focus:outline-none focus:border-sky-500"
                  />
                </Field>
                <div className="grid grid-cols-2 gap-3">
                  <Field label="Start Time">
                    <input
                      type="time"
                      value={form.window_start}
                      onChange={(e) => setF("window_start", e.target.value)}
                      className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2 text-white text-sm focus:outline-none focus:border-sky-500"
                    />
                  </Field>
                  <Field label="End Time">
                    <input
                      type="time"
                      value={form.window_end}
                      onChange={(e) => setF("window_end", e.target.value)}
                      className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2 text-white text-sm focus:outline-none focus:border-sky-500"
                    />
                  </Field>
                </div>
              </div>
            )}
          </div>

          <div className="flex items-center gap-2 mb-4">
            <input
              type="checkbox"
              id="enabled"
              checked={form.enabled}
              onChange={(e) => setF("enabled", e.target.checked)}
              className="rounded"
            />
            <label htmlFor="enabled" className="text-slate-300 text-sm">
              Enable immediately
            </label>
          </div>

          {error && <p className="text-red-400 text-sm mb-3">{error}</p>}

          <button
            onClick={handleCreate}
            disabled={saving}
            className="w-full bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/50 text-white font-semibold py-2.5 rounded-lg transition-colors text-sm"
          >
            {saving ? "Creating..." : "Create Schedule"}
          </button>
        </Modal>
      )}
    </div>
  );
}
