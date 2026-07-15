import React, { useState, useEffect, useCallback } from "react";
import { orgService } from "../services/api";
import {
  Building2,
  Users,
  Plus,
  ChevronRight,
  X,
  Shield,
  Trash2,
  UserCheck,
  ChevronDown,
  ChevronUp,
} from "lucide-react";
import ConfirmDialog from "./ui/ConfirmDialog";

  const InputField = ({ label, value, onChange, placeholder, type = "text" }) => (
    <div>
      <label className="text-slate-400 text-xs block mb-1">{label}</label>
      <input
        type={type}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        className="w-full bg-slate-900 border border-slate-600 rounded-lg px-3 py-2 text-sm text-white placeholder-slate-500 focus:outline-none focus:border-sky-500"
      />
    </div>
  );

export default function OrgManager({ user }) {
  const [orgs, setOrgs] = useState([]);
  const [selectedOrg, setSelectedOrg] = useState(null);
  const [teams, setTeams] = useState([]);
  const [users, setUsers] = useState([]);
  const [expandedTeam, setExpandedTeam] = useState(null);
  const [teamMembersMap, setTeamMembersMap] = useState({});
  const [showAddMember, setShowAddMember] = useState(null);
  const [addMemberUserId, setAddMemberUserId] = useState("");
  const [addMemberRole, setAddMemberRole] = useState("team_user");
  const [addMemberError, setAddMemberError] = useState("");
  const [addMemberSaving, setAddMemberSaving] = useState(false);
  const [confirm, setConfirm] = useState(null);
  const [showCreateOrg, setShowCreateOrg] = useState(false);
  const [showCreateTeam, setShowCreateTeam] = useState(false);
  const [showCreateUser, setShowCreateUser] = useState(false);
  const [newOrg, setNewOrg] = useState({ name: "", domain: "" });
  const [newTeam, setNewTeam] = useState({ name: "", description: "" });
  const [newUser, setNewUser] = useState({ username: "", email: "", password: "" });
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    orgService.listOrgs().then((data) => setOrgs(data || []));
  }, []);

  const loadOrgData = useCallback(async (org) => {
    if (!org) return;
    const [teamsData, usersData] = await Promise.all([
      orgService.listTeams(org.id).catch(() => []),
      orgService.listUsers(org.id).catch(() => []),
    ]);
    setTeams(teamsData || []);
    setUsers(usersData || []);
    setTeamMembersMap({});
  }, []);

  useEffect(() => {
    if (selectedOrg) loadOrgData(selectedOrg);
  }, [selectedOrg, loadOrgData]);

  const handleSelectOrg = (org) => {
    setSelectedOrg(org);
    setExpandedTeam(null);
    setTeamMembersMap({});
    setShowAddMember(null);
    setError("");
  };

  const handleExpandTeam = async (teamId) => {
    if (expandedTeam === teamId) {
      setExpandedTeam(null);
      return;
    }
    setExpandedTeam(teamId);
    try {
      const members = await orgService.getTeamMembers(selectedOrg.id, teamId);
      setTeamMembersMap((prev) => ({ ...prev, [teamId]: members || [] }));
    } catch {
      setTeamMembersMap((prev) => ({ ...prev, [teamId]: [] }));
    }
  };

  const handleCreateOrg = async () => {
    setError("");
    if (!newOrg.name || !newOrg.domain) { setError("Name and domain are required"); return; }
    setSaving(true);
    try {
      const created = await orgService.createOrg(newOrg.name, newOrg.domain);
      setOrgs((prev) => [...prev, created]);
      setNewOrg({ name: "", domain: "" });
      setShowCreateOrg(false);
    } catch (err) {
      setError(err.response?.data?.error || "Failed to create organization");
    } finally {
      setSaving(false);
    }
  };

  const handleCreateTeam = async () => {
    setError("");
    if (!newTeam.name) { setError("Team name is required"); return; }
    setSaving(true);
    try {
      const created = await orgService.createTeam(selectedOrg.id, newTeam.name, newTeam.description);
      setTeams((prev) => [...prev, created]);
      setNewTeam({ name: "", description: "" });
      setShowCreateTeam(false);
    } catch (err) {
      setError(err.response?.data?.error || "Failed to create team");
    } finally {
      setSaving(false);
    }
  };

  const handleCreateUser = async () => {
    setError("");
    if (!newUser.username || !newUser.email || !newUser.password) { setError("All fields required"); return; }
    setSaving(true);
    try {
      await orgService.createUser(selectedOrg.id, newUser.username, newUser.email, newUser.password);
      await loadOrgData(selectedOrg);
      setNewUser({ username: "", email: "", password: "" });
      setShowCreateUser(false);
    } catch (err) {
      setError(err.response?.data?.error || "Failed to create user");
    } finally {
      setSaving(false);
    }
  };

