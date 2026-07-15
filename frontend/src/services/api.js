/**
 * api.js — centralised HTTP client and service layer for the Sage frontend.
 *
 * All REST calls go through the axios instance exported as `api`. Two
 * interceptors are attached:
 *   - Request: attaches the Bearer JWT from localStorage to every request.
 *   - Response: on 401, clears the stored token and reloads the page so the
 *     app re-issues a guest token rather than staying in a broken auth state.
 *
 * Each service object groups related endpoints and unwraps the axios response
 * so callers receive the data payload directly.
 */
import axios from "axios";

/**
 * Base URL for API requests. In development the React dev server proxies
 * requests to localhost:8080; in production the frontend is served from the
 * same origin as the API so no base URL is needed.
 */
const BASE_URL =
  (typeof process !== "undefined" && process.env?.REACT_APP_API_URL) ||
  (process.env.NODE_ENV === "production" ? "" : "http://localhost:8080");

const api = axios.create({ baseURL: BASE_URL });

/** Attach the stored JWT as a Bearer token to every outgoing request. */
api.interceptors.request.use((config) => {
  const token = localStorage.getItem("sage_token");
  if (token) config.headers.Authorization = `Bearer ${token}`;
  return config;
});

/**
 * On 401, clear the token and reload. App.js will then issue a fresh guest
 * token so the UI remains functional without manual intervention.
 */
api.interceptors.response.use(
  (res) => res,
  (err) => {
    if (err.response?.status === 401) {
      const token = localStorage.getItem("sage_token");
      if (token) {
        localStorage.remoteItem("sage_token");
        window.location.href = "/";
      }
    }
    return Promise.reject(err);
  },
);

/** Authentication endpoints — login, logout, session check, and guest access. */
export const authService = {
  /** POST /auth/login — exchange credentials for a JWT. */
  login: (username, password) =>
    api.post("/auth/login", { username, password }).then((r) => r.data),

  /** POST /auth/logout — revoke the current JWT via Redis. */
  logout: () => api.post("/auth/logout").then((r) => r.data),

  /** GET /auth/me — validate the stored token and return the current user. */
  me: () => api.get("/auth/me").then((r) => r.data.user || r.data),

  /** POST /auth/guest — issue a short-lived read-only token for unauthenticated visitors. */
  guest: () => api.post("/auth/guest").then((r) => r.data),
};

/** Certificate host endpoints — scanning, ownership, and deletion. */
export const hostsService = {
  /** GET /api/hosts — list certificate records, optionally scoped to a team or org. */
  getAll: (teamId, orgId) =>
    api
      .get("/api/hosts", {
        params: {
          ...(teamId ? { team_id: teamId } : {}),
          ...(orgId ? { org_id: orgId } : {}),
        },
      })
      .then((r) => r.data),

  /** GET /api/hosts/:hostname — fetch a single certificate record by hostname. */
  getOne: (hostname) => api.get(`/api/hosts/${hostname}`).then((r) => r.data),

  /** POST /api/scan — scan a single host and store the result. */
  scan: (host, teamId, orgId) =>
    api
      .post("/api/scan", {
        host,
        team_id: teamId || undefined,
        org_id: orgId || undefined,
      })
      .then((r) => r.data),

  /** POST /api/scan/range — scan a subnet or wildcard pattern. */
  scanRange: (subnet, teamId, orgId) =>
    api
      .post("/api/scan/range", {
        subnet,
        team_id: teamId || undefined,
        org_id: orgId || undefined,
      })
      .then((r) => r.data),

  /** DELETE /api/scan-jobs/:jobId — cancel an in-flight scan job. */
  cancelScan: (jobId) =>
    api.delete(`/api/scan-jobs/${jobId}`).then((r) => r.data),

  /**
   * POST /api/hosts/:hostname/claim — assign the certificate to a team.
   * type must be "team"; teamId is the target team's ObjectID hex string.
   */
  claim: (hostname, type, teamId) =>
    api
      .post(`/api/hosts/${encodeURIComponent(hostname)}/claim`, {
        type,
        team_id: teamId || undefined,
      })
      .then((r) => r.data),

  /** DELETE /api/hosts/:hostname/claim — release team ownership of a certificate. */
  unclaim: (hostname) =>
    api
      .delete(`/api/hosts/${encodeURIComponent(hostname)}/claim`)
      .then((r) => r.data),

  /** DELETE /api/hosts/:hostname — permanently remove a certificate record. */
  delete: (hostname) =>
    api
      .delete(`/api/hosts/${encodeURIComponent(hostname)}`)
      .then((r) => r.data),

  /**
   * POST /api/hosts/:hostname/assign — admin-only assignment of a certificate
   * to a specific team (type="team") or contact person (type="user").
   */
  assign: (hostname, type, userId, teamId) =>
    api
      .post(`/api/hosts/${encodeURIComponent(hostname)}/assign`, {
        type,
        user_id: userId || undefined,
        team_id: teamId || undefined,
      })
      .then((r) => r.data),
};

