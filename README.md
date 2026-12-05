<h1 align="center">Deployin</h1>

<p align="center">
  A self-hosted platform for deploying apps, databases and Docker Compose stacks to your own servers.<br>
  Think Dokploy or Coolify: a web panel, Git push to deploy, automatic HTTPS, backups, all on a VPS you own.
</p>

<p align="center">
  <img src="docs/screenshots/project.png" alt="A project with its services" width="900">
</p>

---

## Contents

- [Features](#features)
- [Quick start: install on a VPS](#quick-start-install-on-a-vps)
- [First steps](#first-steps)
- [Using Deployin](#using-deployin)
  - [Projects and environments](#projects-and-environments)
  - [Applications](#applications)
  - [Databases](#databases)
  - [Docker Compose and templates](#docker-compose-and-templates)
  - [Environment variables](#environment-variables)
  - [Domains and HTTPS](#domains-and-https)
  - [Deployments, rollbacks and auto-deploy](#deployments-rollbacks-and-auto-deploy)
  - [Preview deployments](#preview-deployments)
  - [Schedules](#schedules)
  - [Volume backups](#volume-backups)
  - [Patches](#patches)
  - [Logs, monitoring and terminal](#logs-monitoring-and-terminal)
  - [Advanced settings](#advanced-settings)
  - [Backups and S3 destinations](#backups-and-s3-destinations)
  - [Remote servers](#remote-servers)
  - [Users, roles and teams](#users-roles-and-teams)
  - [Notifications and alerts](#notifications-and-alerts)
  - [Audit logs and sessions](#audit-logs-and-sessions)
  - [Web server settings](#web-server-settings)
  - [REST API](#rest-api)
- [Operating Deployin](#operating-deployin)
- [Security notes](#security-notes)
- [Development](#development)
- [Architecture](#architecture)
- [Known limitations](#known-limitations)
- [License](#license)

---

## Features

- **Applications** from a GitHub repository (built with your Dockerfile), a Docker image, or an uploaded `.zip`.
- **Databases** with one click: PostgreSQL, MySQL, MariaDB, MongoDB and Redis. You pick the version, and credentials are generated for you.
- **Docker Compose** stacks and ready-made **templates**: WordPress, Gitea, n8n, Uptime Kuma and Vaultwarden.
- **Automatic HTTPS** through a bundled Traefik reverse proxy with Let's Encrypt, plus free `*.sslip.io` domains that need no DNS.
- **Zero-downtime deploys** with health checks, **rollbacks**, deploy on `git push`, and **preview deployments** for pull requests.
- **Environment variables** per service and per environment, with references such as `${{postgres.DATABASE_URL}}`.
- **Backups** of databases and volumes to S3-compatible storage (AWS S3, Cloudflare R2, MinIO) or a local folder, with restore for databases.
- **Schedules** (cron jobs inside your containers), **patches** (edit files before each build), **live logs**, **metrics** and a **web terminal**.
- **Remote servers** over SSH, so one panel manages several VPS.
- **Teams and roles**, invitations, two-factor authentication, an **audit log**, **notifications** through Telegram and a **REST API**.

---

## Quick start: install on a VPS

### Requirements

- A Linux VPS (Ubuntu 22.04/24.04 or Debian 12 recommended) with **2 GB RAM or more**.
- Root access, or a user with `sudo`.
- Ports **3000** (the panel), **80** and **443** (your apps) open to the internet.
- Docker is installed for you if it is missing.

### Install

One command, no clone needed:

```bash
curl -fsSL https://github.com/RicardhoGunawan/deployin/releases/latest/download/install.sh | sudo sh
```

The panel is installed in `/opt/deployin`. Prefer to read the script first? Download it, look, then run `sudo sh install.sh`. From a clone of this repository, `sudo ./install.sh` works too.

The installer:

1. installs Docker if it is missing;
2. downloads the released panel image from GitHub Container Registry. The image holds the panel as a single Go binary, so you don't need Go or Node.js on the server. If it can't be downloaded, the installer builds it from the checkout instead;
3. writes `deploy/.env` with a random encryption key and database password;
4. starts the panel, its PostgreSQL database, a queue worker and the scheduler.

When it finishes, open **`http://YOUR-SERVER-IP:3000`**.

If a firewall is enabled, open the ports first:

```bash
sudo ufw allow 3000,80,443/tcp
```

### Optional: serve the panel over HTTPS on a domain

Without a domain, the panel is served over plain HTTP on port 3000. To give it a domain with HTTPS, point the domain's DNS `A` record at the server, then run:

```bash
curl -fsSL https://github.com/RicardhoGunawan/deployin/releases/latest/download/install.sh | sudo PANEL_DOMAIN=panel.example.com sh
```

The panel is then reachable only at `https://panel.example.com`, and port 3000 is bound to localhost. You can run this at any time later; your data is kept.

---

## First steps

### 1. Create the first admin

The first visit opens the setup page. Create the owner account and your team. The base domain and the Let's Encrypt email are optional and can be changed later under **Web Server**.

<img src="docs/screenshots/setup.png" alt="Setup page" width="700">

Right after setup, the Traefik reverse proxy starts on ports 80 and 443, so your apps can get domains straight away. Later sign-ins use the login page:

<img src="docs/screenshots/login.png" alt="Login page" width="700">

### 2. The dashboard

**Home** shows your projects, services, what is running and the latest deployments.

<img src="docs/screenshots/dashboard.png" alt="Dashboard" width="900">

### 3. Deploy something in five minutes

1. **Projects** → create a project, for example `Shop`.
2. **Create Service** → **Application** → name it `web`.
3. On the service page, under **Provider**, choose **Docker** and enter an image such as `nginx:alpine`. You can also connect GitHub, or upload a `.zip` that contains a Dockerfile.
4. Under **Advanced** → **Health & Hooks**, set the **container port** the app listens on (`80` for nginx).
5. **Domains** → **Add Domain** → click 🎲 to generate a free `*.sslip.io` domain → **Create**.
6. Click **Deploy**. Follow the build log, then open your domain.

---

## Using Deployin

### Projects and environments

A **project** groups related services, for example a shop with its web app, API and database. Each project has one or more **environments**, such as `production` and `staging`. Switch environments with the selector next to the project name, create new ones, or **duplicate** an environment to clone all its services.

<img src="docs/screenshots/projects.png" alt="Projects list" width="900">

From the project header you can:

- **Create Service**: an application, a database, Docker Compose, or a template;
- **edit** (✏️) the project's name and description;
- **delete** (🗑️) the project once it has no services;
- **Deploy all** services of the current environment;
- open the **environment variables** shared by every service of the environment (the terminal icon next to the environment name).

<img src="docs/screenshots/create-service-menu.png" alt="Create Service menu" width="900">

### Applications

An application's page has these tabs: **General, Environment, Domains, Deployments, Preview Deployments, Schedules, Volume Backups, Logs, Patches, Monitoring, Advanced**.

<img src="docs/screenshots/service-general.png" alt="Application General tab" width="900">

**General** holds:

- **Deploy settings:** Deploy, Reload, Start/Stop, Open Terminal, and the Autodeploy toggle.
- **Provider:**
  - **GitHub:** pick a repository and branch from a connected GitHub account.
  - **Docker:** any public image, for example `ghcr.io/owner/app:1.2`.
  - **Drop:** upload a `.zip` of your code with a Dockerfile, up to 100 MB.
- **Build Type:** the path to the Dockerfile.

Renaming a service (✏️ in the header) changes only its display name. Its internal hostname stays the same, so services that connect to it keep working.

### Databases

**Create Service → Database** asks for:

- the **engine**;
- the **database name** and **user**;
- a **password**, generated for you (you can regenerate or reveal it);
- the **Docker image version**.

<img src="docs/screenshots/create-database.png" alt="Create database dialog" width="900">

| Engine | Versions offered |
| --- | --- |
| PostgreSQL | 17, 16, 15, 14 (Alpine) |
| MySQL | 8.4, 8.0 |
| MariaDB | 11.4, 10.11, 10.6 |
| MongoDB | 8, 7, 6 |
| Redis | 7, 8, 6 (Alpine) |

A database page has the tabs **General, Environment, Logs, Monitoring, Backups, Advanced**. **Internal Credentials** shows the user, database name, password, port, internal host and a ready-to-use connection URL. Databases are reachable only from services in the same environment, never from the internet.

<img src="docs/screenshots/database-general.png" alt="Database credentials" width="900">

Under **Advanced** you can change the Docker image version. Back up first before a major version change: newer engines may not read older data files.

<img src="docs/screenshots/database-advanced.png" alt="Database advanced settings" width="900">

### Docker Compose and templates

- **Docker Compose:** paste a `docker-compose.yml`. Each service needs an `image` (building from source isn't supported in compose), and only named volumes and tmpfs can be mounted. Host bind mounts and other risky options are refused for safety.
- **Templates:** one-click WordPress (with MariaDB), Gitea, n8n, Uptime Kuma and Vaultwarden, with generated secrets.

For a compose service, each domain and schedule picks which compose service it targets.

### Environment variables

The **Environment** tab of a service has two text areas in `.env` format:

- **Environment:** runtime variables.
- **Build-time Arguments:** passed to `docker build` as `--build-arg`.

Saving replaces the plain variables in one go. Secret variables, for example generated database passwords, are kept and shown as chips.

<img src="docs/screenshots/service-environment.png" alt="Environment tab" width="900">

**Shared variables.** The terminal icon next to the environment name opens variables that every service in the environment receives. A service's own variable with the same key wins.

<img src="docs/screenshots/environment-variables.png" alt="Shared environment variables" width="900">

**References** are filled in at deploy time:

```env
DATABASE_URL=${{postgres.DATABASE_URL}}   # a variable of the service named "postgres"
API_BASE=http://${{api.HOST}}:${{api.PORT}} # another service's internal host and port
REGION=${{environment.REGION}}             # a shared variable of the environment
```

### Domains and HTTPS

**Domains → Add Domain** has these fields:

| Field | What it does |
| --- | --- |
| **Host** | Your domain. 🎲 generates `name-random-YOUR-IP.sslip.io`, which works with no DNS setup. |
| **Path** | Route only this path, for example `/api`. |
| **Internal Path** | The path your app expects; it is added in front before forwarding. |
| **Strip Path** | Remove the external path before forwarding. |
| **Container Port** | The port your app listens on inside the container. |
| **HTTPS** + **Certificate Provider** | **Let's Encrypt** issues a free certificate. **None** uses whatever certificate Traefik already has. |
| **Redirect www** | Send `www.host` to `host`. |

<img src="docs/screenshots/domain-dialog.png" alt="Domain dialog" width="900">

Domains are shown as cards. Each card can be edited, deleted, or checked with **Validate DNS**, which tells you whether the domain points at this server. For your own domain, create a DNS `A` record that points at the server's public IP. Changes apply on the next deploy.

<img src="docs/screenshots/service-domains.png" alt="Domains tab" width="900">

### Deployments, rollbacks and auto-deploy

Every deploy is recorded with its trigger, commit, image and full log. A new container must pass its health check before traffic moves to it, so a broken release never replaces a working one.

<img src="docs/screenshots/service-deployments.png" alt="Deployments tab" width="900">
<img src="docs/screenshots/deployment-log.png" alt="Deployment log" width="900">

- **Rollback:** redeploy the image of any earlier successful deployment.
- **Cancel:** stop a deployment that is still building.
- **Auto-deploy on push:** with **Autodeploy** on, a push to the branch deploys automatically. Repositories picked through a connected GitHub account set this up for you. For anything else, the Deployments tab shows a webhook URL and secret; signed GitHub (`X-Hub-Signature-256`) and Gitea (`X-Gitea-Signature`) webhooks are accepted.

Every action that changes something (Deploy, Reload, Stop, Rollback, Delete, Log out, …) asks for confirmation first:

<img src="docs/screenshots/confirm-dialog.png" alt="Confirmation dialog" width="700">

### Preview deployments

For GitHub services, turn on **Preview Deployments**. Each pull request then gets its own temporary deployment at `<name>-pr-<number>.<base domain>`, which is removed when the PR closes. Pull requests from forks are never built, because they would run with your secrets.

### Schedules

Run commands inside the running container on a cron schedule, for example `0 3 * * *` (03:00 every day). Each task can be run now, enabled or disabled, and keeps a history of its runs and their output.

<img src="docs/screenshots/service-schedules.png" alt="Schedules tab" width="900">

### Volume backups

Back up a service's named volume (add volumes under **Advanced → Volumes**) to an S3 destination as a `.tar.gz`, on a cron schedule:

- **Keep Latest Backups:** older archives are deleted.
- **Stop the container during the backup:** gives a consistent copy of files that change while the backup runs.
- **Run now:** back up immediately.

<img src="docs/screenshots/service-volume-backups.png" alt="Volume Backups tab" width="900">

### Patches

Patches change files of your repository after it is cloned and before the image is built, on every deploy. They are useful for a config tweak you don't want to commit upstream.

- **Create:** write a new file, or replace an existing one.
- **Update:** replace a file that must already exist. The build fails if it doesn't, so a stale patch is noticed.
- **Delete:** remove a file.

Paths are relative to the repository root, cannot leave it, and cannot touch `.git`.

<img src="docs/screenshots/service-patches.png" alt="Patches tab" width="900">

### Logs, monitoring and terminal

- **Logs:** live container logs, with a filter, pause and download.
- **Monitoring:** CPU, memory and network charts per service. The **Monitoring** and **Overview** pages in the sidebar cover the whole server.
- **Open Terminal:** a shell inside the running container, in the browser. Owners and admins only; every session is recorded in the audit log.

<img src="docs/screenshots/monitoring.png" alt="Monitoring" width="900">

### Advanced settings

- **Run Command:** override the container's start command.
- **Cluster Settings:** number of replicas.
- **Resources:** memory and CPU limits, restart policy.
- **Health & Hooks:**
  - container port;
  - health check path;
  - pre-deploy command, which runs in a one-off container (for example database migrations);
  - post-deploy command.
- **Volumes:** named Docker volumes mounted at a path inside the container.
- **Redirects:** regex redirects handled by Traefik.
- **Security:** HTTP basic auth in front of the app.

<img src="docs/screenshots/service-advanced.png" alt="Advanced tab" width="900">

### Backups and S3 destinations

**S3 Destinations** stores where backups go: AWS S3, Cloudflare R2, MinIO or any S3-compatible storage, or a local folder. Access keys are stored encrypted.

<img src="docs/screenshots/s3-destinations.png" alt="S3 Destinations" width="900">

- **Database backups:** a database's **Backups** tab can back up now, or on a policy (hourly, daily or weekly, keeping the latest N). **Restore** replaces the database's data with a backup, after you type the database name to confirm.

  <img src="docs/screenshots/database-backups.png" alt="Database backups" width="900">

- **Panel backup:** under **S3 Destinations → Platform database**, back up Deployin's own database now, and then daily at 03:00 UTC.

### Remote servers

**Remote Servers** lets one panel deploy to other machines over SSH:

1. Add the server (host, port, user). Deployin shows a public key; add it to `~/.ssh/authorized_keys` of that user.
2. **Validate connection.** The server's host key is saved the first time, and later connections must match it.
3. **Bootstrap.** This installs Docker (if missing) and Traefik on the server. It needs root or passwordless `sudo`.

Then pick that server when you create a service.

<img src="docs/screenshots/servers.png" alt="Remote servers" width="900">

### Users, roles and teams

**Users** lists your team's members and invitations. An invitation creates a link that expires in 7 days.

| Role | Can |
| --- | --- |
| **Owner** | Everything, including platform settings |
| **Admin** | Manage members, settings, Git providers, destinations; open terminals |
| **Developer** | Create, configure, deploy and delete projects and services |
| **Viewer** | Read only. Secrets and database credentials are hidden |

You can belong to several teams and switch between them from the menu at the top left. Enable **two-factor authentication** under **Profile**.

<img src="docs/screenshots/users.png" alt="Users" width="900">

### Notifications and alerts

Add a **Telegram channel** (a bot token from [@BotFather](https://t.me/BotFather) and your chat ID), then **rules** for:

- high CPU, memory or disk usage;
- a service that is down;
- a failed deployment;
- a server that is offline.

<img src="docs/screenshots/notifications.png" alt="Notifications" width="900">

Discord, Slack, email and webhook channels are built in but not offered yet.

### Audit logs and sessions

- **Audit Logs:** who did what, and when. Every change to projects, services, domains, members and settings is recorded.
- **Sessions:** the devices signed in to your account; you can sign any of them out.

<img src="docs/screenshots/audit-logs.png" alt="Audit logs" width="900">

### Web server settings

**Web Server** holds:

- **Base domain:** templates and PR previews get `<name>.<base domain>`.
- **Let's Encrypt email:** optional; certificate expiry warnings go to this address.
- **Public IP:** detected automatically. Override it only if the server is reached at a different address.
- **Wildcard certificate:** one `*.base-domain` certificate through Cloudflare's DNS challenge.
- **Restart proxy:** restarts Traefik.

<img src="docs/screenshots/web-server.png" alt="Web Server settings" width="900">

**Git** connects GitHub accounts or GitHub Apps, so you can pick repositories and deploy on push.

<img src="docs/screenshots/git.png" alt="Git providers" width="900">

### REST API

Create a token under **Profile → API tokens**, then send it as a bearer token:

```bash
curl -H "Authorization: Bearer $TOKEN" https://panel.example.com/api/v1/services
curl -X POST -H "Authorization: Bearer $TOKEN" https://panel.example.com/api/v1/services/<id>/deployments
```

| Method | Endpoint | |
| --- | --- | --- |
| GET | `/api/v1/user` | The token's user |
| GET | `/api/v1/projects` | Projects |
| GET | `/api/v1/services`, `/api/v1/services/{id}` | Services |
| POST | `/api/v1/services/{id}/deployments` | Start a deployment |
| GET | `/api/v1/deployments/{id}` | A deployment and its status |

The full specification is served at `/api/v1/openapi.json`.

---

## Operating Deployin

### Updating

No `git pull` needed. The panel checks for a new release every hour. When one is out, **Web Server → Deployin** shows it with an **Update** button (owner only). Updating downloads the new image and restarts the panel within a minute or two. Your apps keep running, database migrations run automatically, and the update is recorded in the audit log.

From the server, the same thing is:

```bash
cd /opt/deployin/deploy
docker compose pull && docker compose up -d --wait
```

When a release note says the compose file or installer changed, run the install command again instead: it fetches the new files and keeps `deploy/.env`. A panel built from a clone without a released image updates with `git pull && sudo ./install.sh`.

### Releasing a new version (maintainers)

```bash
git tag v1.2.0
git push origin v1.2.0
```

The **Release** workflow builds the image for amd64 and arm64, pushes `ghcr.io/<owner>/<repo>:v1.2.0` and `:latest`, and creates a GitHub release with generated notes. Installed panels offer the update within an hour. After the first release, make the package public under the repository's **Packages** settings so servers can download it without logging in.

### Where things live

- `/opt/deployin/deploy/.env` (or `deploy/.env` in a clone): the encryption key (`APP_KEY`) and database password. **Back this file up and keep it private.** Without `APP_KEY`, stored secrets cannot be decrypted.
- Docker volumes `deployin_postgres` (the panel's data) and `deployin_storage` (uploads).
- Containers: `deployin-app-1`, `-worker-1`, `-scheduler-1`, `-db-1`, and the proxy `paas-traefik`.

### Useful commands

Run these from `/opt/deployin/deploy`:

```bash
docker compose ps                         # status of the panel's containers
docker compose logs -f app worker         # panel and worker logs
docker compose exec app ./app proxy:install   # (re)start the Traefik proxy
docker compose exec app ./app queue:failed    # list failed background jobs
```

### Uninstalling

```bash
cd /opt/deployin/deploy
docker compose down        # stops the panel; data volumes are kept
docker compose down -v     # also deletes the panel's database: this cannot be undone
```

Apps you deployed keep running until you remove their containers.

---

## Security notes

- The panel controls Docker on the server (`/var/run/docker.sock`), so **an owner or admin account is effectively root on the server**. Use strong passwords and two-factor authentication.
- Without `PANEL_DOMAIN`, passwords and session cookies travel unencrypted over HTTP. Use a panel domain on untrusted networks.
- Secrets (environment secrets, Git tokens, S3 keys, database credentials) are encrypted at rest with `APP_KEY`.
- Shell commands are never built from user input. Compose files cannot mount host paths, run privileged, or use host networking.
- To report a vulnerability, please open a private security advisory on the repository instead of a public issue.

---

## Development

### Requirements

- Go 1.27+
- Node.js 22+
- PostgreSQL 17
- Docker (to deploy anything)

### Run locally

```bash
cp .env.example .env
go run . key:generate
# set DATABASE_URL in .env, for example postgres://postgres@127.0.0.1/deployin
npm install
go run . migrate
npm run dev        # Go server, queue worker and Vite, with live reload
```

Open the URL printed by the server. For scheduled tasks (metrics, backups, IP detection), also run `go run . schedule:work`.

### Checks

```bash
go test ./...                                            # unit and feature tests
go test -tags integration ./tests/feature -run Docker    # tests against a real Docker daemon
go vet ./... && gofmt -l .
npm run check          # lint and format
npm run types:check    # TypeScript / vue-tsc
npm run build          # production assets
```

CI runs all of these except the integration tests on every push.

---

## Architecture

- **Backend:** [Laravel for Go](https://laravel.com/go/docs) (routing, ORM, queues, scheduler, validation).
- **Frontend:** Inertia + Vue 3 + TypeScript + Tailwind, with shadcn-vue components.
- **Data:** PostgreSQL. Background work (deployments, backups, restores, server bootstrap) runs on the database queue.
- **Runtime:** Docker for every service, with Traefik v3 routing domains and issuing certificates. Remote servers are driven over SSH.

```
actions/     deployments, backups, domains, servers: the core logic
handlers/    one package per resource (HTTP handlers)
models/      database models and authorization
docker/      Docker, Compose and Traefik helpers
resources/js/pages and components: the Vue UI
deploy/      production docker-compose.yml used by install.sh
docs/        decisions log and screenshots
```

Design decisions are recorded, in Indonesian, in [`docs/DECISIONS.md`](docs/DECISIONS.md).

---

## Known limitations

- Restoring a **volume** backup is not available yet. Database backups can be restored.
- Bind mounts to host paths and publishing container ports directly are intentionally not offered.
- Docker Swarm is not supported. Replicas run on a single server.
- Custom Traefik entrypoints, custom certificate resolvers and file-provider middlewares are not configurable yet.

---

## License

Deployin is open-source software licensed under the [MIT license](LICENSE.md).
