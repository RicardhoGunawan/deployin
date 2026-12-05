<script setup lang="ts">
import { Head, router, useForm, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import { KeyRound, ShieldCheck, Trash2, User } from '@lucide/vue';
import EmptyState from '@/components/EmptyState.vue';
import Panel from '@/components/Panel.vue';
import PanelItem from '@/components/PanelItem.vue';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import AppLayout from '@/layouts/AppLayout.vue';
import type { APIToken, SharedProps } from '@/types';
import { confirmThen } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
defineProps<{
    twoFactor: { enabled: boolean; setup?: { secret: string; uri: string } };
    tokens: APIToken[];
}>();

const page = usePage<SharedProps>();
const user = computed(() => page.props.auth.user);
const flash = computed(() => (page.flash ?? {}) as { recoveryCodes?: string[]; apiToken?: string });

const passwordForm = useForm({ current_password: '', password: '', password_confirmation: '' });
const confirmForm = useForm({ code: '' });
const disableForm = useForm({ password: '' });
const tokenForm = useForm({ name: '', expires_in_days: 90 as number | undefined });

function changePassword() {
    passwordForm.put('/account/password', { preserveScroll: true, onFinish: () => passwordForm.reset() });
}
</script>

<template>
    <Head title="Profile" />
    <div class="flex flex-col gap-4">
        <Panel title="Account" description="Change the details of your profile here." :icon="User">
            <div class="grid gap-1 text-sm">
                <span class="font-medium">{{ user?.name }}</span>
                <span class="text-muted-foreground">{{ user?.email }}</span>
            </div>
            <form class="grid gap-4 md:grid-cols-3" @submit.prevent="changePassword">
                <div class="grid gap-2">
                    <Label for="current_password">Current password</Label>
                    <Input
                        id="current_password"
                        v-model="passwordForm.current_password"
                        type="password"
                        autocomplete="current-password"
                        required
                    />
                    <p v-if="passwordForm.errors.current_password" class="error">
                        {{ passwordForm.errors.current_password }}
                    </p>
                </div>
                <div class="grid gap-2">
                    <Label for="password">New password</Label>
                    <Input
                        id="password"
                        v-model="passwordForm.password"
                        type="password"
                        autocomplete="new-password"
                        required
                    />
                    <p v-if="passwordForm.errors.password" class="error">{{ passwordForm.errors.password }}</p>
                </div>
                <div class="grid gap-2">
                    <Label for="password_confirmation">Confirm new password</Label>
                    <Input
                        id="password_confirmation"
                        v-model="passwordForm.password_confirmation"
                        type="password"
                        autocomplete="new-password"
                        required
                    />
                </div>
                <div class="flex justify-end md:col-span-3">
                    <Button type="submit" :disabled="passwordForm.processing">Save</Button>
                </div>
            </form>
        </Panel>

        <Panel
            title="Two-factor authentication"
            description="Ask for a code from your authenticator app when you log in."
            :icon="ShieldCheck"
        >
            <template #actions>
                <Badge :variant="twoFactor.enabled ? 'default' : 'secondary'">{{
                    twoFactor.enabled ? 'Enabled' : 'Disabled'
                }}</Badge>
            </template>
            <Alert v-if="flash.recoveryCodes">
                <AlertDescription>
                    Save these recovery codes somewhere safe. Each works once, and they're shown only now:
                    <ul class="mt-2 grid grid-cols-2 gap-1 font-mono text-foreground">
                        <li v-for="c in flash.recoveryCodes" :key="c">{{ c }}</li>
                    </ul>
                </AlertDescription>
            </Alert>

            <form
                v-if="twoFactor.enabled"
                class="flex flex-wrap items-end gap-3"
                @submit.prevent="
                    disableForm.delete('/account/two-factor', {
                        preserveScroll: true,
                        onFinish: () => disableForm.reset(),
                    })
                "
            >
                <div class="grid gap-2">
                    <Label for="disable-password">Password</Label>
                    <Input
                        id="disable-password"
                        v-model="disableForm.password"
                        type="password"
                        autocomplete="current-password"
                        required
                    />
                    <p v-if="disableForm.errors.password" class="error">{{ disableForm.errors.password }}</p>
                </div>
                <Button type="submit" variant="destructive" :disabled="disableForm.processing">Turn off</Button>
            </form>
            <template v-else-if="twoFactor.setup">
                <p class="text-sm">
                    Add this key to your authenticator app (Google Authenticator, 1Password, Authy…), then enter the
                    code it shows.
                </p>
                <code class="block rounded-md border bg-muted p-3 font-mono text-sm break-all">{{
                    twoFactor.setup.secret
                }}</code>
                <p class="text-xs break-all text-muted-foreground">
                    Or open on your phone:
                    <a :href="twoFactor.setup.uri" class="underline">{{ twoFactor.setup.uri }}</a>
                </p>
                <form
                    class="flex flex-wrap items-end gap-3"
                    @submit.prevent="
                        confirmForm.put('/account/two-factor', {
                            preserveScroll: true,
                            onFinish: () => confirmForm.reset(),
                        })
                    "
                >
                    <div class="grid gap-2">
                        <Label for="confirm-code">Code</Label>
                        <Input
                            id="confirm-code"
                            v-model="confirmForm.code"
                            inputmode="numeric"
                            autocomplete="one-time-code"
                            required
                        />
                        <p v-if="confirmForm.errors.code" class="error">{{ confirmForm.errors.code }}</p>
                    </div>
                    <Button type="submit" :disabled="confirmForm.processing">Confirm</Button>
                </form>
            </template>
            <div v-else>
                <Button @click="router.post('/account/two-factor', {}, { preserveScroll: true })">Set up</Button>
            </div>
        </Panel>

        <Panel
            title="API tokens"
            description="Tokens let scripts and CI use the API as you, within one team."
            :icon="KeyRound"
        >
            <Alert v-if="flash.apiToken">
                <AlertDescription>
                    Copy this token now; it won't be shown again:
                    <code class="mt-1 block font-mono break-all text-foreground">{{ flash.apiToken }}</code>
                </AlertDescription>
            </Alert>
            <EmptyState v-if="tokens.length === 0" :icon="KeyRound" text="No API tokens yet." />
            <PanelItem v-for="t in tokens" :key="t.id">
                <span class="text-sm font-medium">{{ t.name }}</span>
                <p class="mt-1 text-xs text-muted-foreground">
                    {{ t.team?.name }} · last used
                    {{ t.last_used_at ? new Date(t.last_used_at).toLocaleString() : 'never' }} ·
                    {{ t.expires_at ? `expires ${new Date(t.expires_at).toLocaleDateString()}` : 'never expires' }}
                </p>
                <template #actions>
                    <Button
                        variant="ghost"
                        size="icon"
                        aria-label="Revoke"
                        @click="
                            confirmThen(
                                {
                                    title: `Revoke the token ${t.name}?`,
                                    description: 'Anything using it stops working right away.',
                                    confirm: 'Revoke',
                                    destructive: true,
                                },
                                () => router.delete(`/api-tokens/${t.id}`, { preserveScroll: true }),
                            )
                        "
                    >
                        <Trash2 class="text-destructive" />
                    </Button>
                </template>
            </PanelItem>
            <form
                class="grid gap-4 md:grid-cols-[1fr_14rem_auto] md:items-end"
                @submit.prevent="
                    tokenForm.post('/api-tokens', { preserveScroll: true, onSuccess: () => tokenForm.reset() })
                "
            >
                <div class="grid gap-2">
                    <Label for="token-name">Name</Label>
                    <Input id="token-name" v-model="tokenForm.name" placeholder="CI" required />
                    <p v-if="tokenForm.errors.name" class="error">{{ tokenForm.errors.name }}</p>
                </div>
                <div class="grid gap-2">
                    <Label for="token-expiry">Expires in days (empty = never)</Label>
                    <Input
                        id="token-expiry"
                        v-model.number="tokenForm.expires_in_days"
                        type="number"
                        min="1"
                        max="365"
                    />
                    <p v-if="tokenForm.errors.expires_in_days" class="error">{{ tokenForm.errors.expires_in_days }}</p>
                </div>
                <Button type="submit" :disabled="tokenForm.processing">Create token</Button>
            </form>
        </Panel>
    </div>
</template>