/** Statistics endpoint — aggregate certificate counts for the dashboard. */
export const statsService = {
  /** GET /api/stats — return total, valid, expiring, and expired cert counts. */
  get: (teamId, orgId) =>
    api
      .get("/api/stats", {
        params: {
          ...(teamId ? { team_id: teamId } : {}),
          ...(orgId ? { org_id: orgId } : {}),
        },
      })
      .then((r) => r.data),
};

/** Organization, team, and user management endpoints. */
export const orgService = {
  /** GET /api/admin/orgs — list all organizations (super admin only). */
  listOrgs: () => api.get("/api/admin/orgs").then((r) => r.data),

  /** POST /api/admin/orgs — create a new organization (super admin only). */
  createOrg: (name, domain) =>
    api.post("/api/admin/orgs", { name, domain }).then((r) => r.data),

  /** GET /api/admin/orgs/:orgId — fetch a single organization by ID. */
  getOrg: (orgId) => api.get(`/api/admin/orgs/${orgId}`).then((r) => r.data),

  /** DELETE /api/admin/orgs/:orgId — permanently delete an organization. */
  deleteOrg: (orgId) =>
    api.delete(`/api/admin/orgs/${orgId}`).then((r) => r.data),

  /** GET /api/orgs/:orgId/teams — list teams within an organization. */
  listTeams: (orgId) => api.get(`/api/orgs/${orgId}/teams`).then((r) => r.data),

  /** POST /api/orgs/:orgId/teams — create a new team within an organization. */
  createTeam: (orgId, name, description) =>
    api
      .post(`/api/orgs/${orgId}/teams`, { name, description })
      .then((r) => r.data),

  /** GET /api/orgs/:orgId/users — list users within an organization. */
  listUsers: (orgId) => api.get(`/api/orgs/${orgId}/users`).then((r) => r.data),

  /** POST /api/orgs/:orgId/users — create a new user within an organization. */
  createUser: (orgId, username, email, password) =>
    api
      .post(`/api/orgs/${orgId}/users`, { username, email, password })
      .then((r) => r.data),

  /** PATCH /api/orgs/:orgId/users/:userId/activate — restore login access. */
  activateUser: (orgId, userId) =>
    api
      .patch(`/api/orgs/${orgId}/users/${userId}/activate`)
      .then((r) => r.data),

  /** DELETE /api/orgs/:orgId/users/:userId — deactivate (soft-delete) a user. */
  deactivateUser: (orgId, userId) =>
    api.delete(`/api/orgs/${orgId}/users/${userId}`).then((r) => r.data),

  /** DELETE /api/orgs/:orgId/teams/:teamId — permanently delete a team. */
  deleteTeam: (orgId, teamId) =>
    api.delete(`/api/orgs/${orgId}/teams/${teamId}`).then((r) => r.data),

  /** DELETE /api/orgs/:orgId/users/:userId/permanent — permanently delete a user. */
  deleteUser: (orgId, userId) =>
    api
      .delete(`/api/orgs/${orgId}/users/${userId}/permanent`)
      .then((r) => r.data),

  /** POST /api/orgs/:orgId/teams/:teamId/members — add a user to a team with a role. */
  addMember: (orgId, teamId, userId, role) =>
    api
      .post(`/api/orgs/${orgId}/teams/${teamId}/members`, {
        user_id: userId,
        role,
      })
      .then((r) => r.data),

  /** DELETE /api/orgs/:orgId/teams/:teamId/members/:userId — remove a user from a team. */
  removeMember: (orgId, teamId, userId) =>
    api
      .delete(`/api/orgs/${orgId}/teams/${teamId}/members/${userId}`)
      .then((r) => r.data),

  /** GET /api/orgs/:orgId/teams/:teamId/members — list members of a specific team. */
  getTeamMembers: (orgId, teamId) =>
    api.get(`/api/orgs/${orgId}/teams/${teamId}/members`).then((r) => r.data),
};

