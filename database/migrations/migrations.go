package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_04_000000_create_platform_tables", Run: createPlatformTables},
	{Name: "2026_12_04_000001_add_git_builds", Run: addGitBuilds},
	{Name: "2026_12_04_000002_create_monitoring_tables", Run: createMonitoringTables},
	{Name: "2026_12_04_000003_create_backup_tables", Run: createBackupTables},
	{Name: "2026_12_04_000004_add_backup_restores", Run: addBackupRestores},
	{Name: "2026_12_04_000005_add_teams_and_account_security", Run: addTeamsAndAccountSecurity},
	{Name: "2026_12_04_000006_create_servers_table", Run: createServersTable},
	{Name: "2026_12_04_000007_add_compose", Run: addCompose},
	{Name: "2026_12_04_000008_create_scheduled_tasks", Run: createScheduledTasks},
	{Name: "2026_12_04_000009_add_previews", Run: addPreviews},
	{Name: "2026_12_04_000010_create_shared_env_vars", Run: createSharedEnvVars},
	{Name: "2026_12_04_000011_add_replicas", Run: addReplicas},
	{Name: "2026_12_04_000012_add_www_redirect", Run: addWWWRedirect},
	{Name: "2026_12_04_000013_create_git_providers", Run: createGitProviders},
	{Name: "2026_12_04_000014_add_git_hook_id", Run: addGitHookID},
	{Name: "2026_12_04_000015_create_service_advanced", Run: createServiceAdvanced},
	{Name: "2026_12_04_000016_add_git_provider_oauth", Run: addGitProviderOAuth},
	{Name: "2026_12_04_000017_add_github_apps", Run: addGitHubApps},
	{Name: "2026_12_04_000018_add_service_description", Run: addServiceDescription},
	{Name: "2026_12_05_000019_add_patches_and_volume_backups", Run: addPatchesAndVolumeBackups},
	{Name: "2026_12_05_000020_add_domain_routing_options", Run: addDomainRoutingOptions},
	{Name: "2026_12_05_000021_add_service_app_name", Run: addServiceAppName},
}
