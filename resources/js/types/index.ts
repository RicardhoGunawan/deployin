export interface User {
    id: number;
    name: string;
    email: string;
}

export interface Team {
    id: number;
    name: string;
}

export type Role = 'owner' | 'admin' | 'developer' | 'viewer';

export interface SharedProps {
    name: string;
    auth: { user: User | null; team?: Team; role?: Role; teams?: { id: number; name: string }[]; platform?: boolean };
    [key: string]: unknown;
}

export interface Project {
    id: string;
    name: string;
    description: string | null;
    created_at: string;
    environments?: Environment[];
}

export interface Environment {
    id: string;
    project_id: string;
    name: string;
    project?: Project;
    services?: Service[];
    shared_env_vars?: SharedEnvVar[];
}

export interface SharedEnvVar {
    id: number;
    key: string;
    is_secret: boolean;
}

// hostname mirrors Service.Hostname in Go: the name other services of the environment reach it by.
export function hostname(name: string): string {
    return name
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, '-')
        .replace(/^-+|-+$/g, '')
        .slice(0, 50)
        .replace(/-+$/, '');
}

export type ServiceStatus = 'created' | 'running' | 'stopped' | 'failed';

export interface Service {
    app_name: string;
    id: string;
    created_at: string;
    environment_id: string;
    name: string;
    description: string | null;
    image: string;
    database_engine: string | null;
    server_id: string | null;
    server?: Server;
    compose_file: string | null;
    volume_name: string | null;
    internal_port: number | null;
    start_command: string | null;
    cpu_limit: number | null;
    memory_limit_mb: number | null;
    restart_policy: string;
    status: ServiceStatus;
    container_name: string | null;
    needs_redeploy: boolean;
    source_type: 'image' | 'git' | 'compose' | 'drop';
    git_repo_url: string | null;
    git_branch: string | null;
    build_path: string;
    dockerfile_path: string;
    healthcheck_path: string | null;
    pre_deploy_command: string | null;
    post_deploy_command: string | null;
    auto_deploy: boolean;
    previews_enabled: boolean;
    replicas: number;
    git_provider_id: string | null;
    git_hook_id: string | null;
    preview_of: string | null;
    pr_number: number | null;
    environment?: Environment;
    domains?: Domain[];
    env_vars?: EnvVar[];
    redirects?: { id: number; regex: string; replacement: string; permanent: boolean }[];
    basic_auths?: { id: number; username: string }[];
    volumes?: { id: number; name: string; mount_path: string }[];
}

export type DeploymentStatus = 'queued' | 'building' | 'deploying' | 'success' | 'failed' | 'canceled';

export const activeStatuses: DeploymentStatus[] = ['queued', 'building', 'deploying'];

export interface Deployment {
    id: string;
    service_id: string;
    trigger_type: string;
    image: string;
    commit_sha: string | null;
    commit_message: string | null;
    rollback_of: string | null;
    status: DeploymentStatus;
    log?: string;
    error: string | null;
    started_at: string | null;
    finished_at: string | null;
    created_at: string;
    service?: Service;
}

export interface Domain {
    id: string;
    host: string;
    port: number | null;
    path_prefix: string;
    internal_path: string;
    strip_path: boolean;
    certificate_type: 'letsencrypt' | 'none';
    compose_service: string | null;
    https_enabled: boolean;
    www_redirect: boolean;
}

export interface EnvVar {
    id: number;
    key: string;
    is_secret: boolean;
    is_build_time: boolean;
}

export interface MetricSample {
    ts: string;
    cpu_pct: number | null;
    mem_bytes: number | null;
    mem_limit: number | null;
    net_rx: number | null;
    net_tx: number | null;
    disk_used: number | null;
    disk_total: number | null;
}

export interface NotificationChannel {
    id: number;
    type: string;
    name: string;
    enabled: boolean;
}

