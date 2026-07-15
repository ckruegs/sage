# Sage — TLS Certificate Monitor

**Sage** is an open-source, self-hosted TLS/X.509 certificate monitoring platform built for enterprise intranet environments. It helps IT teams discover, track, and manage certificates across their network before they expire — with real-time scanning, team-based ownership, and automated email alerting.

---

## Features

- **Certificate Discovery** — scan individual hosts, wildcard patterns, or entire subnets (CIDR) for TLS certificates
- **Real-time Scan Progress** — WebSocket-powered progress bar and cancel support for in-flight scans
- **Certificate Inventory** — full chain inspection with subject, issuer, SANs, serial number, expiry timeline, and IP addresses
- **Team-based Ownership** — certificates are assigned to teams; any team member can manage them
- **Automated Alerts** — daily evaluation of certificate expiry; email notifications sent to cert owners, team members, org admins, and a configurable platform default address
- **Multi-tenant** — multiple organizations, each with their own teams, users, and certificate inventories
- **Role-based Access** — super admin, org admin, team admin, and team member roles with appropriate permission gates
- **Scheduled Scans** — automated recurring scans with configurable intervals, concurrency, scan mode (normal/slow/stealth), and maintenance windows
- **Dashboard** — expiry timeline, certificate inventory donut, soonest expiring list, and ownership coverage charts
- **CSV Export** — export full certificate inventory to CSV for reporting and audits
- **PDF Export** — print-ready dashboard summary for meetings
- **Audit Logging** — every action (scan, claim, assign, delete, password change) is logged with actor, timestamp, and IP
- **gRPC + REST** — dual API: REST for the web frontend, gRPC for service-to-service or CLI use
- **Docker Compose** — single-command deployment with MongoDB, Redis, backend, and frontend

---

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│                     React Frontend                       │
│         (Dashboard, Certificates, Alerts, Schedules)     │
└────────────────────────┬────────────────────────────────┘
                         │ REST + WebSocket
┌────────────────────────▼────────────────────────────────┐
│                   Go REST API (Gin)                      │
│   Auth · Orgs · Hosts · Scans · Alerts · Schedules      │
├─────────────────────────────────────────────────────────┤
│                   Go gRPC Server                         │
│              ScanHost · ScanRange RPCs                   │
├──────────────┬──────────────────────────────────────────┤
│   Scheduler  │  Scanner  │  Alerting  │  Job Manager    │
└──────┬───────┴─────┬─────┴─────┬──────┴────────────────┘
       │             │           │
┌──────▼──────┐  ┌───▼────┐  ┌──▼──────┐
│   MongoDB   │  │ Redis  │  │  SMTP   │
│  (certs,    │  │(tokens,│  │ (email  │
│  orgs,      │  │ rates) │  │ alerts) │
│  schedules) │  └────────┘  └─────────┘
└─────────────┘
```

**Stack:**
- **Backend:** Go 1.24 (Gin, gRPC, MongoDB driver)
- **Frontend:** React 18 (Tailwind CSS, Recharts, lucide-react)
- **Database:** MongoDB 7
- **Cache / Token Revocation:** Redis 7
- **Email:** SMTP (Proton Mail Bridge for dev; Microsoft Graph API for production M365)
- **Containerization:** Docker Compose

---

## Quick Start

### Prerequisites

- Docker Desktop (or Docker Engine + Compose)
- Go 1.24+ (for local development)
- Node.js 20+ (for local frontend development)

### Run with Docker Compose

```bash
git clone https://github.com/ckruegs/sage.git
cd sage
cp .env.example .env
# Edit .env with your JWT secret and any other settings
docker compose up -d
```

Frontend: http://localhost
Backend API: http://localhost:8080

Default super admin credentials are set via environment variables (see `.env.example`).

### Local Development

**Start dependencies:**
```bash
docker compose up -d mongo redis
```

**Backend:**
```bash
go run ./cmd/...
```

**Frontend:**
```bash
cd frontend
npm install
npm start
```

---

## Configuration

Copy `.env.example` to `.env` and configure:

```env
# MongoDB
MONGODB_URI=mongodb://localhost:27017
MONGODB_DATABASE=sage
MONGODB_COLLECTION=certificates

# Redis
REDIS_ADDR=localhost:6379
REDIS_PASSWORD=

# Auth
JWT_SECRET=change-me-to-a-long-random-string
JWT_EXPIRATION_HOURS=24

# Alerting
ALERT_DEFAULT_EMAIL=admin@yourorg.com

