<script setup lang="ts">
import {
    AppWindow,
    Database,
    Download,
    Layers,
    Pause,
    Play,
    Rocket,
    RotateCw,
    Square,
    SquareTerminal,
    TriangleAlert,
    X,
} from '@lucide/vue';
import { Head, Link, router, useForm, usePage } from '@inertiajs/vue3';
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import ConfirmDelete from '@/components/ConfirmDelete.vue';
import EditDetails from '@/components/EditDetails.vue';
import SecretInput from '@/components/SecretInput.vue';
import ServiceSource from '@/components/ServiceSource.vue';
import EmptyState from '@/components/EmptyState.vue';
import PanelItem from '@/components/PanelItem.vue';
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
    DialogTrigger,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import DatabaseBackups from '@/components/DatabaseBackups.vue';
import MetricsPanel from '@/components/MetricsPanel.vue';
import ScheduledTasks from '@/components/ScheduledTasks.vue';
import ServiceDomains from '@/components/ServiceDomains.vue';
import ServicePatches from '@/components/ServicePatches.vue';
import VolumeBackups from '@/components/VolumeBackups.vue';
import ServiceGuards from '@/components/ServiceGuards.vue';
import WebTerminal from '@/components/WebTerminal.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import Panel from '@/components/Panel.vue';
import { Badge } from '@/components/ui/badge';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import AppLayout from '@/layouts/AppLayout.vue';
import { hostname } from '@/types';
import type {
    Backup,
    BackupDestination,
    BackupPolicy,
    DatabaseInfo,
    Deployment,
    GitProvider,
    ScheduledTask,
    ScheduledTaskRun,
    Service,
    ServicePatch,
    SharedProps,
    VolumeBackup,
} from '@/types';
import { confirmAction, confirmThen } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
const props = defineProps<{
    service: Service;
    envValues: Record<string, string>;
    deployments: Deployment[];
    canOperate: boolean;
    hasGitToken: boolean;
    gitProviders?: GitProvider[];
    webhook?: { url: string; secret: string };
    database?: DatabaseInfo;
    backups?: Backup[];
    backupPolicy?: BackupPolicy | null;
    destinations?: BackupDestination[];
    composeServices?: string[];
    tasks: ScheduledTask[];
    taskRuns: ScheduledTaskRun[];
    patches?: ServicePatch[];
    volumeBackups?: VolumeBackup[];
    volumeArchives?: Backup[];
}>();

const page = usePage<SharedProps>();
const errors = computed(() => page.props.errors as Record<string, string>);
const base = computed(() => `/services/${props.service.id}`);

const canManage = computed(() => ['owner', 'admin'].includes(page.props.auth.role ?? ''));
const previewable = computed(() => props.service.source_type === 'git' && !props.service.preview_of);
const builds = computed(() => props.service.source_type === 'git' || props.service.source_type === 'drop');
const tabs = computed(() =>
    props.database
        ? ['General', 'Environment', 'Logs', 'Monitoring', 'Backups', 'Advanced']
        : [
              'General',
              'Environment',
              'Domains',
              'Deployments',
              ...(previewable.value ? ['Preview Deployments'] : []),
              'Schedules',
              ...(props.volumeBackups ? ['Volume Backups'] : []),
              'Logs',
              ...(props.patches && builds.value ? ['Patches'] : []),
              'Monitoring',
              'Advanced',
          ],
);
const canOpenTerminal = computed(() => canManage.value && props.service.status === 'running');
const kindIcon = computed(() =>
    props.database ? Database : props.service.source_type === 'compose' ? Layers : AppWindow,
);
const hasSource = computed(
    () => props.service.source_type !== 'image' || props.service.image !== '' || !!props.database,
);
const showsSource = computed(
    () => !props.database && props.service.source_type !== 'compose' && !props.service.preview_of,
);
function setAutoDeploy(on: boolean) {
    settingsForm.auto_deploy = on;
    settingsForm.put(base.value, { preserveScroll: true });
}

