# Deployment Notes — Intranet Enterprise Deployment

This file tracks changes needed once Sage is deployed to its intranet host.
Fill in the actual hostname/IP/certs when that information is available.

## 1. CORS origin (restapi/restapi.go)

In `setupMiddleware()`, the CORS middleware currently hardcodes:

```go
c.Header("Access-Control-Allow-Origin", "http://localhost:3000")
```

Change to the actual intranet URL the frontend will be served from, e.g.:

```go
c.Header("Access-Control-Allow-Origin", "https://sage.yourcompany.internal")
```

If the frontend may be accessed via multiple hostnames (e.g. IP and DNS name),
this needs to become a check against an allowlist rather than a single
hardcoded value.

## 2. WebSocket origin check (restapi/restapi.go)

The `upgrader.CheckOrigin` function currently only allows `localhost`:

```go
var upgrader = websocket.Upgrader{
	...
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		matched, _ := regexp.MatchString(`^https?://localhost(:\d+)?$`, origin)
		return matched
	},
}
```

Update the regex (or allowlist) to match the deployed frontend origin,
matching whatever is set for CORS above.

## 3. Frontend WebSocket/API URLs (frontend/src/services/api.js, hooks/useScanJobs.js)

`BASE_URL` and `WS_URL` currently fall back to `localhost:8080` /
`ws://localhost:8080` in development. Confirm the production build's
`REACT_APP_API_URL` / `REACT_APP_WS_URL` environment variables are set
correctly for the intranet deployment (or that the production fallback —
same-origin — is correct if frontend and backend are served from the same
host/reverse proxy).

## 4. TLS / certificates

- Public Let's Encrypt won't work on an intranet (no public DNS validation).
- Use an internal CA-issued cert if your org has one, or a self-signed cert
  with the cert trusted on client machines (group policy / trust store push).
- Reverse proxy (Caddy/nginx) in front of the frontend container should
  terminate TLS using whichever cert is chosen.

## 5. gRPC TLS hardening (cmd/scanner/main.go, internal/server/)

Currently noted as using `insecure.NewCredentials()` in places — review and
switch to proper TLS certs (could reuse the same internal CA cert from #4)
before relying on gRPC for anything beyond local/dev use.

## 6. Secrets (.env)

Ensure the deployed `.env` has real values (not dev defaults) for:
- `JWT_SECRET`
- MongoDB connection string / credentials
- Redis password

## 7. Firewall / network

Restrict exposed ports to the internal network/VLAN — frontend port (likely
443/80 via reverse proxy) and SSH for admin access. Backend (8080), gRPC
(50051), MongoDB, and Redis ports should not be exposed beyond the Docker
internal network unless specifically needed.

## 8. Email — Microsoft Graph API (production)

For production email sending at UW-Madison, use Microsoft Graph API instead
of SMTP. M365 is deprecating SMTP AUTH and Graph is the supported path.

### Setup steps (coordinate with UW IT):
1. Register an app in Azure AD (portal.azure.com → App registrations → New)
2. Add API permission: Microsoft Graph → Application → Mail.Send
3. Grant admin consent for the permission
4. Create a client secret under Certificates & Secrets
5. Note: tenant_id, client_id, client_secret

### Environment variables to add to .env:
```
GRAPH_TENANT_ID=your-tenant-id
GRAPH_CLIENT_ID=your-client-id
GRAPH_CLIENT_SECRET=your-client-secret
GRAPH_SENDER_EMAIL=sage-monitor@wisc.edu
```

### How it works (no SMTP needed):
POST https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token
  → get access token

POST https://graph.microsoft.com/v1.0/users/{sender}/sendMail
  → send email as the service account

### Implementation note:
Replace sendSMTP in internal/alerting/alerting.go with a sendGraph
function that fetches a token and calls the Graph sendMail endpoint.
The rest of the alerting pipeline (EvaluateCert, recipients, owner email)
stays unchanged — only the transport layer changes.

### Dev/testing:
Use Proton Mail Bridge (smtp.protonmail.ch:587) with platform SMTP config
via PUT /api/admin/config until Graph credentials are available.