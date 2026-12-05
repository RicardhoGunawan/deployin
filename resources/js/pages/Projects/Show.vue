<script setup lang="ts">
import {
    AppWindow,
    Box,
    Check,
    ChevronDown,
    ChevronsUpDown,
    Copy,
    Database,
    FolderInput,
    Layers,
    LayoutTemplate,
    Plus,
    Rocket,
    Search,
    Server,
    Trash2,
} from '@lucide/vue';
import { Head, Link, router, useForm, usePage } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import ConfirmDelete from '@/components/ConfirmDelete.vue';
import EditDetails from '@/components/EditDetails.vue';
import CreateServiceDialog, { type ServiceKind } from '@/components/CreateServiceDialog.vue';
import Panel from '@/components/Panel.vue';
import EnvironmentVariables from '@/components/EnvironmentVariables.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import { Button } from '@/components/ui/button';
import { Card, CardFooter, CardHeader, CardTitle } from '@/components/ui/card';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import AppLayout from '@/layouts/AppLayout.vue';
import type { DatabaseEngineOption, Project, Service, SharedProps } from '@/types';
import { confirmAction, confirmThen } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
const props = defineProps<{
    project: Project;
    servers: { id: string; name: string; status: string }[];
    templates: { slug: string; name: string; description: string }[];
    sharedValues: Record<number, string>;
    engines: DatabaseEngineOption[];
}>();

const page = usePage<SharedProps>();
const canOperate = computed(() => page.props.auth.role !== 'viewer');
const errors = computed(() => page.props.errors as Record<string, string>);

const environments = computed(() => props.project.environments ?? []);
const selectedId = ref(new URLSearchParams(location.search).get('environment') ?? environments.value[0]?.id ?? '');
const environment = computed(() => environments.value.find((e) => e.id === selectedId.value) ?? environments.value[0]);
function select(id: string | number) {
    selectedId.value = String(id);
    history.replaceState(history.state, '', `?environment=${id}`);
}

const creating = ref<ServiceKind | null>(null);

// One small dialog names both a new environment and a clone.
const naming = ref<'add' | 'clone' | null>(null);
const nameForm = useForm({ name: '' });
function submitName() {
    const url =
        naming.value === 'add'
            ? `/projects/${props.project.id}/environments`
            : `/environments/${environment.value!.id}/clones`;
    nameForm.post(url, { onSuccess: () => ((naming.value = null), nameForm.reset()) });
}

async function deployAll() {
    if (await confirmAction({ title: `Deploy every service of ${environment.value!.name}?`, confirm: 'Deploy all' })) {
        router.post(`/environments/${environment.value!.id}/deployments`);
    }
}

const filter = ref('');
const services = computed(() => {
    const q = filter.value.trim().toLowerCase();
    return (environment.value?.services ?? []).filter((s) => s.name.toLowerCase().includes(q));
});

function kindIcon(service: Service) {
    if (service.database_engine) return Database;
    if (service.source_type === 'compose') return Layers;
    return service.source_type === 'image' ? Box : AppWindow;
}
</script>

