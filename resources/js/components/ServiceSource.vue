<script setup lang="ts">
import { Upload } from '@lucide/vue';
import { useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import ConnectGitHub from '@/components/ConnectGitHub.vue';
import RepoPicker from '@/components/RepoPicker.vue';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import type { GitProvider, Service } from '@/types';

type Source = 'github' | 'docker' | 'drop';

const props = defineProps<{
    service: Service;
    providers: GitProvider[];
    canOperate: boolean;
    canManage: boolean;
    imageOnly: boolean;
}>();

function initial(): Source {
    if (props.imageOnly || (props.service.source_type === 'image' && props.service.image)) return 'docker';
    return props.service.source_type === 'drop' ? 'drop' : 'github';
}
const source = ref<Source>(initial());
const tabs = computed<[Source, string][]>(() =>
    props.imageOnly
        ? [['docker', 'Docker']]
        : [
              ['github', 'GitHub'],
              ['docker', 'Docker'],
              ['drop', 'Drop'],
          ],
);

const accounts = computed(() =>
    props.providers.filter((p) => p.type === 'github' && (!p.app_slug || p.installation_id)),
);
// A repository saved without a connected account (from before GitHub-only) still shows what it builds.
const legacyRepo = computed(() =>
    props.service.source_type === 'git' && !props.service.git_provider_id ? props.service.git_repo_url : null,
);

const gitForm = useForm({
    git_repo_url: props.service.git_provider_id ? (props.service.git_repo_url ?? '') : '',
    git_branch: props.service.git_branch ?? 'main',
    git_provider_id: props.service.git_provider_id ?? '',
    build_path: props.service.build_path || '.',
});
const imageForm = useForm({ image: props.service.image });
const dropForm = useForm<{ code: File | null; build_path: string }>({
    code: null,
    build_path: props.service.build_path || '.',
});

const keep = { preserveScroll: true };
const url = `/services/${props.service.id}`;
const canSaveRepo = computed(() => !gitForm.processing && gitForm.git_repo_url !== '');
// source_type is added by transform, so its error isn't one of the forms' own fields.
const sourceError = computed(
    () =>
        (gitForm.errors as Record<string, string | undefined>).source_type ??
        (imageForm.errors as Record<string, string | undefined>).source_type,
);

function saveRepo() {
    gitForm
        .transform((d) => ({ ...d, source_type: 'git', git_provider_id: d.git_provider_id || null }))
        .put(`${url}/source`, keep);
}
function saveImage() {
    imageForm.transform((d) => ({ ...d, source_type: 'image' })).put(`${url}/source`, keep);
}
function upload() {
    dropForm.post(`${url}/drops`, { ...keep, forceFormData: true });
}
</script>

<template>
    <Card>
        <CardHeader>
            <CardTitle class="text-xl">Provider</CardTitle>
            <CardDescription>Where this service's code comes from. Changes apply on the next deploy.</CardDescription>
        </CardHeader>
        <CardContent>
            <Tabs v-model="source">
                <TabsList>
                    <TabsTrigger v-for="[value, label] in tabs" :key="value" :value="value">{{ label }}</TabsTrigger>
                </TabsList>
            </Tabs>

            <fieldset :disabled="!canOperate" class="mt-4 grid gap-4">
                <form v-if="source === 'github'" class="grid gap-4" @submit.prevent="saveRepo">
                    <p v-if="legacyRepo" class="text-sm text-muted-foreground">
                        Currently builds <code class="font-mono">{{ legacyRepo }}</code>. Pick it through a connected
                        GitHub account to keep deploying on push.
                    </p>
                    <template v-if="accounts.length">
                        <RepoPicker
                            v-model:provider-id="gitForm.git_provider_id"
                            v-model:repo-url="gitForm.git_repo_url"
                            v-model:branch="gitForm.git_branch"
                            :providers="accounts"
                            :error="gitForm.errors.git_repo_url"
                        />
                        <div class="grid gap-2 md:max-w-sm">
                            <Label for="src-build">Build path</Label>
                            <Input id="src-build" v-model="gitForm.build_path" class="font-mono" placeholder="." />
                            <p v-if="gitForm.errors.build_path" class="error">{{ gitForm.errors.build_path }}</p>
                        </div>
                        <div v-if="canOperate" class="flex justify-end">
                            <Button type="submit" :disabled="!canSaveRepo">Save</Button>
                        </div>
                    </template>
                    <div v-else class="flex flex-col items-start gap-3 rounded-lg border border-dashed p-6">
                        <p class="text-sm text-muted-foreground">No GitHub account is connected to this team yet.</p>
                        <ConnectGitHub v-if="canManage" />
                        <p v-else class="text-xs text-muted-foreground">Ask a team owner or admin to connect it.</p>
                    </div>
                </form>

                <form v-else-if="source === 'docker'" class="grid gap-4" @submit.prevent="saveImage">
                    <div class="grid gap-2">
                        <Label for="src-image">Docker image</Label>
                        <Input id="src-image" v-model="imageForm.image" class="font-mono" placeholder="nginx:alpine" />
                        <p v-if="imageForm.errors.image" class="error">{{ imageForm.errors.image }}</p>
                    </div>
                    <div v-if="canOperate" class="flex justify-end">
                        <Button type="submit" :disabled="imageForm.processing">Save</Button>
                    </div>
                </form>

                <form v-else class="grid gap-4" @submit.prevent="upload">
                    <p class="text-sm text-muted-foreground">
                        Upload a .zip of your code with a Dockerfile (up to 100 MB). It's built and deployed right away;
                        upload again to ship a new version.
                        <span v-if="service.source_type === 'drop'">The current version came from an upload.</span>
                    </p>
                    <div class="grid gap-2">
                        <Label for="src-zip">Code (.zip)</Label>
                        <Input
                            id="src-zip"
                            type="file"
                            accept=".zip,application/zip"
                            @change="dropForm.code = ($event.target as HTMLInputElement).files?.[0] ?? null"
                        />
                        <p v-if="dropForm.errors.code" class="error">{{ dropForm.errors.code }}</p>
                        <p v-if="dropForm.progress" class="text-xs text-muted-foreground">
                            Uploading… {{ dropForm.progress.percentage }}%
                        </p>
                    </div>
                    <div class="grid gap-2 md:max-w-sm">
                        <Label for="drop-build">Build path</Label>
                        <Input id="drop-build" v-model="dropForm.build_path" class="font-mono" placeholder="." />
                        <p v-if="dropForm.errors.build_path" class="error">{{ dropForm.errors.build_path }}</p>
                    </div>
                    <div v-if="canOperate" class="flex justify-end">
                        <Button type="submit" :disabled="dropForm.processing || !dropForm.code">
                            <Upload /> Upload and deploy
                        </Button>
                    </div>
                </form>

                <p v-if="sourceError" class="error">{{ sourceError }}</p>
            </fieldset>
        </CardContent>
    </Card>
</template>
