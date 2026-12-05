<script setup lang="ts">
import { Trash2 } from '@lucide/vue';
import { router, useForm } from '@inertiajs/vue3';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import type { Service } from '@/types';
import { confirmAction } from '@/lib/confirm';

const props = defineProps<{ service: Service; canOperate: boolean }>();
const base = `/services/${props.service.id}`;
const keep = { preserveScroll: true };

const redirect = useForm({ regex: '', replacement: '', permanent: false });
const login = useForm({ username: '', password: '' });
const volume = useForm({ name: '', mount_path: '' });

async function remove(url: string) {
    if (
        await confirmAction({
            title: 'Remove this setting?',
            description: 'It applies after the next deploy.',
            confirm: 'Remove',
            destructive: true,
        })
    )
        router.delete(url, keep);
}
</script>

<template>
    <Card v-if="service.source_type !== 'compose'">
        <CardHeader>
            <CardTitle class="text-xl">Volumes</CardTitle>
            <CardDescription>
                Named Docker volumes that keep data across deploys. Removing one only unmounts it; the data is deleted
                when you delete the service and confirm deleting its volumes.
            </CardDescription>
        </CardHeader>
        <CardContent class="space-y-3">
            <div v-for="v in service.volumes" :key="v.id" class="flex items-center gap-3 rounded-lg border p-3 text-sm">
                <span class="font-medium">{{ v.name }}</span>
                <code class="min-w-0 flex-1 truncate font-mono text-muted-foreground">{{ v.mount_path }}</code>
                <Button
                    v-if="canOperate"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Unmount volume"
                    @click="remove(`/volumes/${v.id}`)"
                >
                    <Trash2 />
                </Button>
            </div>
            <form
                v-if="canOperate"
                class="grid items-end gap-3 md:grid-cols-[1fr_1fr_auto]"
                @submit.prevent="volume.post(`${base}/volumes`, { ...keep, onSuccess: () => volume.reset() })"
            >
                <div class="grid gap-2">
                    <Label for="volume-name">Name</Label>
                    <Input id="volume-name" v-model="volume.name" placeholder="uploads" />
                    <p v-if="volume.errors.name" class="error">{{ volume.errors.name }}</p>
                </div>
                <div class="grid gap-2">
                    <Label for="volume-path">Mount path</Label>
                    <Input id="volume-path" v-model="volume.mount_path" class="font-mono" placeholder="/app/storage" />
                    <p v-if="volume.errors.mount_path" class="error">{{ volume.errors.mount_path }}</p>
                </div>
                <Button type="submit" variant="outline" :disabled="volume.processing">Add</Button>
            </form>
        </CardContent>
    </Card>

    <Card>
        <CardHeader>
            <CardTitle class="text-xl">Redirects</CardTitle>
            <CardDescription>
                Regex redirects on every domain of this service, e.g.
                <code class="font-mono">^https://old.example.com/(.*)</code> →
                <code class="font-mono">https://new.example.com/${1}</code>. Applies after the next deploy.
            </CardDescription>
        </CardHeader>
        <CardContent class="space-y-3">
            <div
                v-for="r in service.redirects"
                :key="r.id"
                class="flex items-center gap-3 rounded-lg border p-3 text-sm"
            >
                <code class="min-w-0 flex-1 truncate font-mono">{{ r.regex }} → {{ r.replacement }}</code>
                <span class="text-xs text-muted-foreground">{{ r.permanent ? '301' : '302' }}</span>
                <Button
                    v-if="canOperate"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Remove redirect"
                    @click="remove(`/redirects/${r.id}`)"
                >
                    <Trash2 />
                </Button>
            </div>
            <form
                v-if="canOperate"
                class="grid items-end gap-3 md:grid-cols-[1fr_1fr_auto_auto]"
                @submit.prevent="redirect.post(`${base}/redirects`, { ...keep, onSuccess: () => redirect.reset() })"
            >
                <div class="grid gap-2">
                    <Label for="redirect-regex">Regex</Label>
                    <Input id="redirect-regex" v-model="redirect.regex" class="font-mono" />
                    <p v-if="redirect.errors.regex" class="error">{{ redirect.errors.regex }}</p>
                </div>
                <div class="grid gap-2">
                    <Label for="redirect-replacement">Replacement</Label>
                    <Input id="redirect-replacement" v-model="redirect.replacement" class="font-mono" />
                    <p v-if="redirect.errors.replacement" class="error">{{ redirect.errors.replacement }}</p>
                </div>
                <Label class="h-9 font-normal"><Checkbox v-model="redirect.permanent" /> Permanent</Label>
                <Button type="submit" variant="outline" :disabled="redirect.processing">Add</Button>
            </form>
        </CardContent>
    </Card>

    <Card>
        <CardHeader>
            <CardTitle class="text-xl">Security</CardTitle>
            <CardDescription>Ask for a username and password before any request reaches this service.</CardDescription>
        </CardHeader>
        <CardContent class="space-y-3">
            <div
                v-for="a in service.basic_auths"
                :key="a.id"
                class="flex items-center gap-3 rounded-lg border p-3 text-sm"
            >
                <span class="flex-1 font-medium">{{ a.username }}</span>
                <Button
                    v-if="canOperate"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Remove user"
                    @click="remove(`/basic-auths/${a.id}`)"
                >
                    <Trash2 />
                </Button>
            </div>
            <form
                v-if="canOperate"
                class="grid items-end gap-3 md:grid-cols-[1fr_1fr_auto]"
                @submit.prevent="login.post(`${base}/basic-auths`, { ...keep, onSuccess: () => login.reset() })"
            >
                <div class="grid gap-2">
                    <Label for="auth-username">Username</Label>
                    <Input id="auth-username" v-model="login.username" autocomplete="off" />
                    <p v-if="login.errors.username" class="error">{{ login.errors.username }}</p>
                </div>
                <div class="grid gap-2">
                    <Label for="auth-password">Password</Label>
                    <Input id="auth-password" v-model="login.password" type="password" autocomplete="new-password" />
                    <p v-if="login.errors.password" class="error">{{ login.errors.password }}</p>
                </div>
                <Button type="submit" variant="outline" :disabled="login.processing">Add</Button>
            </form>
        </CardContent>
    </Card>
</template>
