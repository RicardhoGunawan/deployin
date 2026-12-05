<script setup lang="ts">
import { Folder, FolderInput, Plus, Search } from '@lucide/vue';
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import Panel from '@/components/Panel.vue';
import { Button } from '@/components/ui/button';
import { Card, CardFooter, CardHeader, CardTitle } from '@/components/ui/card';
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
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import AppLayout from '@/layouts/AppLayout.vue';
import type { Project, SharedProps } from '@/types';

defineOptions({ layout: AppLayout });
const props = defineProps<{ projects: Project[] }>();

const canOperate = computed(() => usePage<SharedProps>().props.auth.role !== 'viewer');
const open = ref(false);
const form = useForm({ name: '', description: '' });

function create() {
    form.post('/projects', { onSuccess: () => (open.value = false) });
}
function serviceCount(project: Project) {
    return (project.environments ?? []).reduce((total, e) => total + (e.services?.length ?? 0), 0);
}

const filter = ref('');
const sort = ref('name-asc');
const sorts: Record<string, [string, (a: Project, b: Project) => number]> = {
    'name-asc': ['Name (A-Z)', (a, b) => a.name.localeCompare(b.name)],
    'name-desc': ['Name (Z-A)', (a, b) => b.name.localeCompare(a.name)],
    'createdAt-desc': ['Newest first', (a, b) => b.created_at.localeCompare(a.created_at)],
    'createdAt-asc': ['Oldest first', (a, b) => a.created_at.localeCompare(b.created_at)],
    'services-desc': ['Most services', (a, b) => serviceCount(b) - serviceCount(a)],
    'services-asc': ['Least services', (a, b) => serviceCount(a) - serviceCount(b)],
};
const shown = computed(() => {
    const q = filter.value.trim().toLowerCase();
    return props.projects
        .filter((p) => p.name.toLowerCase().includes(q) || (p.description ?? '').toLowerCase().includes(q))
        .sort(sorts[sort.value][1]);
});
</script>

<template>
    <Head title="Projects" />
    <Panel
        title="Projects"
        description="Create and manage your projects, their environments and services."
        :icon="Folder"
        wide
    >
        <template #actions>
            <Dialog v-if="canOperate" v-model:open="open">
                <DialogTrigger as-child>
                    <Button><Plus /> Create Project</Button>
                </DialogTrigger>
                <DialogContent>
                    <form class="grid gap-4" @submit.prevent="create">
                        <DialogHeader>
                            <DialogTitle>Create project</DialogTitle>
                            <DialogDescription>A project starts with a production environment.</DialogDescription>
                        </DialogHeader>
                        <div class="grid gap-2">
                            <Label for="project-name">Name</Label>
                            <Input id="project-name" v-model="form.name" required autofocus />
                            <p v-if="form.errors.name" class="error">{{ form.errors.name }}</p>
                        </div>
                        <div class="grid gap-2">
                            <Label for="project-description">Description</Label>
                            <Textarea id="project-description" v-model="form.description" rows="3" />
                        </div>
                        <DialogFooter>
                            <Button type="submit" :disabled="form.processing">Create</Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </template>

        <div class="flex flex-col gap-3 sm:flex-row sm:items-center">
            <div class="relative sm:w-80">
                <Search class="absolute top-2.5 left-2.5 size-4 text-muted-foreground" />
                <Input v-model="filter" class="pl-8" placeholder="Filter projects..." aria-label="Filter projects" />
            </div>
            <Select v-model="sort">
                <SelectTrigger class="sm:w-56" aria-label="Sort projects"><SelectValue /></SelectTrigger>
                <SelectContent>
                    <SelectItem v-for="(entry, value) in sorts" :key="value" :value="value">{{ entry[0] }}</SelectItem>
                </SelectContent>
            </Select>
        </div>

        <div
            v-if="projects.length === 0"
            class="flex min-h-[50vh] flex-col items-center justify-center gap-2 text-center"
        >
            <FolderInput class="size-8 text-muted-foreground" />
            <span class="font-medium text-muted-foreground">No projects added yet. Click on Create Project.</span>
        </div>
        <div
            v-else-if="shown.length === 0"
            class="flex min-h-[50vh] flex-col items-center justify-center gap-2 text-center"
        >
            <Search class="size-8 text-muted-foreground" />
            <span class="font-medium text-muted-foreground">No projects found</span>
        </div>

        <div class="grid grid-cols-1 gap-5 lg:grid-cols-2 xl:grid-cols-3">
            <Link v-for="project in shown" :key="project.id" :href="`/projects/${project.id}`" class="block h-full">
                <Card class="h-full gap-4 bg-transparent transition-colors hover:bg-border">
                    <CardHeader>
                        <CardTitle class="flex items-start justify-between gap-2">
                            <span class="flex min-w-0 flex-col gap-1.5">
                                <span class="text-base leading-none font-medium">{{ project.name }}</span>
                                <span class="line-clamp-2 text-sm font-medium text-muted-foreground">{{
                                    project.description || 'No description'
                                }}</span>
                            </span>
                            <Folder class="size-5 shrink-0 text-muted-foreground" />
                        </CardTitle>
                    </CardHeader>
                    <CardFooter class="mt-auto justify-between text-xs text-muted-foreground">
                        <span>Created {{ new Date(project.created_at).toLocaleDateString() }}</span>
                        <span
                            >{{ serviceCount(project) }}
                            {{ serviceCount(project) === 1 ? 'service' : 'services' }}</span
                        >
                    </CardFooter>
                </Card>
            </Link>
        </div>
    </Panel>
</template>
