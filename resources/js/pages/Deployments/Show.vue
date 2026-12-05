<script setup lang="ts">
import { Head, Link, router, usePage } from '@inertiajs/vue3';
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
import { Rocket, Undo2 } from '@lucide/vue';
import Panel from '@/components/Panel.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import { Button } from '@/components/ui/button';
import AppLayout from '@/layouts/AppLayout.vue';
import { activeStatuses, type Deployment, type SharedProps } from '@/types';
import { confirmThen } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
const props = defineProps<{ deployment: Deployment }>();

const log = ref('');
const status = ref(props.deployment.status);
const output = ref<HTMLElement | null>(null);
let source: EventSource | null = null;

const page = usePage<SharedProps>();
const canOperate = computed(() => page.props.auth.role !== 'viewer');
const errors = computed(() => page.props.errors as Record<string, string>);
const active = computed(() => activeStatuses.includes(status.value));

onMounted(() => {
    source = new EventSource(`/deployments/${props.deployment.id}/log`);
    source.addEventListener('update', (event) => {
        if (event.data === '</stream>') {
            source?.close();
            return;
        }
        log.value += event.data;
        void nextTick(() => output.value?.scrollTo({ top: output.value.scrollHeight }));
    });
    source.addEventListener('status', (event) => {
        const previous = status.value;
        status.value = event.data;
        if (previous !== status.value && !active.value) router.reload();
    });
});
onBeforeUnmount(() => source?.close());
</script>

<template>
    <Head title="Deployment" />
    <Panel title="Deployment" :icon="Rocket" wide>
        <template #meta>
            <div class="flex flex-wrap items-center gap-2 pt-1 text-sm text-muted-foreground">
                <StatusBadge :status="status" />
                <Link v-if="deployment.service" :href="`/services/${deployment.service.id}`" class="hover:underline">
                    {{ deployment.service.environment?.project?.name }} / {{ deployment.service.name }}
                </Link>
            </div>
        </template>
        <template v-if="canOperate" #actions>
            <Button
                v-if="active"
                variant="destructive"
                @click="
                    confirmThen(
                        { title: 'Cancel this deployment?', confirm: 'Cancel deployment', destructive: true },
                        () => router.post(`/deployments/${deployment.id}/cancellation`),
                    )
                "
            >
                Cancel
            </Button>
            <Button
                v-if="status === 'success'"
                variant="outline"
                @click="
                    confirmThen(
                        {
                            title: 'Roll back to this deployment?',
                            description: 'Its image is deployed again in place of the current one.',
                            confirm: 'Roll back',
                        },
                        () => router.post(`/deployments/${deployment.id}/rollback`),
                    )
                "
            >
                <Undo2 /> Roll back to this
            </Button>
        </template>
        <p v-if="errors.deployment" class="error">{{ errors.deployment }}</p>
        <dl class="mt-4 grid gap-2 text-sm md:grid-cols-3">
            <div>
                <dt class="text-muted-foreground">Image</dt>
                <dd class="font-mono">{{ deployment.image }}</dd>
            </div>
            <div>
                <dt class="text-muted-foreground">Trigger</dt>
                <dd>{{ deployment.trigger_type }}</dd>
            </div>
            <div v-if="deployment.commit_sha" class="md:col-span-3">
                <dt class="text-muted-foreground">Commit</dt>
                <dd>
                    <span class="font-mono">{{ deployment.commit_sha.slice(0, 7) }}</span>
                    {{ deployment.commit_message }}
                </dd>
            </div>
            <div>
                <dt class="text-muted-foreground">Created</dt>
                <dd>{{ new Date(deployment.created_at).toLocaleString() }}</dd>
            </div>
        </dl>
        <pre
            ref="output"
            class="mt-6 h-[60vh] overflow-auto rounded-lg bg-zinc-950 p-4 font-mono text-xs whitespace-pre-wrap text-zinc-100"
            aria-live="polite"
            >{{ log || 'Waiting for output…' }}</pre>
    </Panel>
</template>
