<script setup lang="ts">
import { computed } from 'vue';
import { Badge } from '@/components/ui/badge';

const props = defineProps<{ status: string }>();

const dot = computed(
    () =>
        ({
            running: 'bg-emerald-500',
            success: 'bg-emerald-500',
            building: 'bg-sky-500 animate-pulse',
            deploying: 'bg-sky-500 animate-pulse',
            failed: 'bg-red-500',
            stopped: 'bg-amber-500',
        })[props.status] ?? 'bg-muted-foreground',
);
</script>

<template>
    <Badge variant="outline" class="gap-1.5 capitalize">
        <span class="size-1.5 rounded-full" :class="dot" />
        {{ status }}
    </Badge>
</template>
