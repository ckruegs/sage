    import React, { useState, useEffect, useCallback } from "react";
    import { orgService } from "../services/api";
    import {
    Users,
    Plus,
    Trash2,
    Shield,
    UserCheck,
    ChevronDown,
    ChevronUp,
    } from "lucide-react";
    import ConfirmDialog from "./ui/ConfirmDialog";

    export default function OrgSettings({ user }) {
    const [teams, setTeams] = useState([]);
    const [users, setUsers] = useState([]);
    const [loading, setLoading] = useState(true);
    const [confirm, setConfirm] = useState(null);
    const [expandedTeam, setExpandedTeam] = useState(null);
    const [showCreateUser, setShowCreateUser] = useState(false);
    const [showCreateTeam, setShowCreateTeam] = useState(false);
    const [newUser, setNewUser] = useState({ username: "", email: "", password: "" });
    const [newTeam, setNewTeam] = useState({ name: "", description: "" });
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState("");

    const orgId = user?.org_id;

    const loadData = useCallback(async () => {
    setLoading(true);
    try {
        const [teamsData, usersData] = await Promise.all([
        orgService.listTeams(orgId),
        orgService.listUsers(orgId),
        ]);
        setTeams(teamsData || []);
        setUsers(usersData || []);
    } catch (err) {
        console.error("Failed to load org data:", err);
    } finally {
        setLoading(false);
    }
    }, [orgId]);

    useEffect(() => {
    loadData();
    }, [loadData]);

    const handleCreateUser = async () => {
    setError("");
    if (!newUser.username || !newUser.email || !newUser.password) {
        setError("All fields are required");
        return;
    }
    setSaving(true);
    try {
        await orgService.createUser(orgId, newUser.username, newUser.email, newUser.password);
        setNewUser({ username: "", email: "", password: "" });
        setShowCreateUser(false);
        loadData();
    } catch (err) {
        setError(err.response?.data?.error || "Failed to create user");
    } finally {
        setSaving(false);
    }
    };

    const handleCreateTeam = async () => {
    setError("");
    if (!newTeam.name) {
        setError("Team name is required");
        return;
    }
    setSaving(true);
    try {
        await orgService.createTeam(orgId, newTeam.name, newTeam.description);
        setNewTeam({ name: "", description: "" });
        setShowCreateTeam(false);
        loadData();
    } catch (err) {
        setError(err.response?.data?.error || "Failed to create team");
    } finally {
        setSaving(false);
    }
    };

    const handleDeactivateUser = (userId, username) => {
    setConfirm({
        title: "Deactivate User",
        message: `Deactivate ${username}? They won't be able to log in.`,
        confirmLabel: "Deactivate",
        danger: true,
        onConfirm: async () => {
        setConfirm(null);
        await orgService.deactivateUser(orgId, userId);
        loadData();
        },
    });
    };

    const handleActivateUser = async (userId) => {
    await orgService.activateUser(orgId, userId);
    loadData();
    };

    const activeUsers = users.filter((u) => u.is_active);
    const inactiveUsers = users.filter((u) => !u.is_active);

    const roleLabel = (role) => {
    switch (role) {
        case "org_admin": return "Org Admin";
        case "team_admin": return "Team Admin";
        case "team_user": return "Member";
        default: return role;
    }
    };

    if (loading) {
    return (
        <div className="flex items-center justify-center py-20 text-slate-400">
        <div className="w-5 h-5 border-2 border-sky-500 border-t-transparent rounded-full animate-spin mr-3" />
        Loading...
        </div>
    );
    }

    return (
    <div className="max-w-4xl mx-auto space-y-6">
        <div>
        <h2 className="text-xl font-bold text-white">My Organization</h2>
        <p className="text-slate-400 text-sm mt-0.5">Manage your organization's users and teams</p>
        </div>

        {/* Users section */}
        <div className="bg-slate-800 border border-slate-700 rounded-xl">
        <div className="flex items-center justify-between px-5 py-4 border-b border-slate-700">
            <div className="flex items-center gap-2">
            <Users className="w-4 h-4 text-slate-400" />
            <h3 className="text-white font-medium">Users ({activeUsers.length})</h3>
            </div>
            <button
            onClick={() => { setShowCreateUser(!showCreateUser); setError(""); }}
            className="flex items-center gap-2 px-3 py-1.5 bg-sky-500 hover:bg-sky-400 text-white rounded-lg text-xs font-semibold transition-colors"
            >
            <Plus className="w-3.5 h-3.5" /> Add User
            </button>
        </div>

        {showCreateUser && (
            <div className="px-5 py-4 border-b border-slate-700 bg-slate-900/50 space-y-3">
            <div className="grid grid-cols-3 gap-3">
                <div>
                <label className="text-slate-400 text-xs block mb-1">Username</label>
                <input
                    value={newUser.username}
                    onChange={(e) => setNewUser((p) => ({ ...p, username: e.target.value }))}
                    className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2 text-sm text-white focus:outline-none focus:border-sky-500"
                    placeholder="username"
                />
                </div>
                <div>
                <label className="text-slate-400 text-xs block mb-1">Email</label>
                <input
                    value={newUser.email}
                    onChange={(e) => setNewUser((p) => ({ ...p, email: e.target.value }))}
                    className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2 text-sm text-white focus:outline-none focus:border-sky-500"
                    placeholder="email@example.com"
                />
                </div>
                <div>
                <label className="text-slate-400 text-xs block mb-1">Password</label>
                <input
                    type="password"
                    value={newUser.password}
                    onChange={(e) => setNewUser((p) => ({ ...p, password: e.target.value }))}
                    className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2 text-sm text-white focus:outline-none focus:border-sky-500"
                    placeholder="••••••••"
                />
                </div>
            </div>
            {error && <p className="text-red-400 text-xs">{error}</p>}
            <div className="flex gap-2">
                <button
                onClick={handleCreateUser}
                disabled={saving}
                className="px-4 py-2 bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/40 text-white rounded-lg text-xs font-semibold transition-colors"
                >
                {saving ? "Creating..." : "Create User"}
                </button>
                <button
                onClick={() => setShowCreateUser(false)}
                className="px-4 py-2 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded-lg text-xs font-medium transition-colors"
                >
                Cancel
                </button>
            </div>
            </div>
        )}

        <div className="divide-y divide-slate-700">
            {activeUsers.map((u) => (
            <div key={u.id} className="flex items-center justify-between px-5 py-3">
                <div className="flex items-center gap-3">
                <div className="w-8 h-8 bg-sky-500/10 border border-sky-500/20 rounded-lg flex items-center justify-center">
                    <span className="text-sky-400 text-xs font-bold">{u.username?.[0]?.toUpperCase()}</span>
                </div>
                <div>
                    <p className="text-white text-sm font-medium">{u.username}</p>
                    <p className="text-slate-500 text-xs">{u.email}</p>
                </div>
                </div>
                <div className="flex items-center gap-3">
                <span className="px-2 py-0.5 bg-slate-700 border border-slate-600 rounded-full text-xs text-slate-300">
                    {u.roles?.map(roleLabel).join(", ") || "Member"}
                </span>
                <button
                    onClick={() => handleDeactivateUser(u.id, u.username)}
                    className="p-1 text-slate-500 hover:text-amber-400 transition-colors"
                    title="Deactivate user"
                >
                    <Shield className="w-3.5 h-3.5" />
                </button>
                </div>
            </div>
            ))}
        </div>

        {inactiveUsers.length > 0 && (
            <div className="border-t border-slate-700 px-5 py-3">
            <p className="text-slate-500 text-xs font-medium mb-2">Inactive ({inactiveUsers.length})</p>
            {inactiveUsers.map((u) => (
                <div key={u.id} className="flex items-center justify-between py-2">
                <div className="flex items-center gap-3">
                    <div className="w-8 h-8 bg-slate-700 border border-slate-600 rounded-lg flex items-center justify-center">
                    <span className="text-slate-500 text-xs font-bold">{u.username?.[0]?.toUpperCase()}</span>
                    </div>
                    <div>
                    <p className="text-slate-400 text-sm">{u.username}</p>
                    <p className="text-slate-600 text-xs">{u.email}</p>
                    </div>
                </div>
                <button
                    onClick={() => handleActivateUser(u.id)}
                    className="p-1 text-slate-500 hover:text-emerald-400 transition-colors"
                    title="Activate user"
                >
                    <UserCheck className="w-3.5 h-3.5" />
                </button>
                </div>
            ))}
            </div>
        )}
        </div>

        {/* Teams section */}
        <div className="bg-slate-800 border border-slate-700 rounded-xl">
        <div className="flex items-center justify-between px-5 py-4 border-b border-slate-700">
            <div className="flex items-center gap-2">
            <Shield className="w-4 h-4 text-slate-400" />
            <h3 className="text-white font-medium">Teams ({teams.length})</h3>
            </div>
            <button
            onClick={() => { setShowCreateTeam(!showCreateTeam); setError(""); }}
            className="flex items-center gap-2 px-3 py-1.5 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded-lg text-xs font-semibold transition-colors"
            >
            <Plus className="w-3.5 h-3.5" /> Add Team
            </button>
        </div>

        {showCreateTeam && (
            <div className="px-5 py-4 border-b border-slate-700 bg-slate-900/50 space-y-3">
            <div className="grid grid-cols-2 gap-3">
                <div>
                <label className="text-slate-400 text-xs block mb-1">Team Name</label>
                <input
                    value={newTeam.name}
                    onChange={(e) => setNewTeam((p) => ({ ...p, name: e.target.value }))}
                    className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2 text-sm text-white focus:outline-none focus:border-sky-500"
                    placeholder="e.g. Infrastructure"
                />
                </div>
                <div>
                <label className="text-slate-400 text-xs block mb-1">Description</label>
                <input
                    value={newTeam.description}
                    onChange={(e) => setNewTeam((p) => ({ ...p, description: e.target.value }))}
                    className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2 text-sm text-white focus:outline-none focus:border-sky-500"
                    placeholder="Optional"
                />
                </div>
            </div>
            {error && <p className="text-red-400 text-xs">{error}</p>}
            <div className="flex gap-2">
                <button
                onClick={handleCreateTeam}
                disabled={saving}
                className="px-4 py-2 bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/40 text-white rounded-lg text-xs font-semibold transition-colors"
                >
                {saving ? "Creating..." : "Create Team"}
                </button>
                <button
                onClick={() => setShowCreateTeam(false)}
                className="px-4 py-2 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded-lg text-xs font-medium transition-colors"
                >
                Cancel
                </button>
            </div>
            </div>
        )}

        <div className="divide-y divide-slate-700">
            {teams.length === 0 ? (
            <p className="text-slate-500 text-sm text-center py-8">No teams yet</p>
            ) : (
            teams.map((team) => (
                <div key={team.id}>
                <button
                    onClick={() => setExpandedTeam(expandedTeam === team.id ? null : team.id)}
                    className="w-full flex items-center justify-between px-5 py-3 hover:bg-slate-700/30 transition-colors"
                >
                    <div className="flex items-center gap-3">
                    <div className="w-8 h-8 bg-emerald-500/10 border border-emerald-500/20 rounded-lg flex items-center justify-center">
                        <Shield className="w-3.5 h-3.5 text-emerald-400" />
                    </div>
                    <div className="text-left">
                        <p className="text-white text-sm font-medium">{team.name}</p>
                        {team.description && <p className="text-slate-500 text-xs">{team.description}</p>}
                    </div>
                    </div>
                    {expandedTeam === team.id
                    ? <ChevronUp className="w-4 h-4 text-slate-500" />
                    : <ChevronDown className="w-4 h-4 text-slate-500" />
                    }
                </button>
                {expandedTeam === team.id && (
                    <div className="px-5 pb-3 bg-slate-900/30">
                    <p className="text-slate-500 text-xs mb-2">Team Members</p>
                    <div className="space-y-1">
                        {users
                        .filter((u) => u.teams?.includes(team.id))
                        .map((u) => (
                            <div key={u.id} className="flex items-center gap-2 text-sm">
                            <span className="text-white">{u.username}</span>
                            <span className="text-slate-500 text-xs">{u.email}</span>
                            </div>
                        ))}
                        {users.filter((u) => u.teams?.includes(team.id)).length === 0 && (
                        <p className="text-slate-600 text-xs">No members yet — add via Admin panel</p>
                        )}
                    </div>
                    </div>
                )}
                </div>
            ))
            )}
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
    </div>
    );
    }