/** Scheduled scan, alert channel, and platform config endpoints. */
export const scheduleService = {
  /** GET /api/orgs/:orgId/schedules — list scheduled scans for an organization. */
  list: (orgId, teamId) =>
    api
      .get(`/api/orgs/${orgId}/schedules`, {
        params: teamId ? { team_id: teamId } : {},
      })
      .then((r) => r.data),

  /** POST /api/orgs/:orgId/schedules — create a new scheduled scan. */
  create: (orgId, data) =>
    api.post(`/api/orgs/${orgId}/schedules`, data).then((r) => r.data),

  /** GET /api/orgs/:orgId/schedules/:scheduleId — fetch a single scheduled scan. */
  get: (orgId, scheduleId) =>
    api.get(`/api/orgs/${orgId}/schedules/${scheduleId}`).then((r) => r.data),

  /** PUT /api/orgs/:orgId/schedules/:scheduleId/toggle — enable or disable a schedule. */
  toggle: (orgId, scheduleId, enabled) =>
    api
      .put(`/api/orgs/${orgId}/schedules/${scheduleId}/toggle`, { enabled })
      .then((r) => r.data),

  /** POST /api/orgs/:orgId/schedules/:scheduleId/run — manually trigger a schedule. */
  runNow: (orgId, scheduleId) =>
    api
      .post(`/api/orgs/${orgId}/schedules/${scheduleId}/run`)
      .then((r) => r.data),

  /** DELETE /api/orgs/:orgId/schedules/:scheduleId — delete a scheduled scan. */
  delete: (orgId, scheduleId) =>
    api
      .delete(`/api/orgs/${orgId}/schedules/${scheduleId}`)
      .then((r) => r.data),

  /** GET /api/orgs/:orgId/schedules/:scheduleId/runs — list recent scan runs. */
  listRuns: (orgId, scheduleId) =>
    api
      .get(`/api/orgs/${orgId}/schedules/${scheduleId}/runs`)
      .then((r) => r.data),

  /** GET /api/orgs/:orgId/alerts/channels — list alert channels for an organization. */
  listChannels: (orgId) =>
    api.get(`/api/orgs/${orgId}/alerts/channels`).then((r) => r.data),

  /** POST /api/orgs/:orgId/alerts/channels — create a new alert channel. */
  createChannel: (orgId, data) =>
    api.post(`/api/orgs/${orgId}/alerts/channels`, data).then((r) => r.data),

  /** DELETE /api/orgs/:orgId/alerts/channels/:channelId — delete an alert channel. */
  deleteChannel: (orgId, channelId) =>
    api
      .delete(`/api/orgs/${orgId}/alerts/channels/${channelId}`)
      .then((r) => r.data),
};

/** Scan exclusion endpoints. */
export const exclusionService = {
  /** GET /api/orgs/:orgId/exclusions — list scan exclusions for an organization. */
  list: (orgId) => api.get(`/api/orgs/${orgId}/exclusions`).then((r) => r.data),

  /** POST /api/orgs/:orgId/exclusions — add a new hostname, IP, or CIDR exclusion. */
  create: (orgId, value, reason) =>
    api
      .post(`/api/orgs/${orgId}/exclusions`, { value, reason })
      .then((r) => r.data),
};

export default api;
