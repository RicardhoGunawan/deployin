<script setup lang="ts">
import { Monitor, Smartphone } from '@lucide/vue';
import { Head, router, useForm } from '@inertiajs/vue3';
import Panel from '@/components/Panel.vue';
import PanelItem from '@/components/PanelItem.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import AppLayout from '@/layouts/AppLayout.vue';
import type { Device } from '@/types';
import { confirmThen } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
defineProps<{ devices: Device[] }>();

const othersForm = useForm({ password: '' });
function signOutOthers() {
    othersForm.delete('/account/other-devices', { preserveScroll: true, onFinish: () => othersForm.reset() });
}
</script>

<template>
    <Head title="Sessions" />
    <Panel title="Sessions" description="Browsers and devices signed in to your account." :icon="Smartphone">
        <PanelItem v-for="d in devices" :key="d.ref">
            <div class="flex items-center gap-3">
                <Monitor class="size-5 shrink-0 text-muted-foreground" />
                <div class="min-w-0">
                    <p class="truncate text-sm font-medium">
                        {{ d.user_agent ?? 'Unknown device' }}
                        <Badge v-if="d.current" variant="secondary" class="ml-2">This device</Badge>
                    </p>
                    <p class="text-xs text-muted-foreground">
                        {{ d.ip_address }} · last active {{ new Date(d.last_activity).toLocaleString() }}
                    </p>
                </div>
            </div>
            <template v-if="!d.current" #actions>
                <Button
                    variant="ghost"
                    size="sm"
                    class="text-destructive"
                    @click="
                        confirmThen({ title: 'Sign out this device?', confirm: 'Sign out', destructive: true }, () =>
                            router.delete(`/account/devices/${d.ref}`, { preserveScroll: true }),
                        )
                    "
                >
                    Sign out
                </Button>
            </template>
        </PanelItem>

        <form class="flex flex-wrap items-end justify-end gap-3 pt-4" @submit.prevent="signOutOthers">
            <div class="grid gap-2">
                <Label for="others-password">Password</Label>
                <Input
                    id="others-password"
                    v-model="othersForm.password"
                    type="password"
                    autocomplete="current-password"
                    required
                />
                <p v-if="othersForm.errors.password" class="error">{{ othersForm.errors.password }}</p>
            </div>
            <Button variant="outline" :disabled="othersForm.processing">Sign out all other devices</Button>
        </form>
    </Panel>
</template>
