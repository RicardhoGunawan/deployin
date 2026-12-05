<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import LineChart from '@/components/LineChart.vue';
import { formatBytes, type MetricSample } from '@/types';

const props = defineProps<{ url: string; disk?: boolean }>();

const ranges = ['1h', '24h', '7d', '30d'] as const;
const range = ref<(typeof ranges)[number]>('1h');
const samples = ref<MetricSample[]>([]);
let timer: ReturnType<typeof setInterval> | undefined;

async function load() {
    const response = await fetch(`${props.url}?range=${range.value}`, { headers: { Accept: 'application/json' } });
    if (response.ok) samples.value = (await response.json()).samples;
}

watch(
    range,
    () => {
        void load();
        clearInterval(timer);
        timer = setInterval(load, 30000);
    },
    { immediate: true },
);
onBeforeUnmount(() => clearInterval(timer));

const bytes = formatBytes;
const percent = (v: number) => `${v.toFixed(1)}%`;
const series = (pick: (s: MetricSample) => number | null) =>
    samples.value.map((s) => ({ t: Date.parse(s.ts), v: pick(s) }));

const charts = computed(() => {
    const list = [
        { label: 'CPU', points: series((s) => s.cpu_pct), format: percent },
        {
            label: 'Memory',
            points: series((s) => (s.mem_bytes !== null && s.mem_limit ? (100 * s.mem_bytes) / s.mem_limit : null)),
            format: percent,
            max: 100,
        },
    ];
    if (props.disk) {
        list.push({
            label: 'Disk',
            points: series((s) => (s.disk_used !== null && s.disk_total ? (100 * s.disk_used) / s.disk_total : null)),
            format: percent,
            max: 100,
        });
    } else {
        list.push(
            { label: 'Network in (total)', points: series((s) => s.net_rx), format: bytes },
            { label: 'Network out (total)', points: series((s) => s.net_tx), format: bytes },
        );
    }
    return list;
});
</script>

<template>
    <div>
        <div class="flex gap-1" role="group" aria-label="Time range">
            <button
                v-for="name in ranges"
                :key="name"
                type="button"
                class="rounded px-2 py-1 text-sm"
                :class="range === name ? 'bg-primary text-primary-foreground' : 'text-muted-foreground'"
                :aria-pressed="range === name"
                @click="range = name"
            >
                {{ name }}
            </button>
        </div>
        <div class="mt-3 grid gap-4 md:grid-cols-2">
            <LineChart v-for="chart in charts" :key="chart.label" v-bind="chart" />
        </div>
    </div>
</template>