<template>
    <Head :title="project.name" />
    <Panel
        :title="project.name"
        :description="project.description || 'No description provided'"
        :icon="FolderInput"
        wide
    >
        <template #title>
            <span class="max-w-[250px] truncate text-base font-medium">{{ project.name }}</span>
            <DropdownMenu v-if="environment">
                <DropdownMenuTrigger as-child>
                    <Button variant="outline" size="sm" class="font-normal">
                        {{ environment.name }} <ChevronsUpDown class="text-muted-foreground" />
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start" class="w-56">
                    <DropdownMenuLabel class="text-xs font-normal text-muted-foreground"
                        >Environments</DropdownMenuLabel
                    >
                    <DropdownMenuItem v-for="e in environments" :key="e.id" @select="select(e.id)">
                        {{ e.name }}
                        <Check v-if="e.id === environment.id" class="ml-auto" />
                    </DropdownMenuItem>
                    <template v-if="canOperate">
                        <DropdownMenuSeparator />
                        <DropdownMenuItem @select="naming = 'add'"><Plus /> New environment</DropdownMenuItem>
                        <DropdownMenuItem @select="naming = 'clone'"
                            ><Copy /> Duplicate {{ environment.name }}</DropdownMenuItem
                        >
                        <DropdownMenuItem
                            v-if="environment.services?.length === 0 && environments.length > 1"
                            variant="destructive"
                            @select="
                                confirmThen(
                                    {
                                        title: `Delete the environment ${environment.name}?`,
                                        confirm: 'Delete',
                                        destructive: true,
                                    },
                                    () => router.delete(`/environments/${environment.id}`),
                                )
                            "
                        >
                            <Trash2 /> Delete {{ environment.name }}
                        </DropdownMenuItem>
                    </template>
                </DropdownMenuContent>
            </DropdownMenu>
            <EnvironmentVariables
                v-if="environment"
                :key="environment.id"
                :environment-id="environment.id"
                :variables="environment.shared_env_vars ?? []"
                :values="sharedValues"
                :can-operate="canOperate"
            />
        </template>
        <template v-if="canOperate" #actions>
            <DropdownMenu>
                <DropdownMenuTrigger as-child>
                    <Button><Plus /> Create Service <ChevronDown /></Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" class="w-48">
                    <DropdownMenuLabel class="text-xs font-normal text-muted-foreground">Actions</DropdownMenuLabel>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem @select="creating = 'application'"><AppWindow /> Application</DropdownMenuItem>
                    <DropdownMenuItem @select="creating = 'database'"><Database /> Database</DropdownMenuItem>
                    <DropdownMenuItem @select="creating = 'compose'"><Layers /> Compose</DropdownMenuItem>
                    <DropdownMenuItem @select="creating = 'template'"><LayoutTemplate /> Template</DropdownMenuItem>
                </DropdownMenuContent>
            </DropdownMenu>
            <EditDetails
                :url="`/projects/${project.id}`"
                title="Edit project"
                :name="project.name"
                :description="project.description"
            />
            <ConfirmDelete
                :name="project.name"
                :url="`/projects/${project.id}`"
                label="Delete project"
                variant="ghost"
            />
        </template>
        <p v-if="errors.project" class="error">{{ errors.project }}</p>
        <p v-if="errors.environment" class="error">{{ errors.environment }}</p>

        <template v-if="environment">
            <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
                <div class="relative lg:w-80">
                    <Search class="absolute top-2.5 left-2.5 size-4 text-muted-foreground" />
                    <Input
                        v-model="filter"
                        class="pl-8"
                        placeholder="Filter services..."
                        aria-label="Filter services"
                    />
                </div>
                <Button v-if="canOperate && environment.services?.length" variant="outline" @click="deployAll">
                    <Rocket /> Deploy all
                </Button>
            </div>

            <div
                v-if="environment.services?.length === 0"
                class="flex min-h-[50vh] flex-col items-center justify-center gap-2 text-center"
            >
                <FolderInput class="size-8 text-muted-foreground" />
                <span class="font-medium text-muted-foreground">No services added yet. Click on Create Service.</span>
            </div>
            <div
                v-else-if="services.length === 0"
                class="flex min-h-[50vh] flex-col items-center justify-center gap-2 text-center"
            >
                <Search class="size-8 text-muted-foreground" />
                <span class="font-medium text-muted-foreground">No services found with the current filter</span>
            </div>

            <div class="grid grid-cols-1 gap-5 pb-6 lg:grid-cols-2 xl:grid-cols-3">
                <Link
                    v-for="service in services"
                    :key="service.id"
                    :href="`/services/${service.id}`"
                    class="block h-full"
                >
                    <Card class="relative h-full gap-4 bg-transparent transition-colors hover:bg-border">
                        <CardHeader>
                            <CardTitle class="flex items-start justify-between gap-2">
                                <div class="flex min-w-0 flex-col gap-2">
                                    <span class="text-base leading-none font-medium break-words">{{
                                        service.name
                                    }}</span>
                                    <span
                                        v-if="service.description"
                                        class="line-clamp-3 text-sm font-medium text-muted-foreground"
                                        >{{ service.description }}</span
                                    >
                                </div>
                                <component :is="kindIcon(service)" class="size-6 shrink-0 text-muted-foreground" />
                            </CardTitle>
                        </CardHeader>
                        <CardFooter
                            class="mt-auto flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground"
                        >
                            <div class="space-y-1">
                                <div v-if="service.server" class="flex items-center gap-1.5">
                                    <Server class="size-3" /> <span class="truncate">{{ service.server.name }}</span>
                                </div>
                                <span>Created {{ new Date(service.created_at).toLocaleDateString() }}</span>
                            </div>
                            <div class="flex items-center gap-2">
                                <span v-if="service.pr_number">PR #{{ service.pr_number }}</span>
                                <span v-else-if="service.needs_redeploy" class="text-amber-600 dark:text-amber-400"
                                    >Needs redeploy</span
                                >
                                <StatusBadge :status="service.status" />
                            </div>
                        </CardFooter>
                    </Card>
                </Link>
            </div>

            <CreateServiceDialog
                :kind="creating"
                :environment-id="environment.id"
                :servers="servers"
                :templates="templates"
                :engines="engines"
                @close="creating = null"
            />
        </template>
    </Panel>

    <Dialog :open="naming !== null" @update:open="(open) => !open && (naming = null)">
        <DialogContent>
            <form class="grid gap-4" @submit.prevent="submitName">
                <DialogHeader>
                    <DialogTitle>{{
                        naming === 'add' ? 'New environment' : `Duplicate ${environment?.name}`
                    }}</DialogTitle>
                </DialogHeader>
                <div class="grid gap-2">
                    <Label for="env-name">Name</Label>
                    <Input id="env-name" v-model="nameForm.name" placeholder="staging" required autofocus />
                    <p v-if="nameForm.errors.name" class="error">{{ nameForm.errors.name }}</p>
                </div>
                <DialogFooter>
                    <Button type="submit" :disabled="nameForm.processing">{{
                        naming === 'add' ? 'Create' : 'Duplicate'
                    }}</Button>
                </DialogFooter>
            </form>
        </DialogContent>
    </Dialog>
</template>
