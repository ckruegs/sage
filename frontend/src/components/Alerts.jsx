    import React, { useState, useEffect, useCallback } from "react";
    import { scheduleService, orgService } from "../services/api";
    import {
    Plus,
    Trash2,
    Mail,
    Webhook,
    CheckCircle,
    XCircle,
    ChevronDown,
    ChevronUp,
    } from "lucide-react";
    import useTeams from "../hooks/useTeams";
    import Modal from "./ui/Modal";
    import Field from "./ui/Field";
    import ConfirmDialog from "./ui/ConfirmDialog";

    export default function Alerts({ user }) {
    const [orgs, setOrgs] = useState([]);
    const [selectedOrg, setSelectedOrg] = useState(null);
    const [channels, setChannels] = useState([]);
    const [loading, setLoading] = useState(false);
    const [modal, setModal] = useState(null);
    const [confirm, setConfirm] = useState(null);
    const [form, setForm] = useState({});
    const [error, setError] = useState("");
    const [saving, setSaving] = useState(false);
    const [recipientInput, setRecipientInput] = useState("");
    const teams = useTeams(user);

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

    const orgId = user?.is_super_admin ? selectedOrg : user?.org_id;

    const loadChannels = useCallback(async () => {
    if (!orgId) return;
    setLoading(true);
    try {
        const data = await scheduleService.listChannels(orgId);
        setChannels(data || []);
    } catch (err) {
        console.error("Failed to load alert channels:", err);
    } finally {
        setLoading(false);
    }
    }, [orgId]);

    useEffect(() => {
    loadChannels();
    }, [loadChannels]);

    const openModal = (type) => {
    setModal(type);
    setForm({ type, enabled: true, recipients: [] });
    setRecipientInput("");
    setError("");
    };

    const closeModal = () => {
    setModal(null);
    setForm({});
    setError("");
    setRecipientInput("");
    };

    const addRecipient = () => {
    const email = recipientInput.trim();
    if (!email || !email.includes("@")) return;
    if ((form.recipients || []).includes(email)) return;
    setForm((p) => ({ ...p, recipients: [...(p.recipients || []), email] }));
    setRecipientInput("");
    };

    const removeRecipient = (email) => {
    setForm((p) => ({
        ...p,
        recipients: p.recipients.filter((r) => r !== email),
    }));
    };

    const handleSave = async () => {
    setSaving(true);
    setError("");
    try {
        if (!form.name?.trim()) {
        setError("Name is required");
        return;
        }
        if (form.type === "email" && (!form.recipients || form.recipients.length === 0)) {
        setError("At least one recipient is required");
        return;
        }
        if (form.type === "webhook" && !form.webhook_url?.trim()) {
        setError("Webhook URL is required");
        return;
        }

        const payload = {
        name: form.name,
        type: form.type,
        enabled: true,
        ...(form.type === "email" && {
            recipients: form.recipients,
            smtp_config: form.smtp_host ? {
            host: form.smtp_host,
            port: parseInt(form.smtp_port) || 587,
            username: form.smtp_username,
            password: form.smtp_password,
            from_address: form.smtp_from,
            from_name: form.smtp_from_name || "Sage",
            tls: form.smtp_tls === true,
            } : null,
        }),
        ...(form.type === "webhook" && {
            webhook_config: {
            url: form.webhook_url,
            secret: form.webhook_secret || "",
            headers: {},
            },
        }),
        };

        await scheduleService.createChannel(orgId, payload);
        closeModal();
        loadChannels();
    } catch (err) {
        setError(err.response?.data?.error || "Failed to create channel");
    } finally {
        setSaving(false);
    }
    };

    const handleDelete = (channelId, channelName) => {
    setConfirm({
        title: "Delete Alert Channel",
        message: `Delete "${channelName}"? Any alert rules using this channel will stop sending notifications.`,
        confirmLabel: "Delete",
        danger: true,
        onConfirm: async () => {
        setConfirm(null);
        try {
            await scheduleService.deleteChannel(orgId, channelId);
            setChannels((prev) => prev.filter((c) => c.id !== channelId));
        } catch (err) {
            alert(err.response?.data?.error || "Failed to delete channel");
        }
        },
    });
    };

    const isAdmin = user?.is_super_admin || user?.roles?.includes("org_admin") || user?.roles?.includes("team_admin");

    return (
    <div className="max-w-4xl mx-auto space-y-6">
        <div className="flex items-center justify-between">
        <div>
            <h2 className="text-xl font-bold text-white">Alert Channels</h2>
            <p className="text-slate-400 text-sm mt-0.5">
            Configure where certificate alerts are sent
            </p>
        </div>
        <div className="flex items-center gap-2">
            {user.is_super_admin && orgs.length > 0 && (
            <select
                value={selectedOrg || ""}
                onChange={(e) => setSelectedOrg(e.target.value || null)}
                className="bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-white text-sm focus:outline-none focus:border-sky-500"
            >
                <option value="">Select Organization</option>
                {orgs.map((o) => (
                <option key={o.id} value={o.id}>{o.name}</option>
                ))}
            </select>
            )}
            {isAdmin && orgId && (
            <div className="flex gap-2">
                <button
                onClick={() => openModal("email")}
                className="flex items-center gap-2 px-4 py-2 bg-sky-500 hover:bg-sky-400 text-white rounded-lg text-sm font-semibold transition-colors"
                >
                <Mail className="w-4 h-4" /> Email Channel
                </button>
                <button
                onClick={() => openModal("webhook")}
                className="flex items-center gap-2 px-4 py-2 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded-lg text-sm font-semibold transition-colors"
                >
                <Plus className="w-4 h-4" /> Webhook
                </button>
            </div>
            )}
        </div>
        </div>

        {/* Info box */}
        <div className="bg-sky-500/5 border border-sky-500/20 rounded-xl p-4 text-sm text-slate-400">
        <p className="font-medium text-sky-400 mb-1">How alerts work</p>
        <p>Alert channels receive notifications when certificates are expiring or scans fail. Certificate owners are always notified automatically — channels add additional recipients such as team inboxes or ticketing systems.</p>
        </div>

        {/* Channel list */}
        {!orgId ? (
        <div className="bg-slate-800 border border-slate-700 rounded-xl flex items-center justify-center py-20">
            <p className="text-slate-400 text-sm">Select an organization to manage alert channels</p>
        </div>
        ) : loading ? (
        <div className="flex items-center justify-center py-20 text-slate-400">
            <div className="w-5 h-5 border-2 border-sky-500 border-t-transparent rounded-full animate-spin mr-3" />
            Loading...
        </div>
        ) : channels.length === 0 ? (
        <div className="bg-slate-800 border border-slate-700 rounded-xl flex flex-col items-center justify-center py-20 gap-3">
            <Mail className="w-10 h-10 text-slate-600" />
            <p className="text-slate-400 text-sm">No alert channels configured</p>
            {isAdmin && (
            <button
                onClick={() => openModal("email")}
                className="flex items-center gap-2 px-4 py-2 bg-sky-500 hover:bg-sky-400 text-white rounded-lg text-sm font-semibold transition-colors mt-2"
            >
                <Plus className="w-4 h-4" /> Create your first channel
            </button>
            )}
        </div>
        ) : (
        <div className="space-y-3">
            {channels.map((ch) => (
            <div key={ch.id} className="bg-slate-800 border border-slate-700 rounded-xl p-4">
                <div className="flex items-center justify-between">
                <div className="flex items-center gap-3">
                    <div className={`w-9 h-9 rounded-lg flex items-center justify-center border ${
                    ch.type === "email"
                        ? "bg-sky-500/10 border-sky-500/20"
                        : "bg-purple-500/10 border-purple-500/20"
                    }`}>
                    {ch.type === "email"
                        ? <Mail className="w-4 h-4 text-sky-400" />
                        : <Plus className="w-4 h-4 text-purple-400" />
                    }
                    </div>
                    <div>
                    <p className="text-white font-medium">{ch.name}</p>
                    <p className="text-slate-500 text-xs capitalize">{ch.type} channel</p>
                    </div>
                </div>
                <div className="flex items-center gap-3">
                    {ch.enabled
                    ? <span className="flex items-center gap-1 text-xs text-emerald-400"><CheckCircle className="w-3.5 h-3.5" /> Active</span>
                    : <span className="flex items-center gap-1 text-xs text-slate-500"><XCircle className="w-3.5 h-3.5" /> Disabled</span>
                    }
                    {isAdmin && (
                    <button
                        onClick={() => handleDelete(ch.id, ch.name)}
                        className="p-1.5 text-slate-500 hover:text-red-400 transition-colors"
                    >
                        <Trash2 className="w-4 h-4" />
                    </button>
                    )}
                </div>
                </div>

                {/* Recipients */}
                {ch.type === "email" && ch.recipients?.length > 0 && (
                <div className="mt-3 pt-3 border-t border-slate-700">
                    <p className="text-slate-500 text-xs mb-2">Recipients</p>
                    <div className="flex flex-wrap gap-2">
                    {ch.recipients.map((r) => (
                        <span key={r} className="px-2 py-0.5 bg-slate-900 border border-slate-700 rounded text-xs text-slate-300">
                        {r}
                        </span>
                    ))}
                    </div>
                </div>
                )}

                {/* Webhook URL */}
                {ch.type === "webhook" && ch.webhook_config?.url && (
                <div className="mt-3 pt-3 border-t border-slate-700">
                    <p className="text-slate-500 text-xs mb-1">URL</p>
                    <p className="text-slate-300 text-xs font-mono truncate">{ch.webhook_config.url}</p>
                </div>
                )}
            </div>
            ))}
        </div>
        )}

        {/* Email channel modal */}
        {modal === "email" && (
        <Modal title="New Email Channel" onClose={closeModal}>
            <Field
            label="Channel Name"
            value={form.name || ""}
            onChange={(v) => setForm((p) => ({ ...p, name: v }))}
            placeholder="e.g. IT Team Alerts"
            />

            {/* Recipients */}
            <div className="mb-3">
            <label className="text-slate-400 text-xs block mb-1">Recipients</label>
            <div className="flex gap-2 mb-2">
                <input
                type="email"
                value={recipientInput}
                onChange={(e) => setRecipientInput(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && addRecipient()}
                placeholder="email@example.com"
                className="flex-1 bg-slate-900 border border-slate-600 rounded-lg px-3 py-2 text-sm text-white placeholder-slate-500 focus:outline-none focus:border-sky-500"
                />
                <button
                onClick={addRecipient}
                className="px-3 py-2 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded-lg text-sm transition-colors"
                >
                Add
                </button>
            </div>
            {(form.recipients || []).length > 0 && (
                <div className="flex flex-wrap gap-2">
                {form.recipients.map((r) => (
                    <span key={r} className="flex items-center gap-1 px-2 py-0.5 bg-slate-700 rounded text-xs text-slate-300">
                    {r}
                    <button onClick={() => removeRecipient(r)} className="text-slate-500 hover:text-red-400">×</button>
                    </span>
                ))}
                </div>
            )}
            <p className="text-slate-600 text-xs mt-1">Certificate owners are always notified automatically — add extra recipients here.</p>
            </div>

            {/* Optional SMTP override */}
            <details className="mb-3">
            <summary className="text-slate-400 text-xs cursor-pointer hover:text-slate-300 mb-2">
                Custom SMTP (optional — uses platform config if not set)
            </summary>
            <div className="space-y-2 mt-2">
                <Field label="SMTP Host" value={form.smtp_host || ""} onChange={(v) => setForm((p) => ({ ...p, smtp_host: v }))} placeholder="smtp.example.com" />
                <Field label="SMTP Port" value={form.smtp_port || ""} onChange={(v) => setForm((p) => ({ ...p, smtp_port: v }))} placeholder="587" />
                <Field label="Username" value={form.smtp_username || ""} onChange={(v) => setForm((p) => ({ ...p, smtp_username: v }))} placeholder="user@example.com" />
                <Field label="Password" type="password" value={form.smtp_password || ""} onChange={(v) => setForm((p) => ({ ...p, smtp_password: v }))} placeholder="SMTP password" />
                <Field label="From Address" value={form.smtp_from || ""} onChange={(v) => setForm((p) => ({ ...p, smtp_from: v }))} placeholder="alerts@example.com" />
            </div>
            </details>

            {error && <p className="text-red-400 text-sm mb-3">{error}</p>}
            <button
            onClick={handleSave}
            disabled={saving}
            className="w-full bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/50 text-white font-semibold py-2.5 rounded-lg transition-colors text-sm"
            >
            {saving ? "Creating..." : "Create Email Channel"}
            </button>
        </Modal>
        )}

        {/* Webhook channel modal */}
        {modal === "webhook" && (
        <Modal title="New Webhook Channel" onClose={closeModal}>
            <Field
            label="Channel Name"
            value={form.name || ""}
            onChange={(v) => setForm((p) => ({ ...p, name: v }))}
            placeholder="e.g. Teams Notifications"
            />
            <Field
            label="Webhook URL"
            value={form.webhook_url || ""}
            onChange={(v) => setForm((p) => ({ ...p, webhook_url: v }))}
            placeholder="https://..."
            />
            <Field
            label="Secret (optional)"
            value={form.webhook_secret || ""}
            onChange={(v) => setForm((p) => ({ ...p, webhook_secret: v }))}
            placeholder="Used to sign payloads (HMAC-SHA256)"
            />
            {error && <p className="text-red-400 text-sm mb-3">{error}</p>}
            <button
            onClick={handleSave}
            disabled={saving}
            className="w-full bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/50 text-white font-semibold py-2.5 rounded-lg transition-colors text-sm"
            >
            {saving ? "Creating..." : "Create Webhook Channel"}
            </button>
        </Modal>
        )}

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
    </div>
    );
    }