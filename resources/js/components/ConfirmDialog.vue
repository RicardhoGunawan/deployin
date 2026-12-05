<script setup lang="ts">
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { confirmState } from '@/lib/confirm';

function answer(ok: boolean) {
    confirmState.open = false;
    confirmState.resolve(ok);
    confirmState.resolve = () => {};
}
</script>

<template>
    <Dialog :open="confirmState.open" @update:open="(open) => !open && answer(false)">
        <DialogContent class="sm:max-w-md">
            <DialogHeader>
                <DialogTitle>{{ confirmState.options.title }}</DialogTitle>
                <DialogDescription v-if="confirmState.options.description">{{
                    confirmState.options.description
                }}</DialogDescription>
            </DialogHeader>
            <DialogFooter>
                <Button variant="outline" @click="answer(false)">Cancel</Button>
                <Button
                    :variant="confirmState.options.destructive ? 'destructive' : 'default'"
                    autofocus
                    @click="answer(true)"
                    >{{ confirmState.options.confirm ?? 'Confirm' }}</Button
                >
            </DialogFooter>
        </DialogContent>
    </Dialog>
</template>
