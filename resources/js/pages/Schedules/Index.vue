<script setup lang="ts">
import { Clock } from '@lucide/vue';
import { Head, Link } from '@inertiajs/vue3';
import EmptyState from '@/components/EmptyState.vue';
import Panel from '@/components/Panel.vue';
import PanelItem from '@/components/PanelItem.vue';
import { Badge } from '@/components/ui/badge';
import AppLayout from '@/layouts/AppLayout.vue';
import type { ScheduledTask } from '@/types';

defineOptions({ layout: AppLayout });
defineProps<{ tasks: ScheduledTask[] }>();
</script>

<template>
    <Head title="Schedules" />
    <Panel title="Schedules" description="Cron jobs running inside your services." :icon="Clock">
        <EmptyState
            v-if="tasks.length === 0"
            :icon="Clock"
            text="No scheduled tasks. Add one from a service's Schedules tab."
        />
        <PanelItem v-for="task in tasks" :key="task.id">
            <div class="flex flex-wrap items-center gap-2">
                <span class="text-sm font-medium">{{ task.name }}</span>
                <Badge variant="outline" class="font-mono">{{ task.cron }}</Badge>
                <Badge v-if="!task.enabled" variant="secondary">Paused</Badge>
            </div>
            <p class="mt-1 truncate font-mono text-xs text-muted-foreground">{{ task.command }}</p>
            <p class="mt-1 text-xs text-muted-foreground">
                <Link :href="`/services/${task.service?.id}?tab=Schedules`" class="hover:underline">
                    {{ task.service?.environment?.project?.name }} / {{ task.service?.name }}
                </Link>
                · last run {{ task.last_run_at ? new Date(task.last_run_at).toLocaleString() : 'never' }}
            </p>
        </PanelItem>
    </Panel>
</template>
