<script setup lang="ts">
import { useForm } from '@inertiajs/vue3';
import { RefreshCw } from '@lucide/vue';
import { computed, watch } from 'vue';
import SecretInput from '@/components/SecretInput.vue';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import type { DatabaseEngineOption } from '@/types';

export type ServiceKind = 'application' | 'database' | 'compose' | 'template';

const props = defineProps<{
    kind: ServiceKind | null;
    environmentId: string;
    servers: { id: string; name: string; status: string }[];
    templates: { slug: string; name: string; description: string }[];
    engines: DatabaseEngineOption[];
}>();
const emit = defineEmits<{ close: [] }>();

const LOCAL = 'local';
// URL-safe, so the password works as it is inside the connection URL; the server checks the same set.
function generatePassword() {
    const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789';
    return Array.from(crypto.getRandomValues(new Uint32Array(24)), (n) => chars[n % chars.length]).join('');
}
const titles: Record<ServiceKind, [string, string]> = {
    application: ['Create application', 'Name it now; pick its source on the next page.'],
    database: ['Create database', 'A database with generated credentials and its own volume.'],
    compose: ['Create Docker Compose', 'Several containers described by one compose file.'],
    template: ['Deploy a template', 'A ready-made app with generated secrets.'],
};

const form = useForm({
    name: '',
    description: '',
    source_type: '',
    compose_file: '',
    engine: 'postgres',
    image: '',
    database_name: 'app',
    database_user: 'app',
    database_password: '',
    template: '',
    server_id: LOCAL,
});

watch(
    () => props.kind,
    (kind) => {
        form.reset();
        form.clearErrors();
        if (kind === 'compose') form.source_type = 'compose';
        if (kind === 'database') {
            form.image = engine.value?.images[0] ?? '';
            form.database_password = generatePassword();
        }
    },
);
const engine = computed(() => props.engines.find((e) => e.key === form.engine));
function chooseEngine(key: string) {
    form.engine = key;
    form.image = engine.value?.images[0] ?? '';
}

const open = computed({
    get: () => props.kind !== null,
    set: (value) => !value && emit('close'),
});
const errors = computed(() => form.errors as Record<string, string | undefined>);

function submit() {
    const path = { application: 'services', compose: 'services', database: 'databases', template: 'templates' }[
        props.kind!
    ];
    form.transform((d) => ({
        ...d,
        server_id: d.server_id === LOCAL ? null : d.server_id,
        description: d.description || null,
        source_type: d.source_type || null,
    })).post(`/environments/${props.environmentId}/${path}`, { onSuccess: () => emit('close') });
}
</script>

