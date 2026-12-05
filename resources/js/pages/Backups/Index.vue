<script setup lang="ts">
import { Head, Link, router, useForm, usePage } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { Archive, Database, HardDrive, Plus, Trash2 } from '@lucide/vue';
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import AppLayout from '@/layouts/AppLayout.vue';
import { formatBytes, type Backup, type BackupDestination, type SharedProps } from '@/types';
import { confirmAction } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
const props = defineProps<{
    destinations: BackupDestination[];
    backups: Backup[];
    platform: { destination_id: string } | null;
}>();

const page = usePage<SharedProps>();
const canManage = computed(() => ['owner', 'admin'].includes(page.props.auth.role ?? ''));

const form = useForm({
    type: 'local',
    name: '',
    root: '/var/backups/paas',
    bucket: '',
    region: '',
    endpoint: '',
    path_style: false,
    access_key_id: '',
    secret_access_key: '',
});
// The select works in strings; the server gets the number back.
const platformForm = useForm({
    destination_id: String(Number(props.platform?.destination_id) || props.destinations[0]?.id || ''),
});

const adding = ref(false);
function add() {
    form.post('/backup-destinations', {
        preserveScroll: true,
        onSuccess: () => ((adding.value = false), form.reset()),
    });
}

async function remove(d: BackupDestination) {
    if (
        await confirmAction({
            title: `Delete "${d.name}"?`,
            description: 'Its backup records are deleted too; the files stay where they are.',
            confirm: 'Delete',
            destructive: true,
        })
    ) {
        router.delete(`/backup-destinations/${d.id}`, { preserveScroll: true });
    }
}
</script>