const handleAddMember = async (teamId) => {
  setAddMemberError("");
  if (!addMemberUserId) { setAddMemberError("Please select a user"); return; }
  setAddMemberSaving(true);
  try {
    await orgService.addMember(selectedOrg.id, teamId, addMemberUserId, addMemberRole);
    // Refresh team members
    const members = await orgService.getTeamMembers(selectedOrg.id, teamId);
    setTeamMembersMap((prev) => ({ ...prev, [teamId]: members || [] }));
    setShowAddMember(null);
    setAddMemberUserId("");
    setAddMemberRole("team_user");
  } catch (err) {
    setAddMemberError(err.response?.data?.error || "Failed to add member");
  } finally {
    setAddMemberSaving(false);
  }
};

  const handleRemoveMember = (teamId, userId, username) => {
    setConfirm({
      title: "Remove Member",
      message: `Remove ${username} from this team?`,
      confirmLabel: "Remove",
      danger: true,
      onConfirm: async () => {
        setConfirm(null);
        try {
          await orgService.removeMember(selectedOrg.id, teamId, userId);
          const members = await orgService.getTeamMembers(selectedOrg.id, teamId);
          setTeamMembersMap((prev) => ({ ...prev, [teamId]: members || [] }));
        } catch (err) {
          alert(err.response?.data?.error || "Failed to remove member");
        }
      },
    });
  };

  const handleDeactivateUser = (userId, username) => {
    setConfirm({
      title: "Deactivate User",
      message: `Deactivate ${username}? They won't be able to log in.`,
      confirmLabel: "Deactivate",
      danger: true,
      onConfirm: async () => {
        setConfirm(null);
        await orgService.deactivateUser(selectedOrg.id, userId);
        await loadOrgData(selectedOrg);
      },
    });
  };

  const handleActivateUser = async (userId) => {
    await orgService.activateUser(selectedOrg.id, userId);
    await loadOrgData(selectedOrg);
  };

  const handleDeleteOrg = (org) => {
    setConfirm({
      title: "Delete Organization",
      message: `Permanently delete "${org.name}"? This cannot be undone.`,
      confirmLabel: "Delete",
      danger: true,
      onConfirm: async () => {
        setConfirm(null);
        await orgService.deleteOrg(org.id);
        setOrgs((prev) => prev.filter((o) => o.id !== org.id));
        if (selectedOrg?.id === org.id) setSelectedOrg(null);
      },
    });
  };

  const handleDeleteTeam = (team) => {
    setConfirm({
      title: "Delete Team",
      message: `Delete "${team.name}"?`,
      confirmLabel: "Delete",
      danger: true,
      onConfirm: async () => {
        setConfirm(null);
        await orgService.deleteTeam(selectedOrg.id, team.id);
        setTeams((prev) => prev.filter((t) => t.id !== team.id));
      },
    });
  };

  const activeUsers = users.filter((u) => u.is_active);
  const inactiveUsers = users.filter((u) => !u.is_active);

  return (
    <div className="max-w-6xl mx-auto space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-xl font-bold text-white">Organizations</h2>
          <p className="text-slate-400 text-sm mt-0.5">Manage organizations, teams, and users</p>
        </div>
        <button
          onClick={() => { setShowCreateOrg(!showCreateOrg); setError(""); }}
          className="flex items-center gap-2 px-4 py-2 bg-sky-500 hover:bg-sky-400 text-white rounded-lg text-sm font-semibold transition-colors"
        >
          <Plus className="w-4 h-4" /> New Organization
        </button>
      </div>

      {showCreateOrg && (
        <div className="bg-slate-800 border border-slate-700 rounded-xl p-4 space-y-3">
          <p className="text-white text-sm font-medium">New Organization</p>
          <div className="grid grid-cols-2 gap-3">
            <InputField label="Name" value={newOrg.name} onChange={(v) => setNewOrg((p) => ({ ...p, name: v }))} placeholder="University of Wisconsin" />
            <InputField label="Domain" value={newOrg.domain} onChange={(v) => setNewOrg((p) => ({ ...p, domain: v }))} placeholder="wisc.edu" />
          </div>
          {error && <p className="text-red-400 text-xs">{error}</p>}
          <div className="flex gap-2">
            <button onClick={handleCreateOrg} disabled={saving} className="px-4 py-2 bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/40 text-white rounded-lg text-xs font-semibold transition-colors">
              {saving ? "Creating..." : "Create"}
            </button>
            <button onClick={() => setShowCreateOrg(false)} className="px-4 py-2 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded-lg text-xs font-medium transition-colors">
              Cancel
            </button>
          </div>
        </div>
      )}

      <div className="grid grid-cols-12 gap-6">
        <div className="col-span-3">
          <div className="bg-slate-800 border border-slate-700 rounded-xl overflow-hidden">
            <div className="px-4 py-3 border-b border-slate-700">
              <p className="text-slate-400 text-xs font-medium">Organizations ({orgs.length})</p>
            </div>
            {orgs.length === 0 ? (
              <p className="text-slate-500 text-xs text-center py-8">No organizations</p>
            ) : (
              orgs.map((org) => (
                <button
                  key={org.id}
                  onClick={() => handleSelectOrg(org)}
                  className={`w-full flex items-center justify-between px-4 py-3 transition-colors border-b border-slate-700/50 last:border-0 ${
                    selectedOrg?.id === org.id ? "bg-sky-500/10 text-sky-400" : "text-slate-300 hover:bg-slate-700/50"
                  }`}
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <Building2 className="w-3.5 h-3.5 flex-shrink-0" />
                    <div className="text-left min-w-0">
                      <p className="text-sm font-medium truncate">{org.name}</p>
                      <p className="text-xs text-slate-500 truncate">{org.domain}</p>
                    </div>
                  </div>
                  <div className="flex items-center gap-1 flex-shrink-0">
                    <ChevronRight className="w-3.5 h-3.5" />
                    <button
                      onClick={(e) => { e.stopPropagation(); handleDeleteOrg(org); }}
                      className="p-1 text-slate-600 hover:text-red-400 transition-colors"
                    >
                      <Trash2 className="w-3 h-3" />
                    </button>
                  </div>
                </button>
              ))
            )}
          </div>
        </div>

        {selectedOrg ? (
          <div className="col-span-9 space-y-4">
            <div className="flex items-center justify-between">
              <div>
                <h3 className="text-white font-semibold">{selectedOrg.name}</h3>
                <p className="text-slate-500 text-xs">{selectedOrg.domain}</p>
              </div>
              <div className="flex gap-2">
                <button
                  onClick={() => { setShowCreateUser(!showCreateUser); setError(""); }}
                  className="flex items-center gap-2 px-3 py-1.5 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded-lg text-xs font-semibold transition-colors"
                >
                  <Plus className="w-3.5 h-3.5" /> Add User
                </button>
                <button
                  onClick={() => { setShowCreateTeam(!showCreateTeam); setError(""); }}
                  className="flex items-center gap-2 px-3 py-1.5 bg-sky-500 hover:bg-sky-400 text-white rounded-lg text-xs font-semibold transition-colors"
                >
                  <Plus className="w-3.5 h-3.5" /> Add Team
                </button>
              </div>
            </div>

            {showCreateUser && (
              <div className="bg-slate-800 border border-slate-700 rounded-xl p-4 space-y-3">
                <p className="text-white text-sm font-medium">New User</p>
                <div className="grid grid-cols-3 gap-3">
                  <InputField label="Username" value={newUser.username} onChange={(v) => setNewUser((p) => ({ ...p, username: v }))} placeholder="jdoe" />
                  <InputField label="Email" value={newUser.email} onChange={(v) => setNewUser((p) => ({ ...p, email: v }))} placeholder="jdoe@wisc.edu" />
                  <InputField label="Password" type="password" value={newUser.password} onChange={(v) => setNewUser((p) => ({ ...p, password: v }))} placeholder="••••••••" />
                </div>
                {error && <p className="text-red-400 text-xs">{error}</p>}
                <div className="flex gap-2">
                  <button onClick={handleCreateUser} disabled={saving} className="px-4 py-2 bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/40 text-white rounded-lg text-xs font-semibold transition-colors">
                    {saving ? "Creating..." : "Create User"}
                  </button>
                  <button onClick={() => setShowCreateUser(false)} className="px-4 py-2 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded-lg text-xs font-medium transition-colors">
                    Cancel
                  </button>
                </div>
              </div>
            )}

            {showCreateTeam && (
              <div className="bg-slate-800 border border-slate-700 rounded-xl p-4 space-y-3">
                <p className="text-white text-sm font-medium">New Team</p>
                <div className="grid grid-cols-2 gap-3">
                  <InputField label="Team Name" value={newTeam.name} onChange={(v) => setNewTeam((p) => ({ ...p, name: v }))} placeholder="Central IT" />
                  <InputField label="Description" value={newTeam.description} onChange={(v) => setNewTeam((p) => ({ ...p, description: v }))} placeholder="Optional" />
                </div>
                {error && <p className="text-red-400 text-xs">{error}</p>}
                <div className="flex gap-2">
                  <button onClick={handleCreateTeam} disabled={saving} className="px-4 py-2 bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/40 text-white rounded-lg text-xs font-semibold transition-colors">
                    {saving ? "Creating..." : "Create Team"}
                  </button>
                  <button onClick={() => setShowCreateTeam(false)} className="px-4 py-2 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded-lg text-xs font-medium transition-colors">
                    Cancel
                  </button>
                </div>
              </div>
            )}

            {/* Teams */}
            <div className="bg-slate-800 border border-slate-700 rounded-xl overflow-hidden">
              <div className="px-4 py-3 border-b border-slate-700 flex items-center gap-2">
                <Shield className="w-4 h-4 text-slate-400" />
                <p className="text-white text-sm font-medium">Teams ({teams.length})</p>
              </div>
              {teams.length === 0 ? (
                <p className="text-slate-500 text-xs text-center py-8">No teams yet</p>
              ) : (
                teams.map((team) => {
                  const isExpanded = expandedTeam === team.id;
                  return (
                    <div key={team.id} className="border-b border-slate-700/50 last:border-0">
                      <div className="flex items-center justify-between px-4 py-3">
                        <button
                          onClick={() => handleExpandTeam(team.id)}
                          className="flex items-center gap-2 flex-1 text-left"
                        >
                          <div className="w-7 h-7 bg-emerald-500/10 border border-emerald-500/20 rounded-lg flex items-center justify-center flex-shrink-0">
                            <Shield className="w-3.5 h-3.5 text-emerald-400" />
                          </div>
                          <div>
                            <p className="text-white text-sm font-medium">{team.name}</p>
                            {team.description && <p className="text-slate-500 text-xs">{team.description}</p>}
                          </div>
                          {isExpanded
                            ? <ChevronUp className="w-3.5 h-3.5 text-slate-500 ml-2" />
                            : <ChevronDown className="w-3.5 h-3.5 text-slate-500 ml-2" />
                          }
                        </button>
                        <div className="flex items-center gap-2">
                          <button
                            onClick={() => { setShowAddMember(team.id); setAddMemberUserId(""); setAddMemberError(""); setExpandedTeam(team.id); }}
                            className="flex items-center gap-1 px-2 py-1 bg-sky-500/10 hover:bg-sky-500/20 text-sky-400 border border-sky-500/20 rounded text-xs transition-colors"
                          >
                            <Plus className="w-3 h-3" /> Add Member
                          </button>
                          <button
                            onClick={() => handleDeleteTeam(team)}
                            className="p-1 text-slate-600 hover:text-red-400 transition-colors"
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </button>
                        </div>
                      </div>

                      {isExpanded && (
                        <div className="px-4 pb-3 bg-slate-900/30">
                          {showAddMember === team.id && (
                            <div className="mb-3 p-3 bg-slate-900 border border-sky-500/20 rounded-lg space-y-2">
                              <p className="text-white text-xs font-medium">Add member to {team.name}</p>
                              <div className="flex gap-2">
                                <select
                                  value={addMemberUserId}
                                  onChange={(e) => setAddMemberUserId(e.target.value)}
                                  className="flex-1 bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-white text-xs focus:outline-none focus:border-sky-500"
                                >
                                  <option value="">Select user</option>
                                  {activeUsers.map((u) => (
                                    <option key={u.id} value={u.id}>{u.username} ({u.email})</option>
                                  ))}
                                </select>
                                <select
                                  value={addMemberRole}
                                  onChange={(e) => setAddMemberRole(e.target.value)}
                                  className="bg-slate-800 border border-slate-700 rounded-lg px-3 py-2 text-white text-xs focus:outline-none focus:border-sky-500"
                                >
                                  <option value="team_user">Member</option>
                                  <option value="team_admin">Team Admin</option>
                                  <option value="org_admin">Org Admin</option>
                                </select>
                              </div>
                              {addMemberError && <p className="text-red-400 text-xs">{addMemberError}</p>}
                              <div className="flex gap-2">
                                <button
                                  onClick={() => handleAddMember(team.id)}
                                  disabled={addMemberSaving || !addMemberUserId}
                                  className="px-3 py-1.5 bg-sky-500 hover:bg-sky-400 disabled:bg-sky-500/40 text-white rounded text-xs font-semibold transition-colors"
                                >
                                  {addMemberSaving ? "Adding..." : "Add"}
                                </button>
                                <button
                                  onClick={() => setShowAddMember(null)}
                                  className="px-3 py-1.5 bg-slate-700 hover:bg-slate-600 text-slate-300 rounded text-xs transition-colors"
                                >
                                  Cancel
                                </button>
                              </div>
                            </div>
                          )}

                          <p className="text-slate-500 text-xs mb-2">Members</p>
                          <div className="space-y-1">
                            {(teamMembersMap[team.id] || []).length === 0 ? (
                              <p className="text-slate-600 text-xs">No members yet — click Add Member to add users</p>
                            ) : (
                              (teamMembersMap[team.id] || []).map((u) => (
                                <div key={u.id} className="flex items-center justify-between py-1.5 px-2 rounded hover:bg-slate-800/50">
                                  <div className="flex items-center gap-2">
                                    <div className="w-6 h-6 bg-sky-500/10 border border-sky-500/20 rounded flex items-center justify-center">
                                      <span className="text-sky-400 text-xs font-bold">{u.username?.[0]?.toUpperCase()}</span>
                                    </div>
                                    <div>
                                      <p className="text-white text-xs font-medium">{u.username}</p>
                                      <p className="text-slate-500 text-xs">{u.email}</p>
                                    </div>
                                  </div>
                                  <button
                                    onClick={() => handleRemoveMember(team.id, u.id, u.username)}
                                    className="p-1 text-slate-600 hover:text-red-400 transition-colors"
                                    title="Remove from team"
                                  >
                                    <X className="w-3 h-3" />
                                  </button>
                                </div>
                              ))
                            )}
                          </div>
                        </div>
                      )}
                    </div>
                  );
                })
              )}
            </div>

            {/* All Users */}
            <div className="bg-slate-800 border border-slate-700 rounded-xl overflow-hidden">
              <div className="px-4 py-3 border-b border-slate-700 flex items-center gap-2">
                <Users className="w-4 h-4 text-slate-400" />
                <p className="text-white text-sm font-medium">All Users ({users.length})</p>
              </div>
              <div className="divide-y divide-slate-700/50">
                {activeUsers.map((u) => (
                  <div key={u.id} className="flex items-center justify-between px-4 py-3">
                    <div className="flex items-center gap-3">
                      <div className="w-8 h-8 bg-sky-500/10 border border-sky-500/20 rounded-lg flex items-center justify-center">
                        <span className="text-sky-400 text-xs font-bold">{u.username?.[0]?.toUpperCase()}</span>
                      </div>
                      <div>
                        <p className="text-white text-sm font-medium">{u.username}</p>
                        <p className="text-slate-500 text-xs">{u.email}</p>
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      <span className="px-2 py-0.5 bg-emerald-500/10 border border-emerald-500/20 rounded-full text-xs text-emerald-400">Active</span>
                      <button
                        onClick={() => handleDeactivateUser(u.id, u.username)}
                        className="p-1 text-slate-500 hover:text-amber-400 transition-colors"
                        title="Deactivate"
                      >
                        <Shield className="w-3.5 h-3.5" />
                      </button>
                      <button
                        onClick={() => setConfirm({
                          title: "Delete User",
                          message: `Permanently delete ${u.username}?`,
                          confirmLabel: "Delete",
                          danger: true,
                          onConfirm: async () => {
                            setConfirm(null);
                            await orgService.deleteUser(selectedOrg.id, u.id);
                            await loadOrgData(selectedOrg);
                          },
                        })}
                        className="p-1 text-slate-500 hover:text-red-400 transition-colors"
                        title="Delete permanently"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>
                ))}
                {inactiveUsers.map((u) => (
                  <div key={u.id} className="flex items-center justify-between px-4 py-3 opacity-60">
                    <div className="flex items-center gap-3">
                      <div className="w-8 h-8 bg-slate-700 border border-slate-600 rounded-lg flex items-center justify-center">
                        <span className="text-slate-500 text-xs font-bold">{u.username?.[0]?.toUpperCase()}</span>
                      </div>
                      <div>
                        <p className="text-slate-400 text-sm">{u.username}</p>
                        <p className="text-slate-600 text-xs">{u.email}</p>
                      </div>
                    </div>
                    <div className="flex items-center gap-2">
                      <span className="px-2 py-0.5 bg-slate-700 border border-slate-600 rounded-full text-xs text-slate-500">Inactive</span>
                      <button
                        onClick={() => handleActivateUser(u.id)}
                        className="p-1 text-slate-500 hover:text-emerald-400 transition-colors"
                        title="Activate"
                      >
                        <UserCheck className="w-3.5 h-3.5" />
                      </button>
                      <button
                        onClick={() => setConfirm({
                          title: "Delete User",
                          message: `Permanently delete ${u.username}?`,
                          confirmLabel: "Delete",
                          danger: true,
                          onConfirm: async () => {
                            setConfirm(null);
                            await orgService.deleteUser(selectedOrg.id, u.id);
                            await loadOrgData(selectedOrg);
                          },
                        })}
                        className="p-1 text-slate-500 hover:text-red-400 transition-colors"
                        title="Delete permanently"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        ) : (
          <div className="col-span-9 bg-slate-800 border border-slate-700 rounded-xl flex items-center justify-center py-20">
            <p className="text-slate-500 text-sm">Select an organization</p>
          </div>
        )}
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