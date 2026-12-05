<script setup lang="ts">
import { Head, router, useForm, usePage } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { Bell, BellRing, Plus, Send, Siren, Trash2 } from '@lucide/vue';
import EmptyState from '@/components/EmptyState.vue';
import Panel from '@/components/Panel.vue';
import PanelItem from '@/components/PanelItem.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
    DialogTrigger,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import AppLayout from '@/layouts/AppLayout.vue';
import type { Alert, AlertRule, NotificationChannel, SharedProps } from '@/types';
import { confirmAction } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
defineProps<{
    channels: NotificationChannel[];
    rules: AlertRule[];
    alerts: Alert[];
    services: { id: string; name: string }[];
    channelTypes: string[];
    metrics: string[];
    emailReady: boolean;
}>();

const page = usePage<SharedProps>();
const canManage = computed(() => ['owner', 'admin'].includes(page.props.auth.role ?? ''));
const errors = computed(() => page.props.errors as Record<string, string>);

// The select can't hold an empty value, so "all services" has its own.
const ALL = 'all';
const channelForm = useForm({ type: 'telegram', name: '', bot_token: '', chat_id: '', url: '', email: '' });
const ruleForm = useForm({
    name: '',
    metric: 'cpu',
    service_id: ALL,
    threshold: 80 as number | undefined,
    duration_minutes: 5,
    cooldown_minutes: 30,
});

const needsURL = computed(() => ['discord', 'slack', 'webhook'].includes(channelForm.type));
const needsThreshold = computed(() => ['cpu', 'memory', 'disk'].includes(ruleForm.metric));
const perService = computed(() => ['cpu', 'memory', 'service_down', 'deployment_failed'].includes(ruleForm.metric));

const metricLabels: Record<string, string> = {
    cpu: 'CPU above %',
    memory: 'Memory above %',
    service_down: 'Service down',
    disk: 'Server disk above %',
    deployment_failed: 'Deployment failed',
    server_offline: 'Server offline',
};

const addingChannel = ref(false);
const addingRule = ref(false);
function addChannel() {
    channelForm.post('/notification-channels', {
        preserveScroll: true,
        onSuccess: () => ((addingChannel.value = false), channelForm.reset()),
    });
}

function addRule() {
    ruleForm
        .transform((data) => ({
            ...data,
            service_id: perService.value && data.service_id !== ALL ? data.service_id : null,
            threshold: needsThreshold.value ? data.threshold : null,
        }))
        .post('/alert-rules', {
            preserveScroll: true,
            onSuccess: () => ((addingRule.value = false), ruleForm.reset()),
        });
}

async function remove(url: string, name: string) {
    if (await confirmAction({ title: `Delete "${name}"?`, confirm: 'Delete', destructive: true }))
        router.delete(url, { preserveScroll: true });
}
</script>

