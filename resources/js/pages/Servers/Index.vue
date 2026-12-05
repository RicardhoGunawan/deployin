<script setup lang="ts">
import { Plus, Server as ServerIcon } from '@lucide/vue';
import { Head, Link, useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
import Panel from '@/components/Panel.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import AppLayout from '@/layouts/AppLayout.vue';
import type { Server } from '@/types';

defineOptions({ layout: AppLayout });
defineProps<{ servers: Server[]; canManage: boolean }>();

const form = useForm({ name: '', host: '', port: 22, username: 'root' });
const adding = ref(false);
const statusVariant = (status: string) =>
    status === 'ready' ? 'default' : status === 'unreachable' ? 'destructive' : 'secondary';
</script>

<template>
    <Head title="Remote Servers" />
    <Panel
        title="Servers"
        description="Add servers to deploy your applications remotely. Services run on this server unless you pick another."
        :icon="ServerIcon"
    >
        <template v-if="canManage" #actions>
            <Dialog v-model:open="adding">
                <DialogTrigger as-child>
                    <Button><Plus /> Create server</Button>
                </DialogTrigger>
                <DialogContent>
                    <form class="grid gap-4" @submit.prevent="form.post('/servers')">
                        <DialogHeader>
                            <DialogTitle>Create server</DialogTitle>
                            <DialogDescription>
                                The panel makes an SSH key for it; you add the public key to the server next.
                            </DialogDescription>
                        </DialogHeader>
                        <div class="grid gap-2">
                            <Label for="server-name">Name</Label>
                            <Input id="server-name" v-model="form.name" required />
                            <p v-if="form.errors.name" class="error">{{ form.errors.name }}</p>
                        </div>
                        <div class="grid gap-4 sm:grid-cols-[1fr_7rem]">
                            <div class="grid gap-2">
                                <Label for="server-host">IP address or host</Label>
                                <Input id="server-host" v-model="form.host" required />
                                <p v-if="form.errors.host" class="error">{{ form.errors.host }}</p>
                            </div>
                            <div class="grid gap-2">
                                <Label for="server-port">SSH port</Label>
                                <Input id="server-port" v-model.number="form.port" type="number" min="1" max="65535" />
                                <p v-if="form.errors.port" class="error">{{ form.errors.port }}</p>
                            </div>
                        </div>
                        <div class="grid gap-2">
                            <Label for="server-user">Username</Label>
                            <Input id="server-user" v-model="form.username" />
                            <p v-if="form.errors.username" class="error">{{ form.errors.username }}</p>
                        </div>
                        <DialogFooter>
                            <Button type="submit" :disabled="form.processing">Create</Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>
        </template>
        <Table>
            <TableHeader>
                <TableRow>
                    <TableHead>Name</TableHead>
                    <TableHead>IP address</TableHead>
                    <TableHead>Port</TableHead>
                    <TableHead>Username</TableHead>
                    <TableHead>Status</TableHead>
                </TableRow>
            </TableHeader>
            <TableBody>
                <TableRow>
                    <TableCell class="font-medium">This server</TableCell>
                    <TableCell class="text-muted-foreground">local</TableCell>
                    <TableCell class="text-muted-foreground">—</TableCell>
                    <TableCell class="text-muted-foreground">—</TableCell>
                    <TableCell><Badge>ready</Badge></TableCell>
                </TableRow>
                <TableRow v-for="s in servers" :key="s.id">
                    <TableCell class="font-medium">
                        <Link :href="`/servers/${s.id}`" class="hover:underline">{{ s.name }}</Link>
                    </TableCell>
                    <TableCell class="font-mono text-xs">{{ s.host }}</TableCell>
                    <TableCell>{{ s.port }}</TableCell>
                    <TableCell>{{ s.username }}</TableCell>
                    <TableCell><Badge :variant="statusVariant(s.status)">{{ s.status }}</Badge></TableCell>
                </TableRow>
            </TableBody>
        </Table>
    </Panel>
</template>
