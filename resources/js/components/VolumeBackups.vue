<script setup lang="ts">
import { DatabaseBackup, HardDrive, Pause, Pencil, Play, Plus, Trash2 } from '@lucide/vue';
import { Link, router, useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
import EmptyState from '@/components/EmptyState.vue';
import StatusBadge from '@/components/StatusBadge.vue';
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
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatBytes, type Backup, type BackupDestination, type Service, type VolumeBackup } from '@/types';
import { confirmAction } from '@/lib/confirm';

const props = defineProps<{
    service: Service;
    volumeBackups: VolumeBackup[];
    archives: Backup[];
    destinations: BackupDestination[];
    canOperate: boolean;
}>();

const opts = { preserveScroll: true, preserveState: true };
const volumes = props.service.volumes ?? [];
const editing = ref<VolumeBackup | null>(null);
const open = ref(false);
// Selects work in strings; the server gets numbers back.
const blank = () => ({
    name: '',
    volume_id: String(volumes[0]?.id ?? ''),
    destination_id: String(props.destinations[0]?.id ?? ''),
    cron: '0 3 * * *',
    keep: 7,
    turn_off: false,
    enabled: true,
});
const form = useForm(blank());

function edit(vb: VolumeBackup | null) {
    editing.value = vb;
    form.defaults(vb ? { ...vb, volume_id: String(vb.volume_id), destination_id: String(vb.destination_id) } : blank());
    form.reset();
    form.clearErrors();
    open.value = true;
}
function save() {
    const request = form.transform((d) => ({
        ...d,
        volume_id: Number(d.volume_id),
        destination_id: Number(d.destination_id),
    }));
    const done = { ...opts, onSuccess: () => (open.value = false) };
    if (editing.value) request.put(`/volume-backups/${editing.value.id}`, done);
    else request.post(`/services/${props.service.id}/volume-backups`, done);
}
function toggle(vb: VolumeBackup) {
    const { name, volume_id, destination_id, cron, keep, turn_off } = vb;
    router.put(
        `/volume-backups/${vb.id}`,
        { name, volume_id, destination_id, cron, keep, turn_off, enabled: !vb.enabled },
        opts,
    );
}
async function remove(vb: VolumeBackup) {
    if (
        await confirmAction({
            title: `Delete the volume backup "${vb.name}"?`,
            description: 'Archives already uploaded stay at the destination.',
            confirm: 'Delete',
            destructive: true,
        })
    )
        router.delete(`/volume-backups/${vb.id}`, opts);
}
const nameOf = (vb: Backup) => props.volumeBackups.find((v) => v.id === vb.volume_backup_id)?.name ?? '—';
</script>