<template>
    <Dialog v-model:open="open">
        <DialogContent v-if="kind" class="sm:max-w-xl">
            <form class="grid gap-4" @submit.prevent="submit">
                <DialogHeader>
                    <DialogTitle>{{ titles[kind][0] }}</DialogTitle>
                    <DialogDescription>{{ titles[kind][1] }}</DialogDescription>
                </DialogHeader>

                <div v-if="kind === 'template'" class="grid gap-2">
                    <Label>Template</Label>
                    <div class="grid gap-2 sm:grid-cols-2">
                        <button
                            v-for="t in templates"
                            :key="t.slug"
                            type="button"
                            class="rounded-lg border p-3 text-left text-sm transition-colors hover:bg-accent"
                            :class="{ 'border-primary ring-2 ring-primary/30': form.template === t.slug }"
                            @click="((form.template = t.slug), form.name || (form.name = t.slug))"
                        >
                            <span class="font-medium">{{ t.name }}</span>
                            <span class="mt-0.5 block text-xs text-muted-foreground">{{ t.description }}</span>
                        </button>
                    </div>
                    <p v-if="errors.template" class="error">{{ errors.template }}</p>
                </div>

                <div class="grid gap-2">
                    <Label for="svc-name">Name</Label>
                    <Input id="svc-name" v-model="form.name" required placeholder="api" />
                    <p class="text-xs text-muted-foreground">
                        Other services of this environment reach it by this name.
                    </p>
                    <p v-if="errors.name" class="error">{{ errors.name }}</p>
                </div>

                <div v-if="kind === 'application' || kind === 'database'" class="grid gap-2">
                    <Label for="svc-description">Description (optional)</Label>
                    <Textarea id="svc-description" v-model="form.description" rows="3" />
                    <p v-if="errors.description" class="error">{{ errors.description }}</p>
                    <p v-if="kind === 'application'" class="text-xs text-muted-foreground">
                        You choose the source (GitHub, a Docker image, or an uploaded zip) on the service page next.
                    </p>
                </div>

                <div v-if="kind === 'compose'" class="grid gap-2">
                    <Label for="svc-compose">docker-compose.yml</Label>
                    <Textarea
                        id="svc-compose"
                        v-model="form.compose_file"
                        rows="12"
                        class="font-mono text-xs"
                        required
                    />
                    <p class="text-xs text-muted-foreground">
                        Images and named volumes only. Host mounts, privileged mode and host networking are refused.
                    </p>
                    <p v-if="errors.compose_file" class="error">{{ errors.compose_file }}</p>
                </div>

                <template v-if="kind === 'database'">
                    <div class="grid gap-2">
                        <Label>Engine</Label>
                        <div class="grid grid-cols-2 gap-2 sm:grid-cols-5">
                            <button
                                v-for="e in engines"
                                :key="e.key"
                                type="button"
                                class="rounded-lg border p-3 text-sm transition-colors hover:bg-accent"
                                :class="{ 'border-primary ring-2 ring-primary/30': form.engine === e.key }"
                                @click="chooseEngine(e.key)"
                            >
                                {{ e.name }}
                            </button>
                        </div>
                    </div>
                    <div class="grid gap-4 sm:grid-cols-2">
                        <div v-if="engine?.database" class="grid gap-2">
                            <Label for="db-name">Database Name</Label>
                            <Input id="db-name" v-model="form.database_name" class="font-mono" required />
                            <p v-if="errors.database_name" class="error">{{ errors.database_name }}</p>
                        </div>
                        <div v-if="engine?.user" class="grid gap-2">
                            <Label for="db-user">Database User</Label>
                            <Input id="db-user" v-model="form.database_user" class="font-mono" required />
                            <p v-if="errors.database_user" class="error">{{ errors.database_user }}</p>
                        </div>
                    </div>
                    <div class="grid gap-2">
                        <Label for="db-password">Database Password</Label>
                        <SecretInput id="db-password" v-model="form.database_password">
                            <Button
                                type="button"
                                variant="outline"
                                size="icon"
                                aria-label="Generate a new password"
                                title="Generate a new password"
                                @click="form.database_password = generatePassword()"
                            >
                                <RefreshCw />
                            </Button>
                        </SecretInput>
                        <p class="text-xs text-muted-foreground">
                            Generated for you. Letters, digits and . _ ~ - only.
                        </p>
                        <p v-if="errors.database_password" class="error">{{ errors.database_password }}</p>
                    </div>
                    <div class="grid gap-2">
                        <Label>Docker Image</Label>
                        <Select v-model="form.image">
                            <SelectTrigger class="w-full font-mono"><SelectValue /></SelectTrigger>
                            <SelectContent>
                                <SelectItem
                                    v-for="(image, i) in engine?.images"
                                    :key="image"
                                    :value="image"
                                    class="font-mono"
                                >
                                    {{ image
                                    }}<span v-if="i === 0" class="font-sans text-muted-foreground"> (default)</span>
                                </SelectItem>
                            </SelectContent>
                        </Select>
                        <p v-if="errors.image" class="error">{{ errors.image }}</p>
                    </div>
                </template>

                <div v-if="servers.length" class="grid gap-2">
                    <Label>Server</Label>
                    <Select v-model="form.server_id">
                        <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                        <SelectContent>
                            <SelectItem :value="LOCAL">This server</SelectItem>
                            <SelectItem v-for="s in servers" :key="s.id" :value="s.id"
                                >{{ s.name }} ({{ s.status }})</SelectItem
                            >
                        </SelectContent>
                    </Select>
                    <p v-if="errors.server_id" class="error">{{ errors.server_id }}</p>
                </div>

                <DialogFooter>
                    <Button type="button" variant="outline" @click="emit('close')">Cancel</Button>
                    <Button type="submit" :disabled="form.processing">{{
                        kind === 'template' ? 'Deploy' : 'Create'
                    }}</Button>
                </DialogFooter>
            </form>
        </DialogContent>
    </Dialog>
</template>
