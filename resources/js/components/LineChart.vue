<script setup lang="ts">
import { computed } from 'vue';

const props = defineProps<{
    label: string;
    points: { t: number; v: number | null }[];
    format: (v: number) => string;
    max?: number;
}>();

const W = 600;
const H = 120;

const values = computed(() => props.points.filter((p) => p.v !== null) as { t: number; v: number }[]);
const latest = computed(() => values.value.at(-1)?.v);
const path = computed(() => {
    const pts = values.value;
    if (pts.length < 2) return '';
    const t0 = pts[0].t;
    const span = pts.at(-1)!.t - t0 || 1;
    const top = props.max ?? Math.max(...pts.map((p) => p.v), 1);
    return pts
        .map((p, i) => `${i ? 'L' : 'M'}${(((p.t - t0) / span) * W).toFixed(1)},${(H - (p.v / top) * H).toFixed(1)}`)
        .join(' ');
});
</script>

<template>
    <figure class="rounded-xl border bg-card p-5 text-card-foreground shadow-xs">
        <figcaption class="flex items-baseline justify-between text-sm">
            <span class="text-muted-foreground">{{ label }}</span>
            <span class="font-semibold tabular-nums">{{ latest === undefined ? '—' : format(latest) }}</span>
        </figcaption>
        <svg
            v-if="path"
            :viewBox="`0 0 ${W} ${H}`"
            preserveAspectRatio="none"
            class="mt-2 h-24 w-full"
            role="img"
            :aria-label="`${label} over time`"
        >
            <path
                :d="path"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                vector-effect="non-scaling-stroke"
                class="text-primary"
            />
        </svg>
        <p v-else class="mt-2 flex h-24 items-center text-sm text-muted-foreground">Not enough data yet.</p>
    </figure>
</template>