<template>
    <Card class="min-h-[50vh]">
        <CardHeader>
            <CardTitle class="text-xl">Volume Backups</CardTitle>
            <CardDescription>
                Schedule backups of this service's volumes to an S3 destination, as a .tar.gz of the whole volume.
            </CardDescription>
            <CardAction v-if="canOperate && volumes.length && destinations.length">
                <Button @click="edit(null)"><Plus /> Create Volume Backup</Button>
            </CardAction>
        </CardHeader>
        <CardContent class="grid gap-6">
            <EmptyState v-if="!volumes.length" :icon="HardDrive" text="This service has no volumes to back up.">
                <p class="text-xs text-muted-foreground">Add one under Advanced → Volumes first.</p>
            </EmptyState>
            <EmptyState v-else-if="!destinations.length" :icon="DatabaseBackup" text="No destinations yet.">
                <Button variant="outline" as-child><Link href="/backups">Go to S3 Destinations</Link></Button>
            </EmptyState>
            <EmptyState v-else-if="!volumeBackups.length" :icon="DatabaseBackup" text="No volume backups yet." />
            <div v-else class="grid grid-cols-1 gap-4 xl:grid-cols-2">
                <div
                    v-for="vb in volumeBackups"
                    :key="vb.id"
                    class="flex flex-wrap items-start justify-between gap-3 rounded-lg border p-3 transition-colors hover:bg-muted/50"
                >
                    <div class="flex min-w-0 items-start gap-3">
                        <div class="flex size-9 shrink-0 items-center justify-center rounded-full bg-primary/5">
                            <HardDrive class="size-4 text-primary/70" />
                        </div>
                        <div class="min-w-0 space-y-1.5">
                            <div class="flex flex-wrap items-center gap-2">
                                <h3 class="text-sm leading-none font-medium">{{ vb.name }}</h3>
                                <Badge :variant="vb.enabled ? 'default' : 'secondary'" class="px-1 py-0 text-[10px]">
                                    {{ vb.enabled ? 'Enabled' : 'Disabled' }}
                                </Badge>
                            </div>
                            <div class="flex flex-wrap items-center gap-2">
                                <Badge variant="outline" class="font-mono text-[10px]">Cron: {{ vb.cron }}</Badge>
                                <Badge variant="outline" class="font-mono text-[10px]"
                                    >{{ vb.volume?.name }} → {{ vb.volume?.mount_path }}</Badge
                                >
                                <Badge variant="outline" class="text-[10px]">Keep {{ vb.keep }}</Badge>
                                <Badge v-if="vb.turn_off" variant="outline" class="text-[10px]">Stops container</Badge>
                            </div>
                        </div>
                    </div>
                    <div v-if="canOperate" class="flex items-center gap-0.5">
                        <Button
                            variant="ghost"
                            size="icon"
                            aria-label="Run now"
                            title="Run now"
                            @click="router.post(`/volume-backups/${vb.id}/runs`, {}, opts)"
                        >
                            <Play />
                        </Button>
                        <Button
                            variant="ghost"
                            size="icon"
                            :aria-label="vb.enabled ? 'Disable' : 'Enable'"
                            :title="vb.enabled ? 'Disable' : 'Enable'"
                            @click="toggle(vb)"
                        >
                            <component :is="vb.enabled ? Pause : Play" class="opacity-70" />
                        </Button>
                        <Button variant="ghost" size="icon" aria-label="Edit" title="Edit" @click="edit(vb)">
                            <Pencil />
                        </Button>
                        <Button variant="ghost" size="icon" aria-label="Delete" title="Delete" @click="remove(vb)">
                            <Trash2 class="text-destructive" />
                        </Button>
                    </div>
                </div>
            </div>

            <Table v-if="archives.length">
                <TableHeader>
                    <TableRow>
                        <TableHead>Backup</TableHead>
                        <TableHead>Created</TableHead>
                        <TableHead>Size</TableHead>
                        <TableHead>Status</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    <TableRow v-for="a in archives" :key="a.id">
                        <TableCell class="font-medium">
                            {{ nameOf(a) }}
                            <span class="font-normal text-muted-foreground">· {{ a.trigger_type }}</span>
                            <p v-if="a.error" class="text-xs font-normal text-destructive">{{ a.error }}</p>
                        </TableCell>
                        <TableCell class="text-muted-foreground">{{
                            new Date(a.created_at).toLocaleString()
                        }}</TableCell>
                        <TableCell class="text-muted-foreground">{{
                            a.size_bytes !== null ? formatBytes(a.size_bytes) : '—'
                        }}</TableCell>
                        <TableCell><StatusBadge :status="a.status" /></TableCell>
                    </TableRow>
                </TableBody>
            </Table>
        </CardContent>

        <Dialog v-model:open="open">
            <DialogContent>
                <form class="grid gap-4" @submit.prevent="save">
                    <DialogHeader>
                        <DialogTitle>{{ editing ? 'Edit' : 'Create' }} Volume Backup</DialogTitle>
                        <DialogDescription>Archives one volume on a schedule.</DialogDescription>
                    </DialogHeader>
                    <div class="grid gap-2">
                        <Label for="vb-name">Task Name</Label>
                        <Input id="vb-name" v-model="form.name" placeholder="Nightly uploads" required />
                        <p v-if="form.errors.name" class="error">{{ form.errors.name }}</p>
                    </div>
                    <div class="grid gap-4 sm:grid-cols-2">
                        <div class="grid gap-2">
                            <Label>Volume</Label>
                            <Select v-model="form.volume_id">
                                <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="v in volumes" :key="v.id" :value="String(v.id)">{{
                                        v.name
                                    }}</SelectItem>
                                </SelectContent>
                            </Select>
                            <p v-if="form.errors.volume_id" class="error">{{ form.errors.volume_id }}</p>
                        </div>
                        <div class="grid gap-2">
                            <Label>Destination</Label>
                            <Select v-model="form.destination_id">
                                <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="d in destinations" :key="d.id" :value="String(d.id)">{{
                                        d.name
                                    }}</SelectItem>
                                </SelectContent>
                            </Select>
                            <p v-if="form.errors.destination_id" class="error">{{ form.errors.destination_id }}</p>
                        </div>
                    </div>
                    <div class="grid gap-4 sm:grid-cols-2">
                        <div class="grid gap-2">
                            <Label for="vb-cron">Schedule</Label>
                            <Input id="vb-cron" v-model="form.cron" class="font-mono" required />
                            <p class="text-xs text-muted-foreground">minute hour day month weekday</p>
                            <p v-if="form.errors.cron" class="error">{{ form.errors.cron }}</p>
                        </div>
                        <div class="grid gap-2">
                            <Label for="vb-keep">Keep Latest Backups</Label>
                            <Input id="vb-keep" v-model.number="form.keep" type="number" min="1" max="365" />
                            <p v-if="form.errors.keep" class="error">{{ form.errors.keep }}</p>
                        </div>
                    </div>
                    <Label class="font-normal"
                        ><Checkbox v-model="form.turn_off" /> Stop the container during the backup</Label
                    >
                    <Label class="font-normal"><Checkbox v-model="form.enabled" /> Enabled</Label>
                    <DialogFooter>
                        <Button type="submit" :disabled="form.processing">{{ editing ? 'Save' : 'Create' }}</Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    </Card>
</template>