<template>
    <Head title="Notifications" />
    <div class="flex flex-col gap-4">
        <Panel
            title="Notifications"
            description="Add channels to receive notifications: Telegram, Discord, Slack, email or a webhook."
            :icon="Bell"
        >
            <template v-if="canManage" #actions>
                <Dialog v-model:open="addingChannel">
                    <DialogTrigger as-child>
                        <Button><Plus /> Add notification</Button>
                    </DialogTrigger>
                    <DialogContent>
                        <form class="grid gap-4" @submit.prevent="addChannel">
                            <DialogHeader>
                                <DialogTitle>Add notification</DialogTitle>
                                <DialogDescription>Secrets are stored encrypted.</DialogDescription>
                            </DialogHeader>
                            <div class="grid gap-2">
                                <Label>Type</Label>
                                <Select v-model="channelForm.type">
                                    <SelectTrigger class="w-full capitalize"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="t in channelTypes" :key="t" :value="t" class="capitalize">{{
                                            t
                                        }}</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div class="grid gap-2">
                                <Label for="channel-name">Name</Label>
                                <Input id="channel-name" v-model="channelForm.name" required />
                                <p v-if="channelForm.errors.name" class="error">{{ channelForm.errors.name }}</p>
                            </div>
                            <div v-if="channelForm.type === 'telegram'" class="grid gap-4 sm:grid-cols-2">
                                <div class="grid gap-2">
                                    <Label for="bot-token">Bot token</Label>
                                    <Input
                                        id="bot-token"
                                        v-model="channelForm.bot_token"
                                        type="password"
                                        autocomplete="off"
                                    />
                                    <p v-if="channelForm.errors.bot_token" class="error">
                                        {{ channelForm.errors.bot_token }}
                                    </p>
                                </div>
                                <div class="grid gap-2">
                                    <Label for="chat-id">Chat ID</Label>
                                    <Input id="chat-id" v-model="channelForm.chat_id" />
                                    <p v-if="channelForm.errors.chat_id" class="error">
                                        {{ channelForm.errors.chat_id }}
                                    </p>
                                </div>
                            </div>
                            <div v-if="needsURL" class="grid gap-2">
                                <Label for="channel-url">Webhook URL (https)</Label>
                                <Input id="channel-url" v-model="channelForm.url" type="url" autocomplete="off" />
                                <p v-if="channelForm.errors.url" class="error">{{ channelForm.errors.url }}</p>
                            </div>
                            <div v-if="channelForm.type === 'email'" class="grid gap-2">
                                <Label for="channel-email">Email</Label>
                                <Input id="channel-email" v-model="channelForm.email" type="email" />
                                <p v-if="channelForm.errors.email" class="error">{{ channelForm.errors.email }}</p>
                                <p v-if="!emailReady" class="text-xs text-amber-600 dark:text-amber-400">
                                    Email isn't set up on this server yet, so nothing will be sent. Add
                                    <code class="font-mono">MAIL_MAILER</code> and your provider's API key (Resend or
                                    Amazon SES) to <code class="font-mono">deploy/.env</code>, then run
                                    <code class="font-mono">docker compose up -d</code>.
                                </p>
                            </div>
                            <DialogFooter>
                                <Button type="submit" :disabled="channelForm.processing">Create</Button>
                            </DialogFooter>
                        </form>
                    </DialogContent>
                </Dialog>
            </template>
            <p v-if="errors.channel" class="error">{{ errors.channel }}</p>
            <EmptyState v-if="channels.length === 0" :icon="Bell" text="No notification channels yet." />
            <PanelItem v-for="c in channels" :key="c.id">
                <div class="flex items-center gap-2">
                    <span class="text-sm font-medium">{{ c.name }}</span>
                    <Badge variant="secondary" class="capitalize">{{ c.type }}</Badge>
                </div>
                <template v-if="canManage" #actions>
                    <Button
                        variant="ghost"
                        size="sm"
                        @click="router.post(`/notification-channels/${c.id}/test`, {}, { preserveScroll: true })"
                    >
                        <Send /> Test
                    </Button>
                    <Button
                        variant="ghost"
                        size="icon"
                        aria-label="Delete channel"
                        @click="remove(`/notification-channels/${c.id}`, c.name)"
                    >
                        <Trash2 class="text-destructive" />
                    </Button>
                </template>
            </PanelItem>
        </Panel>

        <Panel title="Alert rules" description="When to notify the channels above." :icon="Siren">
            <template v-if="canManage" #actions>
                <Dialog v-model:open="addingRule">
                    <DialogTrigger as-child>
                        <Button variant="outline"><Plus /> Add rule</Button>
                    </DialogTrigger>
                    <DialogContent>
                        <form class="grid gap-4" @submit.prevent="addRule">
                            <DialogHeader>
                                <DialogTitle>Add alert rule</DialogTitle>
                                <DialogDescription>Alerts go to every enabled channel.</DialogDescription>
                            </DialogHeader>
                            <div class="grid gap-2">
                                <Label for="rule-name">Name</Label>
                                <Input id="rule-name" v-model="ruleForm.name" required />
                                <p v-if="ruleForm.errors.name" class="error">{{ ruleForm.errors.name }}</p>
                            </div>
                            <div class="grid gap-2">
                                <Label>When</Label>
                                <Select v-model="ruleForm.metric">
                                    <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="m in metrics" :key="m" :value="m">{{
                                            metricLabels[m] ?? m
                                        }}</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>
                            <div v-if="perService" class="grid gap-2">
                                <Label>Service</Label>
                                <Select v-model="ruleForm.service_id">
                                    <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem :value="ALL">All services</SelectItem>
                                        <SelectItem v-for="sv in services" :key="sv.id" :value="sv.id">{{
                                            sv.name
                                        }}</SelectItem>
                                    </SelectContent>
                                </Select>
                                <p v-if="ruleForm.errors.service_id" class="error">{{ ruleForm.errors.service_id }}</p>
                            </div>
                            <div class="grid gap-4 sm:grid-cols-3">
                                <div v-if="needsThreshold" class="grid gap-2">
                                    <Label for="rule-threshold">Threshold (%)</Label>
                                    <Input
                                        id="rule-threshold"
                                        v-model.number="ruleForm.threshold"
                                        type="number"
                                        min="0"
                                        max="100"
                                    />
                                    <p v-if="ruleForm.errors.threshold" class="error">
                                        {{ ruleForm.errors.threshold }}
                                    </p>
                                </div>
                                <div v-if="ruleForm.metric !== 'deployment_failed'" class="grid gap-2">
                                    <Label for="rule-duration">For (minutes)</Label>
                                    <Input
                                        id="rule-duration"
                                        v-model.number="ruleForm.duration_minutes"
                                        type="number"
                                        min="1"
                                    />
                                </div>
                                <div class="grid gap-2">
                                    <Label for="rule-cooldown">Cooldown (min)</Label>
                                    <Input
                                        id="rule-cooldown"
                                        v-model.number="ruleForm.cooldown_minutes"
                                        type="number"
                                        min="0"
                                    />
                                </div>
                            </div>
                            <DialogFooter>
                                <Button type="submit" :disabled="ruleForm.processing">Create</Button>
                            </DialogFooter>
                        </form>
                    </DialogContent>
                </Dialog>
            </template>
            <EmptyState v-if="rules.length === 0" :icon="Siren" text="No alert rules yet." />
            <PanelItem v-for="r in rules" :key="r.id">
                <span class="text-sm font-medium">{{ r.name }}</span>
                <p class="mt-1 text-xs text-muted-foreground">
                    {{ metricLabels[r.metric] ?? r.metric
                    }}<template v-if="r.threshold !== null"> {{ r.threshold }}</template> ·
                    {{ r.service?.name ?? 'all services' }} · {{ r.duration_minutes }} min
                </p>
                <template v-if="canManage" #actions>
                    <Label class="mr-2 font-normal">
                        <Checkbox
                            :model-value="r.enabled"
                            @update:model-value="
                                router.patch(`/alert-rules/${r.id}`, { enabled: !r.enabled }, { preserveScroll: true })
                            "
                        />
                        Enabled
                    </Label>
                    <Button
                        variant="ghost"
                        size="icon"
                        aria-label="Delete rule"
                        @click="remove(`/alert-rules/${r.id}`, r.name)"
                    >
                        <Trash2 class="text-destructive" />
                    </Button>
                </template>
            </PanelItem>
        </Panel>

        <Panel title="Recent alerts" description="What fired lately, and whether it has resolved." :icon="BellRing">
            <EmptyState v-if="alerts.length === 0" :icon="BellRing" text="No alerts." />
            <PanelItem v-for="a in alerts" :key="a.id">
                <span class="text-sm font-medium">{{ a.rule?.name }}</span>
                <p class="mt-1 text-sm">{{ a.message }}</p>
                <template #actions>
                    <span class="text-xs text-muted-foreground">{{ new Date(a.fired_at).toLocaleString() }}</span>
                    <Badge :variant="a.status === 'firing' ? 'destructive' : 'secondary'">{{ a.status }}</Badge>
                </template>
            </PanelItem>
        </Panel>
    </div>
</template>
