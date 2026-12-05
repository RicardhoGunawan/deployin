<script setup lang="ts">
import { ClipboardList } from '@lucide/vue';
import { Head, router } from '@inertiajs/vue3';
import { ref } from 'vue';
import EmptyState from '@/components/EmptyState.vue';
import Panel from '@/components/Panel.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import AppLayout from '@/layouts/AppLayout.vue';
import type { AuditLog } from '@/types';

defineOptions({ layout: AppLayout });
const props = defineProps<{ logs: AuditLog[]; filters: { action: string; page: number }; hasMore: boolean }>();

const action = ref(props.filters.action);
function go(page: number) {
    router.get(
        '/audit-logs',
        { action: action.value || undefined, page: page > 1 ? page : undefined },
        { preserveState: true },
    );
}
</script>

<template>
    <Head title="Audit Logs" />
    <Panel title="Audit Logs" description="Who did what in this team, newest first." :icon="ClipboardList" wide>
        <template #actions>
            <form class="flex gap-2" @submit.prevent="go(1)">
                <Input
                    v-model="action"
                    placeholder="Action, e.g. service."
                    class="w-56"
                    aria-label="Filter by action"
                />
                <Button variant="outline">Filter</Button>
            </form>
        </template>
        <EmptyState v-if="logs.length === 0" :icon="ClipboardList" text="No audit entries." />
        <Table v-else>
            <TableHeader>
                <TableRow>
                    <TableHead>When</TableHead>
                    <TableHead>User</TableHead>
                    <TableHead>Action</TableHead>
                    <TableHead>Subject</TableHead>
                    <TableHead>IP</TableHead>
                </TableRow>
            </TableHeader>
            <TableBody>
                <TableRow v-for="log in logs" :key="log.id">
                    <TableCell class="whitespace-nowrap text-muted-foreground">{{
                        new Date(log.created_at).toLocaleString()
                    }}</TableCell>
                    <TableCell>{{ log.user?.name ?? 'System' }}</TableCell>
                    <TableCell><Badge variant="outline" class="font-mono">{{ log.action }}</Badge></TableCell>
                    <TableCell class="max-w-64 truncate font-mono text-xs" :title="JSON.stringify(log.metadata)">
                        {{ log.subject_type }} {{ log.subject_id }}
                    </TableCell>
                    <TableCell class="font-mono text-xs text-muted-foreground">{{ log.ip }}</TableCell>
                </TableRow>
            </TableBody>
        </Table>
        <div class="flex justify-end gap-2">
            <Button variant="outline" size="sm" :disabled="filters.page <= 1" @click="go(filters.page - 1)"
                >Previous</Button
            >
            <Button variant="outline" size="sm" :disabled="!hasMore" @click="go(filters.page + 1)">Next</Button>
        </div>
    </Panel>
</template>
