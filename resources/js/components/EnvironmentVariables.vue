<script setup lang="ts">
import { SquareTerminal, X } from '@lucide/vue';
import { router, useForm } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';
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
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import type { SharedEnvVar } from '@/types';
import { confirmAction } from '@/lib/confirm';

const props = defineProps<{
    environmentId: string;
    variables: SharedEnvVar[];
    values: Record<number, string>;
    canOperate: boolean;
}>();

const open = ref(false);
const secrets = computed(() => props.variables.filter((v) => v.is_secret));
const text = () =>
    props.variables
        .filter((v) => !v.is_secret)
        .map((v) => `${v.key}=${props.values[v.id] ?? ''}`)
        .join('\n');
const envForm = useForm({ env: text() });
// Another environment, or a save, brings new variables: show them when the dialog opens next.
watch(open, (isOpen) => isOpen && ((envForm.env = text()), envForm.clearErrors()));

const example = 'NODE_ENV=production\nDATABASE_URL=postgresql://localhost:5432/mydb\nAPI_KEY=your-api-key-here';
const reference = '${{environment.API_URL}}';
function save() {
    envForm.put(`/environments/${props.environmentId}/shared-env`, {
        preserveScroll: true,
        onSuccess: () => (open.value = false),
    });
}
async function removeSecret(v: SharedEnvVar) {
    if (
        await confirmAction({
            title: `Delete ${v.key}?`,
            description: 'Services that use it get the change on their next deploy.',
            confirm: 'Delete',
            destructive: true,
        })
    )
        router.delete(`/shared-env-vars/${v.id}`, { preserveScroll: true });
}
</script>

<template>
    <Dialog v-model:open="open">
        <DialogTrigger as-child>
            <Button variant="ghost" size="icon" aria-label="Environment variables" title="Environment variables">
                <SquareTerminal class="size-5 text-muted-foreground" />
            </Button>
        </DialogTrigger>
        <DialogContent class="sm:max-w-3xl">
            <form class="grid gap-4" @submit.prevent="save">
                <DialogHeader>
                    <DialogTitle>Environment Variables</DialogTitle>
                    <DialogDescription>
                        Update the environment variables that are accessible to all services in this environment.
                    </DialogDescription>
                </DialogHeader>
                <Alert>
                    <AlertDescription>
                        <span>
                            Every service here gets these, and a service's own variable with the same key wins.
                            Reference one in a service's variables as
                            <code class="font-mono">API_URL={{ reference }}</code>.
                        </span>
                    </AlertDescription>
                </Alert>
                <div class="grid gap-2">
                    <Label for="environment-env">Environment variables</Label>
                    <Textarea
                        id="environment-env"
                        v-model="envForm.env"
                        :readonly="!canOperate"
                        spellcheck="false"
                        class="h-80 font-mono text-sm"
                        :placeholder="example"
                    />
                    <p v-if="envForm.errors.env" class="error">{{ envForm.errors.env }}</p>
                </div>
                <div v-if="secrets.length" class="grid gap-2">
                    <Label>Secrets (hidden)</Label>
                    <div class="flex flex-wrap gap-2">
                        <Badge v-for="v in secrets" :key="v.id" variant="secondary" class="gap-1 font-mono">
                            {{ v.key }}
                            <button
                                v-if="canOperate"
                                type="button"
                                :aria-label="`Delete ${v.key}`"
                                class="rounded-sm hover:text-destructive"
                                @click="removeSecret(v)"
                            >
                                <X class="size-3" />
                            </button>
                        </Badge>
                    </div>
                    <p class="text-xs text-muted-foreground">Write a line with the same key above to replace one.</p>
                </div>
                <DialogFooter v-if="canOperate">
                    <Button type="submit" :disabled="envForm.processing">Update</Button>
                </DialogFooter>
            </form>
        </DialogContent>
    </Dialog>
</template>
