    import React, { useState } from "react";
    import { X, User, Shield, Users, Key, Check } from "lucide-react";
    import api from "../services/api";
    import useTeams from "../hooks/useTeams";

    export default function ProfileModal({ user, onClose }) {
    const [tab, setTab] = useState("info");
    const [currentPassword, setCurrentPassword] = useState("");
    const [newPassword, setNewPassword] = useState("");
    const [confirmPassword, setConfirmPassword] = useState("");
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState("");
    const [success, setSuccess] = useState("");
    const teams = useTeams(user);

    const handlePasswordChange = async () => {
    setError("");
    setSuccess("");

    if (newPassword !== confirmPassword) {
        setError("Passwords do not match");
        return;
    }
    if (newPassword.length < 8) {
        setError("Password must be at least 8 characters");
        return;
    }

    setSaving(true);
    try {
        await api.patch("/api/users/me", {
        current_password: currentPassword,
        new_password: newPassword,
        });
        setSuccess("Password successfully updated");
        setCurrentPassword("");
        setNewPassword("");
        setConfirmPassword("");
    } catch (err) {
        setError(err.response?.data?.error || "Failed to update password");
    } finally {
        setSaving(false);
    }
    };

    const roleLabel = (role) => {
    switch (role) {
        case "super_admin": return "Super Admin";
        case "org_admin": return "Org Admin";
        case "team_admin": return "Team Admin";
        case "team_user": return "Team User";
        default: return role;
    }
    };

    const highestRole = user?.roles?.includes("org_admin")
    ? "org_admin"
    : user?.roles?.includes("team_admin")
        ? "team_admin"
        : "team_user";

    return (
    <>
        <div className="fixed inset-0 bg-black/50 backdrop-blur-sm z-40" onClick={onClose} />
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4">
        <div className="bg-slate-800 border border-slate-700 rounded-xl w-full max-w-md shadow-2xl">

            {/* Header */}
            <div className="flex items-center justify-between px-5 py-4 border-b border-slate-700">
            <div className="flex items-center gap-3">
                <div className="w-9 h-9 bg-sky-500/10 border border-sky-500/20 rounded-lg flex items-center justify-center">
                <User className="w-4 h-4 text-sky-400" />
                </div>
                <div>
                <h2 className="text-white font-semibold">{user?.username}</h2>
                <p className="text-slate-400 text-xs">{user?.email}</p>
                </div>
            </div>
            <button onClick={onClose} className="text-slate-400 hover:text-white transition-colors">
                <X className="w-5 h-5" />
            </button>
            </div>

            {/* Tabs */}
            <div className="flex border-b border-slate-700">
            {[
                { id: "info", label: "Info", icon: User },
                { id: "password", label: "Password", icon: Key },
            ].map(({ id, label, icon: Icon }) => (
                <button
                key={id}
                onClick={() => { setTab(id); setError(""); setSuccess(""); }}
                className={`flex items-center gap-2 px-4 py-3 text-sm font-medium transition-colors border-b-2 ${
                    tab === id
                    ? "border-sky-500 text-sky-400"
                    : "border-transparent text-slate-400 hover:text-white"
                }`}
                >
                <Icon className="w-3.5 h-3.5" />
                {label}
                </button>
            ))}
            </div>

            <div className="p-5 space-y-4">
            {tab === "info" && (
                <>
                {/* Role */}
                <div className="bg-slate-900 border border-slate-700 rounded-xl p-4 space-y-3">
                    <div className="flex items-center gap-2 mb-1">
                    <Shield className="w-3.5 h-3.5 text-slate-500" />
                    <span className="text-slate-400 text-xs font-medium">Role</span>
                    </div>
                    <div className="flex items-center gap-2">
                    {user?.is_super_admin ? (
                        <span className="px-2 py-0.5 bg-sky-500/10 border border-sky-500/20 rounded-full text-xs text-sky-400">
                        Super Admin
                        </span>
                    ) : (
                        <span className="px-2 py-0.5 bg-slate-700 border border-slate-600 rounded-full text-xs text-slate-300">
                        {roleLabel(highestRole)}
                        </span>
                    )}
                    </div>
                </div>

                {/* Teams */}
                <div className="bg-slate-900 border border-slate-700 rounded-xl p-4">
                    <div className="flex items-center gap-2 mb-3">
                    <Users className="w-3.5 h-3.5 text-slate-500" />
                    <span className="text-slate-400 text-xs font-medium">
                        Teams ({teams.length})
                    </span>
                    </div>
                    {teams.length === 0 ? (
                    <p className="text-slate-500 text-xs">No team assignments yet</p>
                    ) : (
                    <div className="space-y-2">
                        {teams.map((t) => (
                        <div key={t.id} className="flex items-center gap-2">
                            <div className="w-1.5 h-1.5 rounded-full bg-sky-400 flex-shrink-0" />
                            <span className="text-white text-sm">{t.name}</span>
                            {t.description && (
                            <span className="text-slate-500 text-xs truncate">
                                — {t.description}
                            </span>
                            )}
                        </div>
                        ))}
                    </div>
                    )}
                </div>

                {/* Org */}
                {!user?.is_super_admin && (
                    <div className="bg-slate-900 border border-slate-700 rounded-xl p-4">
                    <p className="text-slate-500 text-xs mb-0.5">Organization ID</p>
                    <p className="text-white text-xs font-mono">{user?.org_id}</p>
                    </div>
                )}
                </>
            )}

            {tab === "password" && (
                <div className="space-y-3">
                <div>
                    <label className="text-slate-400 text-xs block mb-1">Current Password</label>
                    <input
                    type="password"
                    value={currentPassword}
                    onChange={(e) => setCurrentPassword(e.target.value)}
                    className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-sm text-white focus:outline-none focus:border-sky-500 transition-colors"
                    placeholder="Enter current password"
                    />
                </div>
                <div>
                    <label className="text-slate-400 text-xs block mb-1">New Password</label>
                    <input
                    type="password"
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                    className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-sm text-white focus:outline-none focus:border-sky-500 transition-colors"
                    placeholder="Min 8 characters"
                    />
                </div>
                <div>
                    <label className="text-slate-400 text-xs block mb-1">Confirm New Password</label>
                    <input
                    type="password"
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    onKeyDown={(e) => e.key === "Enter" && handlePasswordChange()}
                    className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2.5 text-sm text-white focus:outline-none focus:border-sky-500 transition-colors"
                    placeholder="Confirm new password"
                    />
                </div>

                {error && <p className="text-red-400 text-sm">{error}</p>}
                {success && (
                    <div className="flex items-center gap-2 text-emerald-400 text-sm">
                    <Check className="w-4 h-4" />
                    {success}
                    </div>
                )}

                <button
                    onClick={handlePasswordChange}
                    disabled={saving || !currentPassword || !newPassword || !confirmPassword}
                    className="w-full py-2.5 bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/40 text-white rounded-lg text-sm font-semibold transition-colors"
                >
                    {saving ? "Updating..." : "Update Password"}
                </button>
                </div>
            )}
            </div>
        </div>
        </div>
    </>
    );
    }