<script setup lang="ts">
import { AppWindow, Box, Database, Layers, LayoutGrid } from '@lucide/vue';
import { Head, Link } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import EmptyState from '@/components/EmptyState.vue';
import Panel from '@/components/Panel.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import { Input } from '@/components/ui/input';
import AppLayout from '@/layouts/AppLayout.vue';
import type { Service } from '@/types';

defineOptions({ layout: AppLayout });
const props = defineProps<{ services: Service[] }>();

const search = ref('');
const shown = computed(() => {
    const q = search.value.toLowerCase();
    return props.services.filter((s) =>
        [s.name, s.environment?.name, s.environment?.project?.name].some((v) => v?.toLowerCase().includes(q)),
    );
});
function icon(service: Service) {
    if (service.database_engine) return Database;
    if (service.source_type === 'compose') return Layers;
    return service.source_type === 'git' ? AppWindow : Box;
}
</script>

<template>
    <Head title="Overview" />
    <Panel title="Overview" description="Every service of your team, across projects." :icon="LayoutGrid" wide>
        <template #actions>
            <Input v-model="search" placeholder="Filter services…" class="w-56" aria-label="Filter services" />
        </template>
        <EmptyState v-if="shown.length === 0" :icon="LayoutGrid" text="No services found." />
        <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            <Link
                v-for="service in shown"
                :key="service.id"
                :href="`/services/${service.id}`"
                class="rounded-lg border transition-colors hover:bg-accent/50"
            >
                <div class="flex h-full flex-col gap-2 p-4">
                    <div class="flex items-center justify-between gap-2">
                        <span class="flex min-w-0 items-center gap-2 font-medium">
                            <component :is="icon(service)" class="size-4 shrink-0 text-muted-foreground" />
                            <span class="truncate">{{ service.name }}</span>
                        </span>
                        <StatusBadge :status="service.status" />
                    </div>
                    <p class="text-xs text-muted-foreground">
                        {{ service.environment?.project?.name }} · {{ service.environment?.name }}
                        <template v-if="service.server"> · {{ service.server.name }}</template>
                    </p>
                    <p v-if="service.domains?.length" class="truncate font-mono text-xs">
                        {{ service.domains[0].host }}
                    </p>
                </div>
            </Link>
        </div>
    </Panel>
</template>
