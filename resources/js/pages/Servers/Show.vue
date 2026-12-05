<script setup lang="ts">
import { Head, Link, router, usePage } from '@inertiajs/vue3';
import { computed, onBeforeUnmount, onMounted } from 'vue';
import MetricsPanel from '@/components/MetricsPanel.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import { Boxes, KeyRound, Plug, Server as ServerIcon, ShieldAlert } from '@lucide/vue';
import EmptyState from '@/components/EmptyState.vue';
import Panel from '@/components/Panel.vue';
import PanelItem from '@/components/PanelItem.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import AppLayout from '@/layouts/AppLayout.vue';
import type { Server, Service, SharedProps } from '@/types';
import { confirmAction, confirmThen } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
const props = defineProps<{ server: Server; services: Service[]; canManage: boolean }>();

const page = usePage<SharedProps>();
const errors = computed(() => page.props.errors as Record<string, string>);
const base = `/servers/${props.server.id}`;

let timer: ReturnType<typeof setInterval> | undefined;
onMounted(() => {
    timer = setInterval(() => {
        if (props.server.status === 'bootstrapping') router.reload({ only: ['server'] });
    }, 5000);
});
onBeforeUnmount(() => clearInterval(timer));

async function remove() {
    if (
        await confirmAction({
            title: `Remove ${props.server.name} from the panel?`,
            description: 'Its containers keep running.',
            confirm: 'Remove',
            destructive: true,
        })
    )
        router.delete(base);
}
</script>

<template>
    <Head :title="server.name" />
    <div class="flex flex-col gap-4">
        <Panel :title="server.name" :icon="ServerIcon">
            <template #meta>
                <p class="font-mono text-sm text-muted-foreground">
                    {{ server.username }}@{{ server.host }}:{{ server.port }}
                </p>
            </template>
            <template #actions>
                <Badge
                    :variant="
                        server.status === 'ready'
                            ? 'default'
                            : server.status === 'unreachable'
                              ? 'destructive'
                              : 'secondary'
                    "
                >
                    {{ server.status }}
                </Badge>
            </template>
            <p v-if="errors.server" class="error">{{ errors.server }}</p>
            <p v-if="server.error" class="text-sm text-destructive">{{ server.error }}</p>
            <template v-if="server.status === 'ready'">
                <p class="text-sm text-muted-foreground">
                    Docker {{ server.docker_version }} · last seen
                    {{ server.last_seen_at ? new Date(server.last_seen_at).toLocaleString() : 'never' }}
                </p>
                <MetricsPanel :url="`${base}/metrics`" disk />
            </template>
            <p v-else class="text-sm text-muted-foreground">Connect the server below to see its metrics.</p>
        </Panel>

        <Panel
            v-if="server.status !== 'ready'"
            title="Setup server"
            description="Three steps to deploy here."
            :icon="Plug"
        >
            <ol class="space-y-4 text-sm">
                <li class="space-y-2">
                    <p>
                        1. Add this public key to <code class="font-mono">~/.ssh/authorized_keys</code> of
                        <strong>{{ server.username }}</strong> on the server:
                    </p>
                    <pre
                        class="overflow-x-auto rounded-md border bg-muted p-3 font-mono text-xs break-all whitespace-pre-wrap"
                        >{{ server.public_key }}</pre>
                </li>
                <li>
                    2. Validate the connection. The server's host key is saved the first time, and later connections
                    must match it.
                </li>
                <li>
                    3. Bootstrap installs Docker (if it's missing) and the Traefik proxy. It needs root or passwordless
                    sudo.
                </li>
            </ol>
            <div v-if="canManage" class="flex flex-wrap gap-2">
                <Button @click="router.post(`${base}/validation`)">Validate connection</Button>
                <Button
                    variant="outline"
                    :disabled="!server.host_key || server.status === 'bootstrapping'"
                    @click="
                        confirmThen(
                            {
                                title: `Bootstrap ${server.name}?`,
                                description: 'Installs Docker and the proxy on the server over SSH.',
                                confirm: 'Bootstrap',
                            },
                            () => router.post(`${base}/bootstrap`),
                        )
                    "
                >
                    {{ server.status === 'bootstrapping' ? 'Bootstrapping…' : 'Bootstrap' }}
                </Button>
            </div>
        </Panel>

        <Panel title="Services" description="Services deployed on this server." :icon="Boxes">
            <EmptyState
                v-if="services.length === 0"
                :icon="Boxes"
                text="None yet. Pick this server when you add a service."
            />
            <PanelItem v-for="s in services" :key="s.id">
                <Link :href="`/services/${s.id}`" class="text-sm font-medium hover:underline">{{ s.name }}</Link>
                <template #actions><StatusBadge :status="s.status" /></template>
            </PanelItem>
        </Panel>

        <Panel v-if="canManage" title="Danger zone" description="Host key and removal." :icon="ShieldAlert">
            <PanelItem v-if="server.host_key">
                <span class="flex items-center gap-2 text-sm font-medium"><KeyRound class="size-4" /> Host key</span>
                <code class="mt-1 block font-mono text-xs break-all text-muted-foreground">{{ server.host_key }}</code>
                <template #actions>
                    <Button
                        variant="outline"
                        size="sm"
                        @click="
                            confirmThen(
                                {
                                    title: 'Reset the host key?',
                                    description: 'The next connection trusts whatever key the server presents.',
                                    confirm: 'Reset',
                                    destructive: true,
                                },
                                () => router.delete(`${base}/host-key`),
                            )
                        "
                        >Reset</Button
                    >
                </template>
            </PanelItem>
            <div class="flex justify-end">
                <Button variant="destructive" @click="remove">Remove server</Button>
            </div>
        </Panel>
    </div>
</template>
