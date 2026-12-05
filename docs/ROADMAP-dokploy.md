# Menyamakan fitur dengan Dokploy

Acuan: daftar fitur dan menu Dokploy. Tampilan tetap shadcn-vue murni (keputusan pemilik proyek). Centang berarti sudah ada beserta tes dan UI.

## Batch 1 — Kerangka tampilan dan navigasi
- [x] ~~Tema ala Dokploy~~ dibatalkan; tetap shadcn-vue neutral
- [~] Sidebar Home (Traefik/Docker/Requests/Swarm menyusul di batch 4/6): Home, Projects, Overview, Monitoring, Schedules, Traefik File System, Docker, Requests, Swarm
- [~] Sidebar Settings (item lain muncul saat fiturnya jadi): Web Server, Profile, Sessions, Remote Servers, Deployments, Users, Audit Logs, SSH Keys, AI, Tags, Git, Registry, Logs & Metrics, Secrets, DNS Providers, S3 Destinations, Certificates, Notifications, License, SSO, Whitelabeling
- [x] Halaman Overview (semua service lintas project)
- [x] Halaman Schedules global
- [x] Halaman Audit Logs
- [x] Halaman Sessions (dipisah dari Profile)
- [x] S3 Destinations (menu ke halaman Backups yang berisi destinations)

## Batch 2 — Advanced per service
- [x] Named volumes (bind mount & file mount menunggu keputusan)
- [ ] Ports (publish port)
- [x] Redirects (regex)
- [x] Security (basic auth)
- [ ] Traefik config kustom per service
- [ ] Cluster: replicas + registry
- [ ] Database: port eksternal, image kustom

## Batch 3 — Integrasi
- [ ] SSH Keys
- [x] Git providers GitHub + GitLab (token, pilih repo dan branch)
- [x] Webhook otomatis saat service dibuat dari provider (auto-deploy tanpa setup manual)
- [-] Gitea, Bitbucket, GitLab, Git URL: tidak dipakai untuk sekarang (keputusan pemilik); hanya GitHub, Docker, Drop
- [x] Drop (upload zip lalu deploy)
- [x] Connect GitHub satu klik (GitHub App via manifest, pilih repo di GitHub) + OAuth GitLab
- [ ] Registry privat
- [ ] Certificates kustom
- [ ] DNS Providers (Cloudflare sudah ada sebagian)
- [ ] Secrets (vault)
- [ ] Tags project

## Batch 4 — Server & Docker
- [ ] Docker: daftar container, image, network, volume
- [ ] Traefik File System (editor konfigurasi dinamis)
- [ ] Requests (analitik access log Traefik)
- [ ] Logs & Metrics (retensi)
- [ ] Deployments (concurrent builds)

## Batch 5 — Fitur service lain
- [ ] Preview Deployments tab
- [ ] Volume Backups
- [ ] Patches
- [ ] Compose dari Git

## Batch 6 — Docker Swarm
## Batch 7 — Enterprise: SSO, custom roles, whitelabeling, license
## Batch 8 — AI providers