const requested = new URLSearchParams(location.search).get('tab');
const tab = ref(requested && tabs.value.includes(requested) ? requested : 'General');
watch(tab, (name) => history.replaceState(history.state, '', `?tab=${name}`));
const deleteVolume = ref(false);

async function deploy() {
    const ok = await confirmAction({
        title: `Deploy ${props.service.name}?`,
        description: 'It is built and started again with the current settings.',
        confirm: 'Deploy',
    });
    if (ok) router.post(`${base.value}/deployments`);
}

// Runtime logs stream from Docker over server-sent events.
const logLines = ref<string[]>([]);
const filter = ref('');
const paused = ref(false);
let logSource: EventSource | null = null;
const visibleLines = computed(() =>
    filter.value
        ? logLines.value.filter((line) => line.toLowerCase().includes(filter.value.toLowerCase()))
        : logLines.value,
);
function openLogs() {
    logLines.value = [];
    logSource = new EventSource(`${base.value}/logs`);
    logSource.addEventListener('update', (event) => {
        if (event.data === '</stream>') return logSource?.close();
        if (paused.value) return;
        logLines.value.push(...event.data.split('\n').filter(Boolean));
        if (logLines.value.length > 5000) logLines.value.splice(0, logLines.value.length - 5000);
    });
}
function downloadLogs() {
    const url = URL.createObjectURL(new Blob([logLines.value.join('\n')], { type: 'text/plain' }));
    const link = Object.assign(document.createElement('a'), { href: url, download: `${props.service.name}.log` });
    link.click();
    URL.revokeObjectURL(url);
}

watch(
    tab,
    (current) => {
        logSource?.close();
        if (current === 'Logs' && props.service.container_name) openLogs();
    },
    { immediate: true },
);
onBeforeUnmount(() => logSource?.close());

const plain = (buildTime: boolean) =>
    (props.service.env_vars ?? [])
        .filter((v) => !v.is_secret && v.is_build_time === buildTime)
        .map((v) => `${v.key}=${props.envValues[v.id] ?? ''}`)
        .join('\n');
const envForm = useForm({ env: plain(false), build_args: plain(true) });
const secrets = computed(() => (props.service.env_vars ?? []).filter((v) => v.is_secret));
const envExample = 'NODE_ENV=production\nPORT=3000';
function saveEnv() {
    envForm.put(`${base.value}/env`, {
        preserveScroll: true,
        onSuccess: () => envForm.defaults({ env: plain(false), build_args: plain(true) }),
    });
}

const imageForm = useForm({ image: props.service.image });
const imageChoices = computed(() => {
    const images = props.database?.images ?? [];
    return images.includes(props.service.image) ? images : [props.service.image, ...images];
});
function saveImage() {
    imageForm.transform((d) => ({ ...d, source_type: 'image' })).put(`${base.value}/source`, { preserveScroll: true });
}
const latestDeployment = computed(() => props.deployments[0]);
const saveSettings = () => settingsForm.put(base.value, { preserveScroll: true });
const latestSuccess = computed(() => props.deployments.find((d) => d.status === 'success'));

const settingsForm = useForm({
    compose_file: props.service.compose_file ?? '',
    dockerfile_path: props.service.dockerfile_path,
    healthcheck_path: props.service.healthcheck_path ?? '',
    pre_deploy_command: props.service.pre_deploy_command ?? '',
    post_deploy_command: props.service.post_deploy_command ?? '',
    auto_deploy: props.service.auto_deploy,
    previews_enabled: props.service.previews_enabled,
    replicas: props.service.replicas,
    internal_port: props.service.internal_port ?? '',
    start_command: props.service.start_command ?? '',
    cpu_limit: props.service.cpu_limit ?? '',
    memory_limit_mb: props.service.memory_limit_mb ?? '',
    restart_policy: props.service.restart_policy,
});
</script>

