<script setup lang="ts">
import { ClipboardList, Clock, Pause, Play, Plus, Terminal, Trash2 } from '@lucide/vue';
import { router, useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
import EmptyState from '@/components/EmptyState.vue';
import StatusBadge from '@/components/StatusBadge.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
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
import type { ScheduledTask, ScheduledTaskRun } from '@/types';
import { confirmAction } from '@/lib/confirm';

const props = defineProps<{
    serviceId: string;
    tasks: ScheduledTask[];
    runs: ScheduledTaskRun[];
    canOperate: boolean;
    composeServices?: string[];
}>();

const form = useForm({ name: '', cron: '0 3 * * *', command: '', compose_service: '', enabled: true });
const adding = ref(false);
const runsOf = (task: ScheduledTask) => props.runs.filter((r) => r.scheduled_task_id === task.id);
const opts = { preserveScroll: true, preserveState: true };

function add() {
    form.transform((d) => ({ ...d, compose_service: d.compose_service || null })).post(
        `/services/${props.serviceId}/scheduled-tasks`,
        { ...opts, onSuccess: () => ((adding.value = false), form.reset()) },
    );
}
function toggle(task: ScheduledTask) {
    const { name, cron, command, compose_service } = task;
    router.put(`/scheduled-tasks/${task.id}`, { name, cron, command, compose_service, enabled: !task.enabled }, opts);
}
async function remove(task: ScheduledTask) {
    if (
        await confirmAction({
            title: `Delete the task "${task.name}"?`,
            description: 'Its run history is deleted too.',
            confirm: 'Delete',
            destructive: true,
        })
    )
        router.delete(`/scheduled-tasks/${task.id}`, opts);
}
</script>

<template>
    <Card class="min-h-[50vh]">
        <CardHeader>
            <CardTitle class="text-xl">Scheduled Tasks</CardTitle>
            <CardDescription>
                Schedule tasks to run automatically at specified intervals. Commands run with
                <code class="font-mono">sh -c</code> inside the running container, on the server's clock.
            </CardDescription>
            <CardAction>
                <Dialog v-if="canOperate" v-model:open="adding">
                    <DialogTrigger as-child>
                        <Button><Plus /> Add Schedule</Button>
                    </DialogTrigger>
                    <DialogContent>
                        <form class="grid gap-4" @submit.prevent="add">
                            <DialogHeader>
                                <DialogTitle>Create Schedule</DialogTitle>
                                <DialogDescription>Runs inside the service's running container.</DialogDescription>
                            </DialogHeader>
                            <div v-if="composeServices" class="grid gap-2">
                                <Label>Service Name</Label>
                                <Select v-model="form.compose_service">
                                    <SelectTrigger class="w-full"
                                        ><SelectValue placeholder="Choose a compose service"
                                    /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="name in composeServices" :key="name" :value="name">{{
                                            name
                                        }}</SelectItem>
                                    </SelectContent>
                                </Select>
                                <p v-if="form.errors.compose_service" class="error">
                                    {{ form.errors.compose_service }}
                                </p>
                            </div>
                            <div class="grid gap-2">
                                <Label for="task-name">Task Name</Label>
                                <Input id="task-name" v-model="form.name" placeholder="Daily cleanup" required />
                                <p v-if="form.errors.name" class="error">{{ form.errors.name }}</p>
                            </div>
                            <div class="grid gap-2">
                                <Label for="task-cron">Schedule</Label>
                                <Input
                                    id="task-cron"
                                    v-model="form.cron"
                                    class="font-mono"
                                    placeholder="0 3 * * *"
                                    required
                                />
                                <p class="text-xs text-muted-foreground">
                                    Cron expression: minute hour day month weekday.
                                </p>
                                <p v-if="form.errors.cron" class="error">{{ form.errors.cron }}</p>
                            </div>
                            <div class="grid gap-2">
                                <Label for="task-command">Command</Label>
                                <Input
                                    id="task-command"
                                    v-model="form.command"
                                    class="font-mono"
                                    placeholder="php artisan schedule:run"
                                    required
                                />
                                <p v-if="form.errors.command" class="error">{{ form.errors.command }}</p>
                            </div>
                            <DialogFooter>
                                <Button type="submit" :disabled="form.processing">Create</Button>
                            </DialogFooter>
                        </form>
                    </DialogContent>
                </Dialog>
            </CardAction>
        </CardHeader>
        <CardContent>
            <EmptyState v-if="tasks.length === 0" :icon="Clock" text="No scheduled tasks yet." />
            <div v-else class="grid grid-cols-1 gap-4 xl:grid-cols-2">
                <div
                    v-for="task in tasks"
                    :key="task.id"
                    class="flex flex-wrap items-start justify-between gap-3 rounded-lg border p-3 transition-colors hover:bg-muted/50"
                >
                    <div class="flex min-w-0 items-start gap-3">
                        <div class="flex size-9 shrink-0 items-center justify-center rounded-full bg-primary/5">
                            <Clock class="size-4 text-primary/70" />
                        </div>
                        <div class="min-w-0 space-y-1.5">
                            <div class="flex flex-wrap items-center gap-2">
                                <h3 class="text-sm leading-none font-medium">{{ task.name }}</h3>
                                <Badge :variant="task.enabled ? 'default' : 'secondary'" class="px-1 py-0 text-[10px]">
                                    {{ task.enabled ? 'Enabled' : 'Disabled' }}
                                </Badge>
                            </div>
                            <div class="flex flex-wrap items-center gap-2">
                                <Badge variant="outline" class="font-mono text-[10px]">Cron: {{ task.cron }}</Badge>
                                <Badge v-if="task.compose_service" variant="outline" class="font-mono text-[10px]">{{
                                    task.compose_service
                                }}</Badge>
                            </div>
                            <div class="flex items-start gap-2">
                                <Terminal class="mt-0.5 size-3.5 shrink-0 text-muted-foreground/70" />
                                <code class="font-mono text-[10px] break-all text-muted-foreground/70">{{
                                    task.command
                                }}</code>
                            </div>
                        </div>
                    </div>
                    <div class="flex items-center gap-0.5">
                        <Dialog>
                            <DialogTrigger as-child>
                                <Button variant="ghost" size="icon" aria-label="Runs" title="Runs"
                                    ><ClipboardList
                                /></Button>
                            </DialogTrigger>
                            <DialogContent class="sm:max-w-3xl">
                                <DialogHeader>
                                    <DialogTitle>Runs of {{ task.name }}</DialogTitle>
                                    <DialogDescription>The latest runs and their output.</DialogDescription>
                                </DialogHeader>
                                <div class="max-h-[60vh] space-y-2 overflow-y-auto">
                                    <p v-if="runsOf(task).length === 0" class="text-sm text-muted-foreground">
                                        No runs yet.
                                    </p>
                                    <details
                                        v-for="run in runsOf(task)"
                                        :key="run.id"
                                        class="rounded-lg border p-3 text-sm"
                                    >
                                        <summary class="flex cursor-pointer items-center justify-between gap-3">
                                            <span
                                                >{{ run.trigger_type }} ·
                                                {{ new Date(run.created_at).toLocaleString() }}</span
                                            >
                                            <StatusBadge :status="run.status" />
                                        </summary>
                                        <pre
                                            class="mt-2 max-h-80 overflow-auto rounded-md bg-muted p-3 font-mono text-xs whitespace-pre-wrap"
                                            >{{ run.output || '(no output yet)' }}</pre>
                                    </details>
                                </div>
                            </DialogContent>
                        </Dialog>
                        <template v-if="canOperate">
                            <Button
                                variant="ghost"
                                size="icon"
                                aria-label="Run now"
                                title="Run now"
                                @click="router.post(`/scheduled-tasks/${task.id}/runs`, {}, opts)"
                            >
                                <Play />
                            </Button>
                            <Button
                                variant="ghost"
                                size="icon"
                                :aria-label="task.enabled ? 'Disable' : 'Enable'"
                                :title="task.enabled ? 'Disable' : 'Enable'"
                                @click="toggle(task)"
                            >
                                <component :is="task.enabled ? Pause : Clock" />
                            </Button>
                            <Button
                                variant="ghost"
                                size="icon"
                                aria-label="Delete"
                                title="Delete"
                                @click="remove(task)"
                            >
                                <Trash2 class="text-destructive" />
                            </Button>
                        </template>
                    </div>
                </div>
            </div>
        </CardContent>
    </Card>
</template>
