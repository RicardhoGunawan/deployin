<script setup lang="ts">
import type { Component } from 'vue';

defineProps<{ icon: Component; text: string }>();
</script>

<template>
    <div class="flex min-h-[25vh] flex-col items-center justify-center gap-3 text-center">
        <component :is="icon" class="size-8 text-muted-foreground" />
        <span class="text-base text-muted-foreground">{{ text }}</span>
        <slot />
    </div>
</template>