<template>
    <Head :title="service.name" />
    <Panel :title="service.name" :description="service.description ?? undefined" :icon="kindIcon" wide>
        <template #title>
            <span class="min-w-0 truncate">{{ service.name }}</span>
            <StatusBadge :status="service.status" />
        </template>
        <template #meta>
            <p class="truncate font-mono text-sm text-muted-foreground">
                {{ hostname(service.app_name || service.name) }}
            </p>
        </template>
        <template #actions>
            <Badge>{{ service.server?.name ?? 'This server' }}</Badge>
            <EditDetails
                v-if="canOperate"
                :url="`${base}/details`"
                title="Edit service"
                :name="service.name"
                :description="service.description"
                :hint="`Other services keep reaching it at ${hostname(service.app_name || service.name)}.`"
            />
            <ConfirmDelete
                v-if="canOperate"
                :name="service.name"
                :url="deleteVolume ? `${base}?delete_volume=1` : base"
                label="Delete service"
                variant="ghost"
            >
                <Label v-if="service.volume_name" class="font-normal">
                    <Checkbox v-model="deleteVolume" />
                    Also delete the data volume (all data is lost for good)
                </Label>
            </ConfirmDelete>
        </template>
        <Alert v-if="!hasSource">
            <TriangleAlert />
            <AlertDescription>Choose a source in the Provider card below, then deploy.</AlertDescription>
        </Alert>
        <Alert v-else-if="service.needs_redeploy" class="border-amber-500/40 text-amber-700 dark:text-amber-300">
            <TriangleAlert />
            <AlertDescription class="text-inherit">Configuration changed. Redeploy to apply it.</AlertDescription>
        </Alert>
        <p v-for="key in ['deployment', 'service']" :key="key" v-show="errors[key]" class="error">{{ errors[key] }}</p>

        <Tabs v-model="tab">
            <TabsList class="h-auto max-w-full flex-wrap justify-start">
                <TabsTrigger v-for="name in tabs" :key="name" :value="name">{{ name }}</TabsTrigger>
            </TabsList>
        </Tabs>

        <section v-if="tab === 'General'" class="grid gap-4">
            <Card>
                <CardHeader><CardTitle class="text-xl">Deploy Settings</CardTitle></CardHeader>
                <CardContent class="flex flex-wrap items-center gap-2">
                    <template v-if="canOperate">
                        <Button :disabled="!hasSource" @click="deploy"><Rocket /> Deploy</Button>
                        <template v-if="service.container_name">
                            <Button
                                variant="outline"
                                @click="
                                    confirmThen(
                                        {
                                            title: `Reload ${service.name}?`,
                                            description: 'The container restarts without rebuilding.',
                                            confirm: 'Reload',
                                        },
                                        () => router.post(`${base}/restarts`),
                                    )
                                "
                                ><RotateCw /> Reload</Button
                            >
                            <Button
                                v-if="service.status !== 'running'"
                                variant="outline"
                                @click="
                                    confirmThen({ title: `Start ${service.name}?`, confirm: 'Start' }, () =>
                                        router.post(`${base}/running`),
                                    )
                                "
                            >
                                <Play /> Start
                            </Button>
                            <Button
                                v-else
                                variant="outline"
                                class="text-destructive"
                                @click="
                                    confirmThen(
                                        {
                                            title: `Stop ${service.name}?`,
                                            description: 'It is unreachable until you start it again.',
                                            confirm: 'Stop',
                                            destructive: true,
                                        },
                                        () => router.delete(`${base}/running`),
                                    )
                                "
                            >
                                <Square /> Stop
                            </Button>
                        </template>
                    </template>
                    <Dialog v-if="canOpenTerminal">
                        <DialogTrigger as-child>
                            <Button variant="outline"><SquareTerminal /> Open Terminal</Button>
                        </DialogTrigger>
                        <DialogContent class="sm:max-w-5xl">
                            <DialogHeader>
                                <DialogTitle>Terminal</DialogTitle>
                                <DialogDescription>A shell inside the running container.</DialogDescription>
                            </DialogHeader>
                            <WebTerminal :service-id="service.id" :compose-services="composeServices" />
                        </DialogContent>
                    </Dialog>
                    <Label
                        v-if="canOperate && service.source_type === 'git'"
                        class="h-9 rounded-md border px-3 font-normal"
                    >
                        <Checkbox :model-value="service.auto_deploy" @update:model-value="setAutoDeploy(!!$event)" />
                        Autodeploy
                    </Label>
                </CardContent>
            </Card>

            <ServiceSource
                v-if="showsSource"
                :service="service"
                :providers="gitProviders ?? []"
                :can-operate="canOperate"
                :can-manage="canManage"
                :image-only="!!database"
            />

            <Card v-if="builds">
                <CardHeader>
                    <CardTitle class="text-xl">Build Type</CardTitle>
                    <CardDescription>Builds use the Dockerfile in your code.</CardDescription>
                </CardHeader>
                <CardContent>
                    <form class="grid gap-4" @submit.prevent="saveSettings">
                        <fieldset :disabled="!canOperate" class="grid gap-2 md:max-w-md">
                            <Label for="dockerfile">Docker File</Label>
                            <Input
                                id="dockerfile"
                                v-model="settingsForm.dockerfile_path"
                                class="font-mono"
                                placeholder="Dockerfile"
                            />
                            <p class="text-xs text-muted-foreground">Path inside the build path chosen in Provider.</p>
                            <p v-if="settingsForm.errors.dockerfile_path" class="error">
                                {{ settingsForm.errors.dockerfile_path }}
                            </p>
                        </fieldset>
                        <div v-if="canOperate" class="flex justify-end">
                            <Button type="submit" :disabled="settingsForm.processing">Save</Button>
                        </div>
                    </form>
                </CardContent>
            </Card>

            <Card v-if="service.source_type === 'compose'">
                <CardHeader>
                    <CardTitle class="text-xl">Compose File</CardTitle>
                    <CardDescription>Saved changes apply on the next deploy.</CardDescription>
                </CardHeader>
                <CardContent>
                    <form class="grid gap-4" @submit.prevent="saveSettings">
                        <Textarea
                            id="compose-file"
                            v-model="settingsForm.compose_file"
                            :readonly="!canOperate"
                            spellcheck="false"
                            class="h-96 font-mono text-xs"
                            aria-label="docker-compose.yml"
                            required
                        />
                        <p v-if="settingsForm.errors.compose_file" class="error">
                            {{ settingsForm.errors.compose_file }}
                        </p>
                        <div v-if="canOperate" class="flex justify-end">
                            <Button type="submit" :disabled="settingsForm.processing">Save</Button>
                        </div>
                    </form>
                </CardContent>
            </Card>

            <Card v-if="database">
                <CardHeader>
                    <CardTitle class="text-xl">Internal Credentials</CardTitle>
                    <CardDescription
                        >Reachable from services of this environment, not from the internet.</CardDescription
                    >
                </CardHeader>
                <CardContent class="grid gap-4 md:grid-cols-2">
                    <div v-if="database.user !== undefined && database.user !== ''" class="grid gap-2">
                        <Label>User</Label>
                        <Input :model-value="database.user" readonly class="font-mono" />
                    </div>
                    <div v-if="database.name" class="grid gap-2">
                        <Label>Database Name</Label>
                        <Input :model-value="database.name" readonly class="font-mono" />
                    </div>
                    <div v-if="database.password !== undefined" class="grid gap-2">
                        <Label>Password</Label>
                        <SecretInput :model-value="database.password" readonly />
                    </div>
                    <div class="grid gap-2">
                        <Label>Internal Port (Container)</Label>
                        <Input :model-value="String(database.port)" readonly class="font-mono" />
                    </div>
                    <div class="grid gap-2">
                        <Label>Internal Host</Label>
                        <Input :model-value="hostname(service.app_name || service.name)" readonly class="font-mono" />
                    </div>
                    <div v-if="database.url" class="grid gap-2 md:col-span-2">
                        <Label>Internal Connection URL</Label>
                        <SecretInput :model-value="database.url" readonly />
                    </div>
                </CardContent>
            </Card>
        </section>

        <Card v-if="tab === 'Environment'">
            <CardHeader>
                <CardTitle class="text-xl">Environment Settings</CardTitle>
                <CardDescription>You can add environment variables to your resource.</CardDescription>
            </CardHeader>
            <CardContent>
                <form class="grid gap-6" @submit.prevent="saveEnv">
                    <div class="grid gap-2">
                        <Label for="env">Environment</Label>
                        <Textarea
                            id="env"
                            v-model="envForm.env"
                            :readonly="!canOperate"
                            spellcheck="false"
                            class="h-64 font-mono text-sm"
                            :placeholder="envExample"
                        />
                        <p v-if="envForm.errors.env" class="error">{{ envForm.errors.env }}</p>
                    </div>
                    <div v-if="builds" class="grid gap-2">
                        <Label for="build-args">Build-time Arguments</Label>
                        <p class="text-sm text-muted-foreground">Arguments are available only at build-time.</p>
                        <Textarea
                            id="build-args"
                            v-model="envForm.build_args"
                            :readonly="!canOperate"
                            spellcheck="false"
                            class="h-32 font-mono text-sm"
                            placeholder="NPM_TOKEN=..."
                        />
                        <p v-if="envForm.errors.build_args" class="error">{{ envForm.errors.build_args }}</p>
                    </div>
                    <div v-if="secrets.length" class="grid gap-2">
                        <Label>Secrets (hidden)</Label>
                        <div class="flex flex-wrap gap-2">
                            <Badge v-for="v in secrets" :key="v.id" variant="secondary" class="gap-1 font-mono">
                                {{ v.key }}<span v-if="v.is_build_time" class="font-sans">(build)</span>
                                <button
                                    v-if="canOperate"
                                    type="button"
                                    :aria-label="`Delete ${v.key}`"
                                    class="rounded-sm hover:text-destructive"
                                    @click="
                                        confirmThen(
                                            { title: `Delete ${v.key}?`, confirm: 'Delete', destructive: true },
                                            () => router.delete(`/env-vars/${v.id}`, { preserveScroll: true }),
                                        )
                                    "
                                >
                                    <X class="size-3" />
                                </button>
                            </Badge>
                        </div>
                        <p class="text-xs text-muted-foreground">
                            Write a line with the same key above to replace one.
                        </p>
                    </div>
                    <div v-if="canOperate" class="flex justify-end gap-2">
                        <Button type="button" variant="outline" :disabled="!envForm.isDirty" @click="envForm.reset()"
                            >Cancel</Button
                        >
                        <Button type="submit" :disabled="envForm.processing">Save</Button>
                    </div>
                </form>
            </CardContent>
        </Card>

        <ServiceDomains
            v-if="tab === 'Domains'"
            :service="service"
            :compose-services="composeServices"
            :can-operate="canOperate"
        />

        <Card v-if="tab === 'Deployments'">
            <CardHeader>
                <CardTitle class="text-xl">Deployments</CardTitle>
                <CardDescription
                    >See the last 10 deployments for this {{ database ? 'database' : 'application' }}</CardDescription
                >
            </CardHeader>
            <CardContent class="grid gap-4">
                <div v-if="webhook && service.source_type === 'git'" class="grid gap-2 text-sm">
                    <span>
                        <template v-if="service.git_hook_id">
                            Added to the repository automatically; pushes to {{ service.git_branch }} deploy this
                            service.
                        </template>
                        <template v-else>
                            If you want to re-deploy this application use this URL in the config of your git provider,
                            with the secret below.
                        </template>
                    </span>
                    <code class="rounded-md bg-muted px-3 py-2 font-mono text-xs break-all">{{ webhook.url }}</code>
                    <code
                        v-if="!service.git_hook_id"
                        class="rounded-md bg-muted px-3 py-2 font-mono text-xs break-all"
                        >{{ webhook.secret }}</code
                    >
                </div>
                <EmptyState v-if="deployments.length === 0" :icon="Rocket" text="No deployments found" />
                <PanelItem v-for="d in deployments" :key="d.id">
                    <div class="flex items-center gap-2">
                        <StatusBadge :status="d.status" />
                        <span class="truncate text-sm font-medium">{{
                            d.commit_message || d.image || d.trigger_type
                        }}</span>
                    </div>
                    <p class="mt-1 text-xs text-muted-foreground">
                        <span v-if="d.commit_sha" class="font-mono">{{ d.commit_sha.slice(0, 7) }} · </span>
                        {{ d.trigger_type }} · {{ new Date(d.created_at).toLocaleString() }}
                    </p>
                    <template #actions>
                        <Button
                            v-if="canOperate && d.status === 'success' && d !== latestSuccess"
                            variant="outline"
                            size="sm"
                            @click="
                                confirmThen(
                                    {
                                        title: 'Roll back to this deployment?',
                                        description: 'Its image is deployed again in place of the current one.',
                                        confirm: 'Roll back',
                                    },
                                    () => router.post(`/deployments/${d.id}/rollback`),
                                )
                            "
                        >
                            Rollback
                        </Button>
                        <Button size="sm" as-child><Link :href="`/deployments/${d.id}`">View</Link></Button>
                    </template>
                </PanelItem>
            </CardContent>
        </Card>

        <Card v-if="tab === 'Preview Deployments'">
            <CardHeader>
                <CardTitle class="text-xl">Preview Deployments</CardTitle>
                <CardDescription>
                    Each pull request from a branch of this repository gets its own copy, removed when the PR closes.
                    Forks are skipped.
                </CardDescription>
            </CardHeader>
            <CardContent>
                <Label class="font-normal">
                    <Checkbox
                        :model-value="settingsForm.previews_enabled"
                        :disabled="!canOperate"
                        @update:model-value="(on) => ((settingsForm.previews_enabled = !!on), saveSettings())"
                    />
                    Enable preview deployments
                </Label>
            </CardContent>
        </Card>

        <ScheduledTasks
            v-if="tab === 'Schedules'"
            :service-id="service.id"
            :tasks="tasks"
            :runs="taskRuns"
            :can-operate="canOperate"
            :compose-services="composeServices"
        />

        <VolumeBackups
            v-if="tab === 'Volume Backups' && volumeBackups"
            :service="service"
            :volume-backups="volumeBackups"
            :archives="volumeArchives ?? []"
            :destinations="destinations ?? []"
            :can-operate="canOperate"
        />

        <ServicePatches
            v-if="tab === 'Patches' && patches"
            :service-id="service.id"
            :patches="patches"
            :can-operate="canOperate"
        />

        <DatabaseBackups
            v-if="tab === 'Backups' && database"
            :service="service"
            :database="database"
            :backups="backups ?? []"
            :policy="backupPolicy ?? null"
            :destinations="destinations ?? []"
            :can-operate="canOperate"
        />

        <Card v-if="tab === 'Logs'">
            <CardHeader>
                <CardTitle class="text-xl">Logs</CardTitle>
                <CardDescription>Watch the logs of the application in real time</CardDescription>
            </CardHeader>
            <CardContent>
                <EmptyState
                    v-if="!service.container_name"
                    :icon="SquareTerminal"
                    text="Deploy the service to see its logs."
                />
                <template v-else>
                    <div class="flex flex-wrap gap-2">
                        <Input
                            v-model="filter"
                            class="max-w-xs"
                            placeholder="Filter logs..."
                            aria-label="Filter logs"
                        />
                        <Button variant="outline" @click="paused = !paused">
                            <component :is="paused ? Play : Pause" /> {{ paused ? 'Resume' : 'Pause' }}
                        </Button>
                        <Button variant="outline" @click="downloadLogs"><Download /> Download</Button>
                    </div>
                    <pre
                        class="mt-3 h-[60vh] overflow-auto rounded-lg border bg-zinc-950 p-4 font-mono text-xs whitespace-pre-wrap text-zinc-100"
                        aria-live="off"
                        >{{ visibleLines.join('\n') || 'Waiting for logs…' }}</pre>
                </template>
            </CardContent>
        </Card>

        <Card v-if="tab === 'Monitoring'">
            <CardHeader>
                <CardTitle class="text-xl">Monitoring</CardTitle>
                <CardDescription>Watch the usage of your resources in the current app</CardDescription>
            </CardHeader>
            <CardContent><MetricsPanel :url="`${base}/metrics`" /></CardContent>
        </Card>

        <section v-if="tab === 'Advanced'" class="grid gap-4">
            <Card v-if="database">
                <CardHeader>
                    <CardTitle class="text-xl">Advanced Settings</CardTitle>
                    <CardDescription>The Docker image, and with it the version, this database runs.</CardDescription>
                </CardHeader>
                <CardContent>
                    <form class="grid gap-4" @submit.prevent="saveImage">
                        <fieldset :disabled="!canOperate" class="grid gap-2 md:max-w-md">
                            <Label>Docker Image</Label>
                            <Select v-model="imageForm.image">
                                <SelectTrigger class="w-full font-mono"><SelectValue /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem
                                        v-for="image in imageChoices"
                                        :key="image"
                                        :value="image"
                                        class="font-mono"
                                        >{{ image }}</SelectItem
                                    >
                                </SelectContent>
                            </Select>
                            <p v-if="imageForm.errors.image" class="error">{{ imageForm.errors.image }}</p>
                        </fieldset>
                        <Alert
                            v-if="imageForm.image !== service.image"
                            class="border-amber-500/40 text-amber-700 dark:text-amber-300"
                        >
                            <TriangleAlert />
                            <AlertDescription class="text-inherit">
                                Changing the major version of a database with data can leave it unable to start. Back it
                                up first; the new image is used on the next deploy.
                            </AlertDescription>
                        </Alert>
                        <div v-if="canOperate" class="flex justify-end">
                            <Button type="submit" :disabled="imageForm.processing || imageForm.image === service.image"
                                >Save</Button
                            >
                        </div>
                    </form>
                </CardContent>
            </Card>
            <form class="contents" @submit.prevent="saveSettings">
                <Card v-if="!database">
                    <CardHeader>
                        <CardTitle class="text-xl">Run Command</CardTitle>
                        <CardDescription>Override the command the container starts with.</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <fieldset :disabled="!canOperate" class="grid gap-4">
                            <div class="grid gap-2">
                                <Label for="command">Command</Label>
                                <Input
                                    id="command"
                                    v-model="settingsForm.start_command"
                                    class="font-mono"
                                    placeholder="Image default"
                                />
                                <p v-if="settingsForm.errors.start_command" class="error">
                                    {{ settingsForm.errors.start_command }}
                                </p>
                            </div>
                            <div v-if="canOperate" class="flex justify-end">
                                <Button type="submit" :disabled="settingsForm.processing">Save</Button>
                            </div>
                        </fieldset>
                    </CardContent>
                </Card>

                <Card v-if="!database && service.source_type !== 'compose'">
                    <CardHeader>
                        <CardTitle class="text-xl">Cluster Settings</CardTitle>
                        <CardDescription>Add replicas to share the traffic; each runs the same image.</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <fieldset :disabled="!canOperate" class="grid gap-4">
                            <div class="grid gap-2 md:max-w-xs">
                                <Label for="replicas">Replicas</Label>
                                <Input
                                    id="replicas"
                                    v-model.number="settingsForm.replicas"
                                    type="number"
                                    min="1"
                                    max="10"
                                />
                                <p v-if="settingsForm.errors.replicas" class="error">
                                    {{ settingsForm.errors.replicas }}
                                </p>
                            </div>
                            <div v-if="canOperate" class="flex justify-end">
                                <Button type="submit" :disabled="settingsForm.processing">Save</Button>
                            </div>
                        </fieldset>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle class="text-xl">Resources</CardTitle>
                        <CardDescription>Limit the memory and CPU the containers may use.</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <fieldset :disabled="!canOperate" class="grid gap-4 md:grid-cols-2">
                            <div class="grid gap-2">
                                <Label for="memory">Memory Limit (MB)</Label>
                                <Input
                                    id="memory"
                                    v-model="settingsForm.memory_limit_mb"
                                    type="number"
                                    placeholder="No limit"
                                />
                                <p v-if="settingsForm.errors.memory_limit_mb" class="error">
                                    {{ settingsForm.errors.memory_limit_mb }}
                                </p>
                            </div>
                            <div class="grid gap-2">
                                <Label for="cpu">CPU Limit (cores)</Label>
                                <Input
                                    id="cpu"
                                    v-model="settingsForm.cpu_limit"
                                    type="number"
                                    step="0.1"
                                    placeholder="No limit"
                                />
                                <p v-if="settingsForm.errors.cpu_limit" class="error">
                                    {{ settingsForm.errors.cpu_limit }}
                                </p>
                            </div>
                            <div class="grid gap-2">
                                <Label>Restart Policy</Label>
                                <Select v-model="settingsForm.restart_policy">
                                    <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem
                                            v-for="p in ['unless-stopped', 'always', 'on-failure', 'no']"
                                            :key="p"
                                            :value="p"
                                            >{{ p }}</SelectItem
                                        >
                                    </SelectContent>
                                </Select>
                            </div>
                            <div v-if="canOperate" class="flex items-end justify-end">
                                <Button type="submit" :disabled="settingsForm.processing">Save</Button>
                            </div>
                        </fieldset>
                    </CardContent>
                </Card>

                <Card v-if="!database">
                    <CardHeader>
                        <CardTitle class="text-xl">Health & Hooks</CardTitle>
                        <CardDescription
                            >The container port, a health check before traffic switches, and commands around each
                            deploy.</CardDescription
                        >
                    </CardHeader>
                    <CardContent>
                        <fieldset :disabled="!canOperate" class="grid gap-4 md:grid-cols-2">
                            <div class="grid gap-2">
                                <Label for="port">Container Port</Label>
                                <Input id="port" v-model="settingsForm.internal_port" type="number" />
                                <p v-if="settingsForm.errors.internal_port" class="error">
                                    {{ settingsForm.errors.internal_port }}
                                </p>
                            </div>
                            <div class="grid gap-2">
                                <Label for="health">Health Check Path</Label>
                                <Input
                                    id="health"
                                    v-model="settingsForm.healthcheck_path"
                                    class="font-mono"
                                    placeholder="/health"
                                />
                                <p v-if="settingsForm.errors.healthcheck_path" class="error">
                                    {{ settingsForm.errors.healthcheck_path }}
                                </p>
                            </div>
                            <div class="grid gap-2">
                                <Label for="pre">Pre-deploy Command (in a new container)</Label>
                                <Input
                                    id="pre"
                                    v-model="settingsForm.pre_deploy_command"
                                    class="font-mono"
                                    placeholder="php artisan migrate --force"
                                />
                                <p v-if="settingsForm.errors.pre_deploy_command" class="error">
                                    {{ settingsForm.errors.pre_deploy_command }}
                                </p>
                            </div>
                            <div class="grid gap-2">
                                <Label for="post">Post-deploy Command (in the new container)</Label>
                                <Input id="post" v-model="settingsForm.post_deploy_command" class="font-mono" />
                                <p v-if="settingsForm.errors.post_deploy_command" class="error">
                                    {{ settingsForm.errors.post_deploy_command }}
                                </p>
                            </div>
                            <div v-if="canOperate" class="flex justify-end md:col-span-2">
                                <Button type="submit" :disabled="settingsForm.processing">Save</Button>
                            </div>
                        </fieldset>
                    </CardContent>
                </Card>
            </form>
            <ServiceGuards v-if="!database" :service="service" :can-operate="canOperate" />
        </section>
    </Panel>
</template>