export interface AlertRule {
    id: number;
    name: string;
    metric: string;
    service_id: string | null;
    threshold: number | null;
    duration_minutes: number;
    cooldown_minutes: number;
    enabled: boolean;
    service?: { id: string; name: string };
}

export interface Alert {
    id: number;
    target_id: string;
    status: 'firing' | 'resolved';
    message: string;
    fired_at: string;
    resolved_at: string | null;
    rule?: AlertRule;
}

export interface BackupDestination {
    id: number;
    type: 'local' | 's3';
    name: string;
}

export interface BackupPolicy {
    destination_id: number;
    frequency: 'hourly' | 'daily' | 'weekly';
    keep: number;
    enabled: boolean;
    last_run_at: string | null;
}

export interface AuditLog {
    id: number;
    action: string;
    subject_type: string | null;
    subject_id: string | null;
    metadata: Record<string, unknown> | null;
    ip: string | null;
    user_agent: string | null;
    created_at: string;
    user?: User;
}

export interface Backup {
    id: number;
    service_id: string | null;
    volume_backup_id: number | null;
    trigger_type: string;
    status: 'running' | 'success' | 'failed';
    path: string | null;
    size_bytes: number | null;
    error: string | null;
    restore_status: 'running' | 'success' | 'failed' | null;
    restore_error: string | null;
    restored_at: string | null;
    created_at: string;
    service?: Service;
}

export interface DatabaseInfo {
    engine: string;
    host: string;
    port: number;
    restorable: boolean;
    images: string[];
    url?: string;
    user?: string;
    password?: string;
    name?: string;
}

export interface DatabaseEngineOption {
    key: string;
    name: string;
    images: string[];
    user: boolean;
    database: boolean;
}

export function formatBytes(v: number): string {
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = 0;
    while (v >= 1024 && i < units.length - 1) {
        v /= 1024;
        i++;
    }
    return `${v.toFixed(i ? 1 : 0)} ${units[i]}`;
}

export interface Membership {
    id: number;
    team_id: number;
    user_id: number;
    role: Role;
    user?: User;
}

export interface Invitation {
    id: number;
    email: string;
    role: Role;
    expires_at: string;
}

export interface APIToken {
    id: number;
    name: string;
    last_used_at: string | null;
    expires_at: string | null;
    created_at: string;
    team?: Team;
}

export interface Device {
    ref: string;
    ip_address: string | null;
    user_agent: string | null;
    last_activity: string;
    current: boolean;
}

export interface Server {
    id: string;
    name: string;
    host: string;
    port: number;
    username: string;
    public_key: string;
    host_key: string | null;
    status: 'pending' | 'ready' | 'unreachable' | 'bootstrapping';
    docker_version: string | null;
    error: string | null;
    last_seen_at: string | null;
}

export interface ScheduledTask {
    id: number;
    name: string;
    cron: string;
    command: string;
    compose_service: string | null;
    enabled: boolean;
    last_run_at: string | null;
    service?: Service;
}

export interface ScheduledTaskRun {
    id: number;
    scheduled_task_id: number;
    trigger_type: string;
    status: 'queued' | 'running' | 'success' | 'failed';
    output: string | null;
    started_at: string | null;
    finished_at: string | null;
    created_at: string;
}

export interface GitProvider {
    id: string;
    type: 'github' | 'gitlab';
    name: string;
    api_url: string;
    username: string;
    app_slug: string | null;
    installation_id: number | null;
    created_at: string;
}

export interface GitRepo {
    full_name: string;
    clone_url: string;
    default_branch: string;
    private: boolean;
}

export interface ServicePatch {
    id: number;
    type: 'create' | 'update' | 'delete';
    file_path: string;
    content: string;
    enabled: boolean;
}

export interface VolumeBackup {
    id: number;
    name: string;
    volume_id: number;
    destination_id: number;
    cron: string;
    keep: number;
    turn_off: boolean;
    enabled: boolean;
    last_run_at: string | null;
    volume?: { id: number; name: string; mount_path: string };
}
