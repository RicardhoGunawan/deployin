<script setup lang="ts">
import { ArrowRight, Rocket } from '@lucide/vue';
import { Head, Link, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import EmptyState from '@/components/EmptyState.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import { Button } from '@/components/ui/button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import AppLayout from '@/layouts/AppLayout.vue';
import type { Deployment, ServiceStatus, SharedProps } from '@/types';

defineOptions({ layout: AppLayout });

const props = defineProps<{
    projects: number;
    statuses: { status: ServiceStatus; total: number }[];
    deployments: Deployment[];
}>();

const page = usePage<SharedProps>();
const firstName = computed(() => page.props.auth.user?.name.split(/\s+/)[0]);
const count = (status: ServiceStatus) => props.statuses.find((s) => s.status === status)?.total ?? 0;
const services = computed(() => props.statuses.reduce((sum, s) => sum + s.total, 0));
const breakdown = computed(() => [
    { label: 'running', count: count('running'), dot: 'bg-emerald-500' },
    { label: 'failed', count: count('failed'), dot: 'bg-red-500' },
    { label: 'stopped', count: count('stopped'), dot: 'bg-amber-500' },
    { label: 'not deployed', count: count('created'), dot: 'bg-muted-foreground/40' },
]);
</script>

<template>
    <Head title="Home" />
    <div class="w-full rounded-xl bg-sidebar p-1.5 sm:p-2.5">
        <div class="flex min-h-[80vh] flex-col gap-6 rounded-xl border bg-background p-6 shadow-md">
            <div class="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
                <h1 class="text-3xl font-semibold tracking-tight">
                    {{ firstName ? `Welcome back, ${firstName}` : 'Welcome back' }}
                </h1>
                <Button variant="secondary" class="w-fit" as-child>
                    <Link href="/projects">Go to projects <ArrowRight /></Link>
                </Button>
            </div>

            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
                <Link
                    href="/projects"
                    class="flex min-h-[140px] flex-col justify-between rounded-xl border p-5 transition-colors hover:bg-accent/50"
                >
                    <span class="text-xs tracking-wider text-muted-foreground uppercase">Projects</span>
                    <span class="text-4xl font-semibold tabular-nums">{{ projects }}</span>
                </Link>
                <Link
                    href="/overview"
                    class="flex min-h-[140px] flex-col justify-between rounded-xl border p-5 transition-colors hover:bg-accent/50"
                >
                    <span class="text-xs tracking-wider text-muted-foreground uppercase">Services</span>
                    <span class="text-4xl font-semibold tabular-nums">{{ services }}</span>
                </Link>
                <div class="flex min-h-[140px] flex-col justify-between rounded-xl border p-5">
                    <span class="text-xs tracking-wider text-muted-foreground uppercase">Running</span>
                    <span class="text-4xl font-semibold tabular-nums">{{ count('running') }}</span>
                </div>
                <div class="flex min-h-[140px] flex-col gap-3 rounded-xl border p-5">
                    <span class="text-xs tracking-wider text-muted-foreground uppercase">Status</span>
                    <ul class="flex flex-col gap-1.5">
                        <li v-for="item in breakdown" :key="item.label" class="flex items-center gap-2.5 text-sm">
                            <span class="size-2 shrink-0 rounded-full" :class="item.dot" aria-hidden="true" />
                            <span class="w-8 font-semibold tabular-nums">{{ item.count }}</span>
                            <span class="text-muted-foreground">{{ item.label }}</span>
                        </li>
                    </ul>
                </div>
            </div>

            <div class="rounded-xl border">
                <div class="flex items-center justify-between border-b px-5 py-3">
                    <h2 class="text-sm font-semibold">Recent deployments</h2>
                </div>
                <EmptyState v-if="deployments.length === 0" :icon="Rocket" text="No deployments yet.">
                    <Button variant="outline" as-child><Link href="/projects">Create a project</Link></Button>
                </EmptyState>
                <Table v-else>
                    <TableHeader>
                        <TableRow>
                            <TableHead class="pl-5">Service</TableHead>
                            <TableHead>Image</TableHead>
                            <TableHead>Status</TableHead>
                            <TableHead class="pr-5 text-right">When</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        <TableRow v-for="deployment in deployments" :key="deployment.id">
                            <TableCell class="pl-5 font-medium">
                                <Link :href="`/deployments/${deployment.id}`" class="hover:underline">{{
                                    deployment.service?.name
                                }}</Link>
                            </TableCell>
                            <TableCell class="max-w-64 truncate font-mono text-xs text-muted-foreground">{{
                                deployment.image || '—'
                            }}</TableCell>
                            <TableCell><StatusBadge :status="deployment.status" /></TableCell>
                            <TableCell class="pr-5 text-right text-muted-foreground">{{
                                new Date(deployment.created_at).toLocaleString()
                            }}</TableCell>
                        </TableRow>
                    </TableBody>
                </Table>
            </div>
        </div>
    </div>
</template>
