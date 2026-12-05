<script setup lang="ts">
import { ChartBarBig } from '@lucide/vue';
import { Head } from '@inertiajs/vue3';
import MetricsPanel from '@/components/MetricsPanel.vue';
import Panel from '@/components/Panel.vue';
import AppLayout from '@/layouts/AppLayout.vue';

defineOptions({ layout: AppLayout });
</script>

<template>
    <Head title="Monitoring" />
    <Panel title="Monitoring" description="CPU, memory, disk and network of this server." :icon="ChartBarBig" wide>
        <MetricsPanel url="/servers/local/metrics" disk />
    </Panel>
</template>
