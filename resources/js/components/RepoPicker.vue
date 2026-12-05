<script setup lang="ts">
import { Lock, Search } from '@lucide/vue';
import { computed, ref, watch } from 'vue';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Skeleton } from '@/components/ui/skeleton';
import type { GitProvider, GitRepo } from '@/types';

const props = defineProps<{ providers: GitProvider[]; error?: string }>();
// A GitHub App can't list repositories until it is installed somewhere.
const usable = computed(() => props.providers.filter((p) => !p.app_slug || p.installation_id));
const providerId = defineModel<string>('providerId', { required: true });
const repoURL = defineModel<string>('repoUrl', { required: true });
const branch = defineModel<string>('branch', { required: true });

const search = ref('');
const repos = ref<GitRepo[]>([]);
const branches = ref<string[]>([]);
const selected = ref<GitRepo | null>(null);
const loading = ref(false);
const failure = ref('');

async function getJSON<T>(url: string): Promise<T | null> {
    const response = await fetch(url, { headers: { Accept: 'application/json' } });
    const body = await response.json().catch(() => ({}));
    if (!response.ok) {
        failure.value = body.message ?? 'The provider could not be reached.';
        return null;
    }
    failure.value = '';
    return body.data as T;
}

let timer: ReturnType<typeof setTimeout> | undefined;
async function loadRepos() {
    if (!providerId.value) return;
    loading.value = true;
    const query = new URLSearchParams({ q: search.value });
    repos.value = (await getJSON<GitRepo[]>(`/git-providers/${providerId.value}/repos?${query}`)) ?? [];
    loading.value = false;
    // A saved repository shows as chosen, with its branch kept.
    const saved = !selected.value && repos.value.find((r) => r.clone_url === repoURL.value);
    if (saved) void choose(saved, true);
}
watch(
    providerId,
    (_, before) => {
        if (before !== undefined) {
            selected.value = null;
            repoURL.value = '';
        }
        void loadRepos();
    },
    { immediate: true },
);
watch(search, () => {
    clearTimeout(timer);
    timer = setTimeout(loadRepos, 300);
});

async function choose(repo: GitRepo, keepBranch = false) {
    selected.value = repo;
    repoURL.value = repo.clone_url;
    if (!keepBranch || !branch.value) branch.value = repo.default_branch;
    const query = new URLSearchParams({ repo: repo.full_name });
    branches.value = (await getJSON<string[]>(`/git-providers/${providerId.value}/branches?${query}`)) ?? [
        branch.value,
    ];
}

if (!providerId.value && usable.value.length) providerId.value = usable.value[0].id;
</script>

<template>
    <div class="grid gap-4">
        <div class="grid gap-2">
            <Label>Account</Label>
            <Select v-model="providerId">
                <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                <SelectContent>
                    <SelectItem v-for="p in usable" :key="p.id" :value="p.id">
                        {{ p.name }} ({{ p.type === 'github' ? 'GitHub' : 'GitLab' }} · @{{ p.username }})
                    </SelectItem>
                </SelectContent>
            </Select>
        </div>

        <div class="grid gap-2">
            <Label for="repo-search">Repository</Label>
            <div class="relative">
                <Search class="absolute top-2.5 left-2.5 size-4 text-muted-foreground" />
                <Input id="repo-search" v-model="search" class="pl-8" placeholder="Search repositories…" />
            </div>
            <div class="max-h-56 overflow-y-auto rounded-md border">
                <div v-if="loading" class="space-y-2 p-2">
                    <Skeleton v-for="i in 3" :key="i" class="h-8 w-full" />
                </div>
                <p v-else-if="failure" class="p-3 text-sm text-destructive">{{ failure }}</p>
                <p v-else-if="repos.length === 0" class="p-3 text-sm text-muted-foreground">No repositories found.</p>
                <template v-else>
                    <button
                        v-for="repo in repos"
                        :key="repo.full_name"
                        type="button"
                        class="flex w-full items-center justify-between gap-2 px-3 py-2 text-left text-sm hover:bg-accent"
                        :class="{ 'bg-accent font-medium': selected?.full_name === repo.full_name }"
                        @click="choose(repo)"
                    >
                        <span class="truncate">{{ repo.full_name }}</span>
                        <Lock v-if="repo.private" class="size-3.5 shrink-0 text-muted-foreground" />
                    </button>
                </template>
            </div>
            <p v-if="error" class="error">{{ error }}</p>
        </div>

        <div v-if="selected" class="grid gap-2">
            <Label>Branch</Label>
            <Select v-model="branch">
                <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                <SelectContent>
                    <SelectItem v-for="name in branches" :key="name" :value="name">{{ name }}</SelectItem>
                </SelectContent>
            </Select>
        </div>
    </div>
</template>
