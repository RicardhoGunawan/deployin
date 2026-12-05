<script setup lang="ts">
import { GitBranch } from '@lucide/vue';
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

withDefaults(defineProps<{ variant?: 'default' | 'outline'; size?: 'default' | 'sm' }>(), {
    variant: 'default',
    size: 'default',
});

const organization = ref('');
const busy = ref(false);
const failure = ref('');

// GitHub only creates an app from a manifest that the browser posts to it, so this builds that form and sends it.
async function go() {
    busy.value = true;
    failure.value = '';
    const query = new URLSearchParams({
        organization: organization.value,
        return: location.pathname + location.search,
    });
    const response = await fetch(`/github-apps/create?${query}`, { headers: { Accept: 'application/json' } });
    const body = await response.json().catch(() => ({}));
    if (!response.ok) {
        busy.value = false;
        failure.value =
            response.status === 403
                ? 'Only team owners and admins can connect GitHub.'
                : (body.message ?? 'Something went wrong.');
        return;
    }
    const form = document.createElement('form');
    form.method = 'post';
    form.action = body.action;
    const field = document.createElement('input');
    field.type = 'hidden';
    field.name = 'manifest';
    field.value = body.manifest;
    form.append(field);
    document.body.append(form);
    form.submit();
}
</script>

<template>
    <Dialog>
        <DialogTrigger as-child>
            <Button :variant="variant" :size="size" type="button"><GitBranch /> Connect GitHub</Button>
        </DialogTrigger>
        <DialogContent>
            <form class="grid gap-4" @submit.prevent="go">
                <DialogHeader>
                    <DialogTitle>Connect GitHub</DialogTitle>
                    <DialogDescription>
                        GitHub opens and creates a private GitHub App for this team. Confirm it, then choose which
                        repositories it may read. Pushes deploy automatically; there's no token to copy.
                    </DialogDescription>
                </DialogHeader>
                <div class="grid gap-2">
                    <Label for="gh-org">Organization (optional)</Label>
                    <Input id="gh-org" v-model="organization" placeholder="Leave empty for your personal account" />
                    <p class="text-xs text-muted-foreground">
                        For an organization's repositories, enter its name; you need to be an owner of it.
                    </p>
                </div>
                <p v-if="failure" class="error">{{ failure }}</p>
                <DialogFooter>
                    <Button type="submit" :disabled="busy">Continue to GitHub</Button>
                </DialogFooter>
            </form>
        </DialogContent>
    </Dialog>
</template>
