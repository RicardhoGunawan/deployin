<script setup lang="ts">
import type { Component } from 'vue';

// Every menu section has Dokploy's frame: a sidebar-toned shell around the card, a title with its icon, and the
// content set off below a rule. Colors stay shadcn's tokens.
defineProps<{ title: string; description?: string; icon?: Component; wide?: boolean }>();
</script>

<template>
    <section class="w-full rounded-xl bg-sidebar p-1.5 sm:p-2.5" :class="wide ? '' : 'mx-auto max-w-5xl'">
        <div class="rounded-xl border bg-background shadow-md">
            <header class="flex flex-wrap items-start justify-between gap-4 p-6">
                <div class="min-w-0 space-y-1.5">
                    <h2 class="flex items-center gap-2 text-xl leading-none font-semibold">
                        <component :is="icon" v-if="icon" class="size-6 shrink-0 text-muted-foreground" />
                        <slot name="title">{{ title }}</slot>
                    </h2>
                    <p v-if="description" class="text-sm text-muted-foreground">{{ description }}</p>
                    <slot name="meta" />
                </div>
                <div v-if="$slots.actions" class="flex flex-wrap items-center gap-2">
                    <slot name="actions" />
                </div>
            </header>
            <div class="space-y-4 border-t px-3 py-6 sm:px-6">
                <slot />
            </div>
        </div>
    </section>
</template>
