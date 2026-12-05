<script setup lang="ts">
import { Trash2 } from '@lucide/vue';
import { router } from '@inertiajs/vue3';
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

const props = defineProps<{ name: string; url: string; label?: string; variant?: 'destructive' | 'ghost' }>();

const open = ref(false);
const typed = ref('');
const processing = ref(false);

function destroy() {
    router.delete(props.url, {
        onStart: () => (processing.value = true),
        onFinish: () => {
            processing.value = false;
            open.value = false;
            typed.value = '';
        },
    });
}
</script>

<template>
    <Dialog v-model:open="open">
        <DialogTrigger as-child>
            <Button
                :variant="variant ?? 'destructive'"
                size="icon"
                :aria-label="label ?? `Delete ${name}`"
                :title="label ?? `Delete ${name}`"
                :class="{ 'text-destructive hover:text-destructive': variant === 'ghost' }"
            >
                <Trash2 />
            </Button>
        </DialogTrigger>
        <DialogContent>
            <form class="grid gap-4" @submit.prevent="destroy">
                <DialogHeader>
                    <DialogTitle>Delete {{ name }}?</DialogTitle>
                    <DialogDescription>
                        This can't be undone. Type <strong class="font-mono text-foreground">{{ name }}</strong> to
                        confirm.
                    </DialogDescription>
                </DialogHeader>
                <Input v-model="typed" aria-label="Name to confirm" autofocus />
                <slot />
                <DialogFooter>
                    <Button type="button" variant="outline" @click="open = false">Cancel</Button>
                    <Button type="submit" variant="destructive" :disabled="typed !== name || processing">Delete</Button>
                </DialogFooter>
            </form>
        </DialogContent>
    </Dialog>
</template>
