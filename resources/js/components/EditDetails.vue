<script setup lang="ts">
import { PenBox } from '@lucide/vue';
import { useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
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
import { Textarea } from '@/components/ui/textarea';

const props = defineProps<{ url: string; title: string; name: string; description: string | null; hint?: string }>();

const open = ref(false);
const form = useForm({ name: props.name, description: props.description ?? '' });

function start() {
    form.defaults({ name: props.name, description: props.description ?? '' });
    form.reset();
    form.clearErrors();
}
function save() {
    form.transform((d) => ({ ...d, description: d.description || null })).put(props.url, {
        preserveScroll: true,
        onSuccess: () => (open.value = false),
    });
}
</script>

<template>
    <Dialog v-model:open="open" @update:open="(v) => v && start()">
        <DialogTrigger as-child>
            <Button variant="ghost" size="icon" :aria-label="title" :title="title"><PenBox /></Button>
        </DialogTrigger>
        <DialogContent>
            <form class="grid gap-4" @submit.prevent="save">
                <DialogHeader>
                    <DialogTitle>{{ title }}</DialogTitle>
                    <DialogDescription>Update the name and description.</DialogDescription>
                </DialogHeader>
                <div class="grid gap-2">
                    <Label for="details-name">Name</Label>
                    <Input id="details-name" v-model="form.name" required />
                    <p v-if="hint" class="text-xs text-muted-foreground">{{ hint }}</p>
                    <p v-if="form.errors.name" class="error">{{ form.errors.name }}</p>
                </div>
                <div class="grid gap-2">
                    <Label for="details-description">Description</Label>
                    <Textarea id="details-description" v-model="form.description" rows="3" />
                    <p v-if="form.errors.description" class="error">{{ form.errors.description }}</p>
                </div>
                <DialogFooter>
                    <Button type="button" variant="outline" @click="open = false">Cancel</Button>
                    <Button type="submit" :disabled="form.processing">Update</Button>
                </DialogFooter>
            </form>
        </DialogContent>
    </Dialog>
</template>
