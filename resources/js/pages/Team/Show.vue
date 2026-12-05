<script setup lang="ts">
import { Head, router, useForm, usePage } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { Mail, Plus, Trash2, Users } from '@lucide/vue';
import EmptyState from '@/components/EmptyState.vue';
import Panel from '@/components/Panel.vue';
import { Alert, AlertDescription } from '@/components/ui/alert';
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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import AppLayout from '@/layouts/AppLayout.vue';
import type { Invitation, Membership, SharedProps } from '@/types';
import { confirmAction, confirmThen } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
const props = defineProps<{
    members: Membership[];
    invitations: Invitation[];
    membership: Membership;
    roles: string[];
}>();

const page = usePage<SharedProps>();
const canManage = computed(() => ['owner', 'admin'].includes(props.membership.role));
const errors = computed(() => page.props.errors as Record<string, string>);
const invitationLink = computed(
    () => (page.flash as Record<string, unknown> | undefined)?.invitationLink as string | undefined,
);

const inviteForm = useForm({ email: '', role: 'developer' });
const teamForm = useForm({ name: '' });

function changeRole(m: Membership, role: unknown) {
    if (typeof role === 'string' && role !== m.role)
        router.patch(`/members/${m.id}`, { role }, { preserveScroll: true });
}

const inviting = ref(false);
function invite() {
    inviteForm.post('/invitations', {
        preserveScroll: true,
        onSuccess: () => ((inviting.value = false), inviteForm.reset()),
    });
}

async function remove(m: Membership) {
    const self = m.id === props.membership.id;
    const ok = await confirmAction({
        title: self ? 'Leave this team?' : `Remove ${m.user?.name} from the team?`,
        description: self ? 'You lose access until someone invites you again.' : 'They lose access to its projects.',
        confirm: self ? 'Leave' : 'Remove',
        destructive: true,
    });
    if (ok) {
        router.delete(`/members/${m.id}`, { preserveScroll: true });
    }
}
</script>

<template>
    <Head title="Users" />
    <div class="flex flex-col gap-4">
        <Panel
            title="Users"
            :description="`Members of ${page.props.auth.team?.name ?? 'this team'} and their roles.`"
            :icon="Users"
        >
            <p v-if="errors.member || errors.role" class="error">{{ errors.member ?? errors.role }}</p>
            <Table>
                <TableHeader>
                    <TableRow>
                        <TableHead>Name</TableHead>
                        <TableHead>Email</TableHead>
                        <TableHead>Role</TableHead>
                        <TableHead class="text-right">Actions</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    <TableRow v-for="m in members" :key="m.id">
                        <TableCell class="font-medium">
                            {{ m.user?.name }}
                            <Badge v-if="m.id === membership.id" variant="secondary" class="ml-1">You</Badge>
                        </TableCell>
                        <TableCell class="text-muted-foreground">{{ m.user?.email }}</TableCell>
                        <TableCell>
                            <Select v-if="canManage" :model-value="m.role" @update:model-value="changeRole(m, $event)">
                                <SelectTrigger
                                    size="sm"
                                    class="w-32 capitalize"
                                    :aria-label="`Role of ${m.user?.name}`"
                                >
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="r in roles" :key="r" :value="r" class="capitalize">{{
                                        r
                                    }}</SelectItem>
                                </SelectContent>
                            </Select>
                            <Badge v-else variant="outline" class="capitalize">{{ m.role }}</Badge>
                        </TableCell>
                        <TableCell class="text-right">
                            <Button
                                v-if="canManage || m.id === membership.id"
                                variant="ghost"
                                size="sm"
                                class="text-destructive hover:text-destructive"
                                @click="remove(m)"
                            >
                                {{ m.id === membership.id ? 'Leave' : 'Remove' }}
                            </Button>
                        </TableCell>
                    </TableRow>
                </TableBody>
            </Table>
        </Panel>

        <Panel v-if="canManage" title="Invitations" description="Invite people to this team with a role." :icon="Mail">
            <template #actions>
                <Dialog v-model:open="inviting">
                    <DialogTrigger as-child>
                        <Button><Plus /> Add invitation</Button>
                    </DialogTrigger>
                    <DialogContent>
                        <form class="grid gap-4" @submit.prevent="invite">
                            <DialogHeader>
                                <DialogTitle>Add invitation</DialogTitle>
                                <DialogDescription>You'll get a link to send; it expires in 7 days.</DialogDescription>
                            </DialogHeader>
                            <div class="grid gap-2">
                                <Label for="invite-email">Email</Label>
                                <Input id="invite-email" v-model="inviteForm.email" type="email" required />
                                <p v-if="inviteForm.errors.email" class="error">{{ inviteForm.errors.email }}</p>
                            </div>
                            <div class="grid gap-2">
                                <Label>Role</Label>
                                <Select v-model="inviteForm.role">
                                    <SelectTrigger class="w-full capitalize"><SelectValue /></SelectTrigger>
                                    <SelectContent>
                                        <SelectItem v-for="r in roles" :key="r" :value="r" class="capitalize">{{
                                            r
                                        }}</SelectItem>
                                    </SelectContent>
                                </Select>
                                <p v-if="inviteForm.errors.role" class="error">{{ inviteForm.errors.role }}</p>
                            </div>
                            <DialogFooter>
                                <Button type="submit" :disabled="inviteForm.processing">Invite</Button>
                            </DialogFooter>
                        </form>
                    </DialogContent>
                </Dialog>
            </template>
            <Alert v-if="invitationLink">
                <AlertDescription>
                    Send this link to the person you invited. It's shown only once and expires in 7 days:
                    <code class="mt-1 block font-mono break-all text-foreground">{{ invitationLink }}</code>
                </AlertDescription>
            </Alert>
            <EmptyState v-if="invitations.length === 0" :icon="Mail" text="No pending invitations." />
            <Table v-else>
                <TableHeader>
                    <TableRow>
                        <TableHead>Email</TableHead>
                        <TableHead>Role</TableHead>
                        <TableHead>Expires</TableHead>
                        <TableHead class="text-right">Actions</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    <TableRow v-for="i in invitations" :key="i.id">
                        <TableCell class="font-medium">{{ i.email }}</TableCell>
                        <TableCell><Badge variant="outline" class="capitalize">{{ i.role }}</Badge></TableCell>
                        <TableCell class="text-muted-foreground">{{
                            new Date(i.expires_at).toLocaleDateString()
                        }}</TableCell>
                        <TableCell class="text-right">
                            <Button
                                variant="ghost"
                                size="icon"
                                aria-label="Revoke invitation"
                                @click="
                                    confirmThen(
                                        {
                                            title: `Revoke the invitation for ${i.email}?`,
                                            confirm: 'Revoke',
                                            destructive: true,
                                        },
                                        () => router.delete(`/invitations/${i.id}`, { preserveScroll: true }),
                                    )
                                "
                            >
                                <Trash2 class="text-destructive" />
                            </Button>
                        </TableCell>
                    </TableRow>
                </TableBody>
            </Table>
        </Panel>

        <Panel
            title="New team"
            description="Start another team with its own projects, members and settings."
            :icon="Plus"
        >
            <form class="flex flex-wrap items-end gap-3" @submit.prevent="teamForm.post('/teams')">
                <div class="grid flex-1 gap-2">
                    <Label for="team-name">Name</Label>
                    <Input id="team-name" v-model="teamForm.name" required />
                    <p v-if="teamForm.errors.name" class="error">{{ teamForm.errors.name }}</p>
                </div>
                <Button type="submit" variant="outline" :disabled="teamForm.processing">Create team</Button>
            </form>
        </Panel>
    </div>
</template>
