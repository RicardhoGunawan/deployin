<script setup lang="ts">
import { Rocket } from '@lucide/vue';
import { usePage } from '@inertiajs/vue3';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import type { SharedProps } from '@/types';

defineProps<{ title: string; description?: string }>();
const page = usePage<SharedProps>();
</script>

<template>
    <div class="flex min-h-screen flex-col items-center justify-center gap-6 bg-sidebar p-4">
        <div class="flex items-center gap-2 text-lg font-semibold">
            <span class="flex size-8 items-center justify-center rounded-md bg-primary text-primary-foreground">
                <Rocket class="size-4" />
            </span>
            {{ page.props.name }}
        </div>
        <Card class="w-full max-w-md">
            <CardHeader>
                <CardTitle class="text-2xl">{{ title }}</CardTitle>
                <CardDescription v-if="description">{{ description }}</CardDescription>
            </CardHeader>
            <CardContent><slot /></CardContent>
        </Card>
    </div>
</template>