# Ports
GRPC_PORT=50051
RESTAPI_PORT=8080
```

### Email / SMTP

Sage uses SMTP for alert emails. Configure via the Admin → Platform Config API endpoint:

```json
{
  "smtp_config": {
    "host": "127.0.0.1",
    "port": 1025,
    "username": "you@email.com",
    "password": "bridge-password",
    "from_address": "you@email.com",
    "from_name": "Sage Certificate Monitor",
    "tls": false
  }
}
```

For production Microsoft 365 environments, see [DEPLOYMENT.md](./DEPLOYMENT.md) for Microsoft Graph API setup.

---

## Project Structure

```
sage/
├── cmd/
│   └── scanner/          # Application entrypoint (main.go)
├── internal/
│   ├── alerting/         # Certificate expiry alerting (email + webhook)
│   ├── audit/            # Audit log types and async logger
│   ├── auth/             # JWT, bcrypt, token revocation, memberships
│   ├── cache/            # Redis client
│   ├── config/           # Environment variable loading
│   ├── database/         # MongoDB repositories (certs, orgs, schedules)
│   ├── jobs/             # In-memory scan job tracking with cancellation
│   ├── metrics/          # Prometheus metrics
│   ├── middleware/        # Rate limiting
│   ├── models/           # Shared data models
│   ├── scanner/          # TLS scanning (ScanHost, ScanRange, ExpandSubnet)
│   └── scheduler/        # Scheduled scan runner + daily alert evaluation
├── restapi/
│   ├── handlers/         # Gin HTTP handlers (auth, orgs, users, schedules)
│   └── restapi.go        # Server setup, routing, WebSocket, middleware
├── proto/                # Protobuf definitions and generated Go code
├── frontend/             # React application
│   └── src/
│       ├── components/   # UI components (Dashboard, Certificates, etc.)
│       ├── hooks/        # Custom React hooks (useTeams, useScanJobs)
│       └── services/     # API client (api.js)
├── docs/                 # Additional documentation
├── docker-compose.yml
├── Dockerfile
└── DEPLOYMENT.md         # Production deployment guide
```

---

## API Overview

All endpoints require a `Bearer` JWT token except `/auth/login`.

| Method | Path | Description |
|--------|------|-------------|
| POST | `/auth/login` | Obtain JWT |
| POST | `/auth/logout` | Revoke token |
| GET | `/auth/me` | Current user info |
| GET | `/api/hosts` | List certificate records |
| POST | `/api/scan` | Scan a single host |
| POST | `/api/scan/range` | Scan a subnet or wildcard |
| DELETE | `/api/scan-jobs/:id` | Cancel a running scan |
| POST | `/api/hosts/:hostname/claim` | Assign cert to team |
| DELETE | `/api/hosts/:hostname/claim` | Release ownership |
| POST | `/api/hosts/:hostname/assign` | Admin-assign to team |
| DELETE | `/api/hosts/:hostname` | Delete certificate record |
| GET | `/api/stats` | Certificate statistics |
| GET | `/api/orgs` | List organizations (super admin) |
| GET | `/api/orgs/:id/teams` | List teams |
| GET | `/api/orgs/:id/users` | List users (org admin) |
| GET | `/api/orgs/:id/alerts/channels` | List alert channels |
| POST | `/api/orgs/:id/alerts/channels` | Create alert channel |
| GET | `/api/orgs/:id/schedules` | List scheduled scans |
| POST | `/api/orgs/:id/schedules` | Create scheduled scan |
| GET | `/ws` | WebSocket for real-time scan progress |

---

## Roles

| Role | Capabilities |
|------|-------------|
| `super_admin` | Full access across all organizations |
| `org_admin` | Manage users, teams, schedules, and all certs within their org |
| `team_admin` | Manage team members and certs owned by their team |
| `team_user` | Scan hosts, view and manage certs owned by their team |

---

## Alerting

Sage evaluates all certificate records daily and sends email alerts when expiry thresholds are crossed (`90`, `30`, `14`, `7`, `1` days). Recipients per alert:

1. Alert channel configured recipients
2. Certificate contact person email
3. All org admin emails
4. Platform default email (`ALERT_DEFAULT_EMAIL`)

Alerts will not re-fire for the same cert + threshold until the cert is renewed (> 90 days remaining resets the alert state).

---

## Deployment

See [DEPLOYMENT.md](./DEPLOYMENT.md) for:
- CORS and WebSocket origin configuration for intranet deployment
- TLS certificate setup (internal CA)
- gRPC TLS hardening
- Microsoft Graph API email for M365 production environments
- Secret management
- Firewall / network recommendations

---

## Roadmap

- [ ] Certificate grade/score badge (A/B/C based on algorithm, key size, expiry)
- [ ] CA inventory chart
- [ ] Notes/comments on certificates
- [ ] Wildcard and self-signed cert flagging
- [ ] Port selection beyond 443
- [ ] Bulk certificate operations
- [ ] WebSocket live data refresh across all pages
- [ ] Scheduled PDF email reports
- [ ] Microsoft Graph API email integration
- [ ] gRPC TLS hardening

---

## License

MIT License — see [LICENSE](./LICENSE) for details.

---

## Contributing

Pull requests are welcome. For major changes, please open an issue first to discuss what you'd like to change.