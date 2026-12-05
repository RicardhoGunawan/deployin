<template>
    <div class="w-full rounded-lg bg-sidebar p-1">
        <div class="flex w-full flex-wrap items-center justify-between gap-3 rounded-lg border bg-background p-3.5">
            <div class="min-w-0 flex-1">
                <slot />
            </div>
            <div v-if="$slots.actions" class="flex shrink-0 items-center gap-1">
                <slot name="actions" />
            </div>
        </div>
    </div>
</template>