<template>
    <Head title="S3 Destinations" />
    <div class="flex flex-col gap-4">
        <Panel
            title="S3 Destinations"
            description="Where backups go: AWS S3, Cloudflare R2, MinIO and other S3-compatible storage, or a folder on this server."
            :icon="Database"
        >
            <template v-if="canManage" #actions>
                <Dialog v-model:open="adding">
                    <DialogTrigger as-child>
                        <Button><Plus /> Add destination</Button>
                    </DialogTrigger>
                    <DialogContent class="sm:max-w-lg">
                        <form class="grid gap-4" @submit.prevent="add">
                            <DialogHeader>
                                <DialogTitle>Add destination</DialogTitle>
                                <DialogDescription>Keys are stored encrypted and never shown again.</DialogDescription>
                            </DialogHeader>
                            <Tabs v-model="form.type">
                                <TabsList class="w-full">
                                    <TabsTrigger value="s3">S3 compatible</TabsTrigger>
                                    <TabsTrigger value="local">Local folder</TabsTrigger>
                                </TabsList>
                            </Tabs>
                            <div class="grid gap-2">
                                <Label for="dest-name">Name</Label>
                                <Input id="dest-name" v-model="form.name" required />
                                <p v-if="form.errors.name" class="error">{{ form.errors.name }}</p>
                            </div>
                            <div v-if="form.type === 'local'" class="grid gap-2">
                                <Label for="dest-root">Folder (absolute path)</Label>
                                <Input id="dest-root" v-model="form.root" class="font-mono" />
                                <p v-if="form.errors.root" class="error">{{ form.errors.root }}</p>
                            </div>
                            <template v-else>
                                <div class="grid gap-4 sm:grid-cols-2">
                                    <div class="grid gap-2">
                                        <Label for="dest-bucket">Bucket</Label>
                                        <Input id="dest-bucket" v-model="form.bucket" />
                                        <p v-if="form.errors.bucket" class="error">{{ form.errors.bucket }}</p>
                                    </div>
                                    <div class="grid gap-2">
                                        <Label for="dest-region">Region</Label>
                                        <Input id="dest-region" v-model="form.region" placeholder="us-east-1 or auto" />
                                        <p v-if="form.errors.region" class="error">{{ form.errors.region }}</p>
                                    </div>
                                </div>
                                <div class="grid gap-2">
                                    <Label for="dest-endpoint">Endpoint (optional, https)</Label>
                                    <Input id="dest-endpoint" v-model="form.endpoint" type="url" />
                                    <p v-if="form.errors.endpoint" class="error">{{ form.errors.endpoint }}</p>
                                </div>
                                <div class="grid gap-4 sm:grid-cols-2">
                                    <div class="grid gap-2">
                                        <Label for="dest-key">Access key ID</Label>
                                        <Input id="dest-key" v-model="form.access_key_id" autocomplete="off" />
                                    </div>
                                    <div class="grid gap-2">
                                        <Label for="dest-secret">Secret access key</Label>
                                        <Input
                                            id="dest-secret"
                                            v-model="form.secret_access_key"
                                            type="password"
                                            autocomplete="off"
                                        />
                                    </div>
                                </div>
                                <Label class="font-normal"
                                    ><Checkbox v-model="form.path_style" /> Path-style URLs (MinIO)</Label
                                >
                            </template>
                            <DialogFooter>
                                <Button type="submit" :disabled="form.processing">Create</Button>
                            </DialogFooter>
                        </form>
                    </DialogContent>
                </Dialog>
            </template>
            <EmptyState v-if="destinations.length === 0" :icon="Database" text="No destinations yet." />
            <PanelItem v-for="d in destinations" :key="d.id">
                <div class="flex items-center gap-2">
                    <span class="text-sm font-medium">{{ d.name }}</span>
                    <Badge variant="secondary">{{ d.type === 's3' ? 'S3' : 'Local folder' }}</Badge>
                </div>
                <template v-if="canManage" #actions>
                    <Button variant="ghost" size="icon" aria-label="Delete destination" @click="remove(d)">
                        <Trash2 class="text-destructive" />
                    </Button>
                </template>
            </PanelItem>
        </Panel>

        <Panel
            v-if="platform && destinations.length"
            title="Platform database"
            description="Back up this panel's own database now, then daily at 03:00 UTC to the same destination."
            :icon="HardDrive"
        >
            <form
                class="flex flex-wrap items-end gap-3"
                @submit.prevent="
                    platformForm
                        .transform((d) => ({ destination_id: Number(d.destination_id) }))
                        .post('/platform-backups', { preserveScroll: true })
                "
            >
                <div class="grid gap-2">
                    <Label>Destination</Label>
                    <Select v-model="platformForm.destination_id">
                        <SelectTrigger class="w-64"><SelectValue /></SelectTrigger>
                        <SelectContent>
                            <SelectItem v-for="d in destinations" :key="d.id" :value="String(d.id)">{{
                                d.name
                            }}</SelectItem>
                        </SelectContent>
                    </Select>
                    <p v-if="platformForm.errors.destination_id" class="error">
                        {{ platformForm.errors.destination_id }}
                    </p>
                </div>
                <Button type="submit" variant="outline" :disabled="platformForm.processing">Back up now</Button>
            </form>
        </Panel>

        <Panel title="Recent backups" description="The latest database backups of this team." :icon="Archive">
            <EmptyState v-if="backups.length === 0" :icon="Archive" text="No backups yet." />
            <Table v-else>
                <TableHeader>
                    <TableRow>
                        <TableHead>Service</TableHead>
                        <TableHead>Created</TableHead>
                        <TableHead>Size</TableHead>
                        <TableHead>Status</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    <TableRow v-for="b in backups" :key="b.id">
                        <TableCell class="font-medium">
                            <Link v-if="b.service" :href="`/services/${b.service.id}`" class="hover:underline">{{
                                b.service.name
                            }}</Link>
                            <span v-else>Platform database</span>
                            <p v-if="b.error" class="text-xs font-normal text-destructive">{{ b.error }}</p>
                        </TableCell>
                        <TableCell class="text-muted-foreground">{{
                            new Date(b.created_at).toLocaleString()
                        }}</TableCell>
                        <TableCell class="text-muted-foreground">{{
                            b.size_bytes !== null ? formatBytes(b.size_bytes) : '—'
                        }}</TableCell>
                        <TableCell>
                            <Badge
                                :variant="
                                    b.status === 'failed'
                                        ? 'destructive'
                                        : b.status === 'success'
                                          ? 'default'
                                          : 'secondary'
                                "
                            >
                                {{ b.status }}
                            </Badge>
                        </TableCell>
                    </TableRow>
                </TableBody>
            </Table>
        </Panel>
    </div>
</template>
