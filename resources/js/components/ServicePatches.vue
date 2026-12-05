<script setup lang="ts">
import { FileCode, FilePen, FilePlus, FileX, Plus, Trash2 } from '@lucide/vue';
import { router, useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
import EmptyState from '@/components/EmptyState.vue';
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
import { Textarea } from '@/components/ui/textarea';
import type { ServicePatch } from '@/types';
import { confirmAction } from '@/lib/confirm';

const props = defineProps<{ serviceId: string; patches: ServicePatch[]; canOperate: boolean }>();

const opts = { preserveScroll: true, preserveState: true };
const types = {
    create: ['Create', FilePlus, 'Write a new file, or replace it if it exists.'],
    update: ['Update', FilePen, 'Replace a file that must already exist; the build fails otherwise.'],
    delete: ['Delete', FileX, 'Remove the file before building.'],
} as const;
const editing = ref<ServicePatch | null>(null);
const open = ref(false);
const form = useForm({ type: 'update' as ServicePatch['type'], file_path: '', content: '', enabled: true });

function edit(patch: ServicePatch | null) {
    editing.value = patch;
    form.defaults(patch ? { ...patch } : { type: 'update', file_path: '', content: '', enabled: true });
    form.reset();
    form.clearErrors();
    open.value = true;
}
function save() {
    const done = { ...opts, onSuccess: () => (open.value = false) };
    if (editing.value) form.put(`/patches/${editing.value.id}`, done);
    else form.post(`/services/${props.serviceId}/patches`, done);
}
function toggle(patch: ServicePatch) {
    router.put(`/patches/${patch.id}`, { ...patch, enabled: !patch.enabled }, opts);
}
async function remove(patch: ServicePatch) {
    if (
        await confirmAction({
            title: `Delete the patch for ${patch.file_path}?`,
            description: 'The next build uses the file as it is in the repository.',
            confirm: 'Delete',
            destructive: true,
        })
    )
        router.delete(`/patches/${patch.id}`, opts);
}
</script>

<template>
    <Card class="min-h-[50vh]">
        <CardHeader>
            <CardTitle class="text-xl">Patches</CardTitle>
            <CardDescription>
                Apply code patches to your repository during build. Patches are applied after the code is cloned and
                before the image is built, on every deploy.
            </CardDescription>
            <CardAction v-if="canOperate">
                <Button @click="edit(null)"><Plus /> Create Patch</Button>
            </CardAction>
        </CardHeader>
        <CardContent>
            <EmptyState v-if="!patches.length" :icon="FileCode" text="No patches yet.">
                <p class="max-w-md text-center text-xs text-muted-foreground">
                    Add file patches to modify your repo before each build: configs, env, or code. Create your first
                    patch to get started.
                </p>
            </EmptyState>
            <Table v-else>
                <TableHeader>
                    <TableRow>
                        <TableHead>File</TableHead>
                        <TableHead>Type</TableHead>
                        <TableHead>Enabled</TableHead>
                        <TableHead class="text-right">Actions</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    <TableRow v-for="p in patches" :key="p.id">
                        <TableCell class="font-mono text-xs">{{ p.file_path }}</TableCell>
                        <TableCell>
                            <Badge :variant="p.type === 'delete' ? 'destructive' : 'outline'" class="gap-1">
                                <component :is="types[p.type][1]" class="size-3" /> {{ types[p.type][0] }}
                            </Badge>
                        </TableCell>
                        <TableCell>
                            <Checkbox
                                :model-value="p.enabled"
                                :disabled="!canOperate"
                                :aria-label="`Enable the patch for ${p.file_path}`"
                                @update:model-value="toggle(p)"
                            />
                        </TableCell>
                        <TableCell class="text-right">
                            <template v-if="canOperate">
                                <Button variant="ghost" size="sm" @click="edit(p)">Edit</Button>
                                <Button variant="ghost" size="icon" aria-label="Delete patch" @click="remove(p)">
                                    <Trash2 class="text-destructive" />
                                </Button>
                            </template>
                        </TableCell>
                    </TableRow>
                </TableBody>
            </Table>
        </CardContent>

        <Dialog v-model:open="open">
            <DialogContent class="sm:max-w-3xl">
                <form class="grid gap-4" @submit.prevent="save">
                    <DialogHeader>
                        <DialogTitle>{{ editing ? 'Edit Patch' : 'Create Patch' }}</DialogTitle>
                        <DialogDescription>Paths are relative to the repository root.</DialogDescription>
                    </DialogHeader>
                    <div class="grid gap-4 sm:grid-cols-[1fr_12rem]">
                        <div class="grid gap-2">
                            <Label for="patch-path">File Path</Label>
                            <Input
                                id="patch-path"
                                v-model="form.file_path"
                                class="font-mono"
                                placeholder="config/app.yml"
                                :readonly="!!editing"
                                required
                            />
                            <p v-if="form.errors.file_path" class="error">{{ form.errors.file_path }}</p>
                        </div>
                        <div class="grid gap-2">
                            <Label>Type</Label>
                            <Select v-model="form.type">
                                <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                                <SelectContent>
                                    <SelectItem v-for="(t, key) in types" :key="key" :value="key">{{
                                        t[0]
                                    }}</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>
                    </div>
                    <p class="text-xs text-muted-foreground">{{ types[form.type][2] }}</p>
                    <div v-if="form.type !== 'delete'" class="grid gap-2">
                        <Label for="patch-content">Content</Label>
                        <Textarea
                            id="patch-content"
                            v-model="form.content"
                            rows="16"
                            class="font-mono text-xs"
                            spellcheck="false"
                        />
                        <p v-if="form.errors.content" class="error">{{ form.errors.content }}</p>
                    </div>
                    <Label class="font-normal"><Checkbox v-model="form.enabled" /> Enabled</Label>
                    <DialogFooter>
                        <Button type="button" variant="outline" @click="open = false">Cancel</Button>
                        <Button type="submit" :disabled="form.processing">Save</Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    </Card>
</template>
