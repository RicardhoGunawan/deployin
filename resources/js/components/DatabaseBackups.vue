<script setup lang="ts">
import { Archive, CalendarClock, Database, Play } from '@lucide/vue';
import { Link, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import EmptyState from '@/components/EmptyState.vue';
import PanelItem from '@/components/PanelItem.vue';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import {
    formatBytes,
    type Backup,
    type BackupDestination,
    type BackupPolicy,
    type DatabaseInfo,
    type Service,
} from '@/types';

const props = defineProps<{
    service: Service;
    database: DatabaseInfo;
    backups: Backup[];
    policy: BackupPolicy | null;
    destinations: BackupDestination[];
    canOperate: boolean;
}>();

const base = `/services/${props.service.id}`;
const keep = { preserveScroll: true };
// Selects hold strings; the server wants the destination's number back.
const firstDestination = String(props.policy?.destination_id ?? props.destinations[0]?.id ?? '');
const destinationName = computed(
    () => props.destinations.find((d) => d.id === props.policy?.destination_id)?.name ?? 'removed destination',
);
const every: Record<string, string> = { hourly: 'Every hour', daily: 'Every day', weekly: 'Every week' };

const scheduling = ref(false);
const policyForm = useForm({
    destination_id: firstDestination,
    frequency: props.policy?.frequency ?? 'daily',
    keep: props.policy?.keep ?? 7,
    enabled: props.policy?.enabled ?? true,
});
function savePolicy() {
    policyForm
        .transform((d) => ({ ...d, destination_id: Number(d.destination_id) }))
        .put(`${base}/backup-policy`, { ...keep, onSuccess: () => (scheduling.value = false) });
}

const backingUp = ref(false);
const backupForm = useForm({ destination_id: firstDestination });
function backUp() {
    backupForm
        .transform((d) => ({ destination_id: Number(d.destination_id) }))
        .post(`${base}/backups`, { ...keep, onSuccess: () => (backingUp.value = false) });
}

const restoring = ref<Backup | null>(null);
const restoreForm = useForm({ confirm: '' });
function restore() {
    restoreForm.post(`/backups/${restoring.value?.id}/restore`, {
        ...keep,
        onSuccess: () => ((restoring.value = null), restoreForm.reset()),
    });
}
const statusVariant = (status: string) =>
    status === 'failed' ? 'destructive' : status === 'success' ? 'default' : 'secondary';
</script>

<template>
    <Card>
        <CardHeader>
            <CardTitle class="text-xl">Backups</CardTitle>
            <CardDescription>Add backups to your database to save the data to a different provider.</CardDescription>
            <CardAction>
                <div v-if="canOperate && destinations.length" class="flex flex-wrap gap-2">
                    <Dialog v-model:open="backingUp">
                        <DialogTrigger as-child>
                            <Button variant="outline"><Play /> Back up now</Button>
                        </DialogTrigger>
                        <DialogContent>
                            <form class="grid gap-4" @submit.prevent="backUp">
                                <DialogHeader>
                                    <DialogTitle>Back up now</DialogTitle>
                                    <DialogDescription>A one-off backup of {{ service.name }}.</DialogDescription>
                                </DialogHeader>
                                <div class="grid gap-2">
                                    <Label>Destination</Label>
                                    <Select v-model="backupForm.destination_id">
                                        <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                                        <SelectContent>
                                            <SelectItem v-for="d in destinations" :key="d.id" :value="String(d.id)">{{
                                                d.name
                                            }}</SelectItem>
                                        </SelectContent>
                                    </Select>
                                    <p v-if="backupForm.errors.destination_id" class="error">
                                        {{ backupForm.errors.destination_id }}
                                    </p>
                                </div>
                                <DialogFooter>
                                    <Button type="submit" :disabled="backupForm.processing">Back up</Button>
                                </DialogFooter>
                            </form>
                        </DialogContent>
                    </Dialog>
                    <Dialog v-model:open="scheduling">
                        <DialogTrigger as-child>
                            <Button><CalendarClock /> {{ policy ? 'Edit Backup' : 'Create Backup' }}</Button>
                        </DialogTrigger>
                        <DialogContent>
                            <form class="grid gap-4" @submit.prevent="savePolicy">
                                <DialogHeader>
                                    <DialogTitle>{{ policy ? 'Edit Backup' : 'Create Backup' }}</DialogTitle>
                                    <DialogDescription
                                        >Back up {{ service.name }} on a schedule and keep the latest
                                        ones.</DialogDescription
                                    >
                                </DialogHeader>
                                <div class="grid gap-2">
                                    <Label>Destination</Label>
                                    <Select v-model="policyForm.destination_id">
                                        <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                                        <SelectContent>
                                            <SelectItem v-for="d in destinations" :key="d.id" :value="String(d.id)">{{
                                                d.name
                                            }}</SelectItem>
                                        </SelectContent>
                                    </Select>
                                    <p v-if="policyForm.errors.destination_id" class="error">
                                        {{ policyForm.errors.destination_id }}
                                    </p>
                                </div>
                                <div class="grid gap-4 sm:grid-cols-2">
                                    <div class="grid gap-2">
                                        <Label>Schedule</Label>
                                        <Select v-model="policyForm.frequency">
                                            <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                                            <SelectContent>
                                                <SelectItem
                                                    v-for="(label, value) in every"
                                                    :key="value"
                                                    :value="value"
                                                    >{{ label }}</SelectItem
                                                >
                                            </SelectContent>
                                        </Select>
                                    </div>
                                    <div class="grid gap-2">
                                        <Label for="policy-keep">Keep the latest</Label>
                                        <Input
                                            id="policy-keep"
                                            v-model.number="policyForm.keep"
                                            type="number"
                                            min="1"
                                            max="365"
                                        />
                                        <p v-if="policyForm.errors.keep" class="error">{{ policyForm.errors.keep }}</p>
                                    </div>
                                </div>
                                <Label class="font-normal"><Checkbox v-model="policyForm.enabled" /> Enabled</Label>
                                <DialogFooter>
                                    <Button type="submit" :disabled="policyForm.processing">{{
                                        policy ? 'Update' : 'Create'
                                    }}</Button>
                                </DialogFooter>
                            </form>
                        </DialogContent>
                    </Dialog>
                </div>
            </CardAction>
        </CardHeader>
        <CardContent class="grid gap-4">
            <EmptyState
                v-if="destinations.length === 0"
                :icon="Database"
                text="To create a backup it is required to set at least 1 provider."
            >
                <Button variant="outline" as-child><Link href="/backups">Go to S3 Destinations</Link></Button>
            </EmptyState>
            <PanelItem v-if="policy">
                <div class="flex flex-wrap items-center gap-2">
                    <CalendarClock class="size-4 text-muted-foreground" />
                    <span class="text-sm font-medium">{{ every[policy.frequency] ?? policy.frequency }}</span>
                    <Badge :variant="policy.enabled ? 'default' : 'secondary'">{{
                        policy.enabled ? 'Enabled' : 'Disabled'
                    }}</Badge>
                </div>
                <p class="mt-1 text-xs text-muted-foreground">
                    To {{ destinationName }} · keeps the latest {{ policy.keep }}
                </p>
            </PanelItem>
            <Alert v-if="!database.restorable">
                <AlertDescription
                    >{{ database.engine }} backups can't be restored from here yet; restore the file by
                    hand.</AlertDescription
                >
            </Alert>
            <EmptyState v-if="destinations.length && backups.length === 0" :icon="Archive" text="No backups yet." />
            <Table v-else-if="backups.length">
                <TableHeader>
                    <TableRow>
                        <TableHead>Created</TableHead>
                        <TableHead>Trigger</TableHead>
                        <TableHead>Size</TableHead>
                        <TableHead>Status</TableHead>
                        <TableHead class="text-right">Actions</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    <TableRow v-for="b in backups" :key="b.id">
                        <TableCell>
                            {{ new Date(b.created_at).toLocaleString() }}
                            <p v-if="b.error" class="text-xs text-destructive">{{ b.error }}</p>
                            <p v-if="b.restore_status" class="text-xs text-muted-foreground">
                                Restore {{ b.restore_status
                                }}<template v-if="b.restore_error">: {{ b.restore_error }}</template>
                            </p>
                        </TableCell>
                        <TableCell class="text-muted-foreground">{{ b.trigger_type }}</TableCell>
                        <TableCell class="text-muted-foreground">{{
                            b.size_bytes !== null ? formatBytes(b.size_bytes) : '—'
                        }}</TableCell>
                        <TableCell><Badge :variant="statusVariant(b.status)">{{ b.status }}</Badge></TableCell>
                        <TableCell class="text-right">
                            <Button
                                v-if="canOperate && database.restorable && b.status === 'success'"
                                variant="outline"
                                size="sm"
                                @click="restoring = b"
                            >
                                Restore
                            </Button>
                        </TableCell>
                    </TableRow>
                </TableBody>
            </Table>
        </CardContent>
    </Card>

    <Dialog :open="restoring !== null" @update:open="(open) => !open && (restoring = null)">
        <DialogContent>
            <form class="grid gap-4" @submit.prevent="restore">
                <DialogHeader>
                    <DialogTitle>Restore Backup</DialogTitle>
                    <DialogDescription>
                        The data in <strong>{{ service.name }}</strong> is replaced with the backup from
                        {{ restoring ? new Date(restoring.created_at).toLocaleString() : '' }}. Type
                        <strong class="font-mono">{{ service.name }}</strong> to confirm.
                    </DialogDescription>
                </DialogHeader>
                <Input v-model="restoreForm.confirm" aria-label="Database name to confirm" autofocus />
                <p v-if="restoreForm.errors.confirm" class="error">{{ restoreForm.errors.confirm }}</p>
                <DialogFooter>
                    <Button type="button" variant="outline" @click="restoring = null">Cancel</Button>
                    <Button
                        type="submit"
                        variant="destructive"
                        :disabled="restoreForm.confirm !== service.name || restoreForm.processing"
                    >
                        Restore
                    </Button>
                </DialogFooter>
            </form>
        </DialogContent>
    </Dialog>
</template>
