<script setup lang="ts">
import { Head, useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import GuestLayout from '@/layouts/GuestLayout.vue';

const recovery = ref(false);
const form = useForm({ code: '', recovery_code: '' });

function submit() {
    form.transform((data) => (recovery.value ? { recovery_code: data.recovery_code } : { code: data.code })).post(
        '/two-factor-challenge',
        {
            onFinish: () => form.reset(),
        },
    );
}
</script>

<template>
    <Head title="Two-factor login" />
    <GuestLayout
        title="Two-factor authentication"
        description="Enter the code from your authenticator app, or a recovery code."
    >
        <form class="grid gap-4" @submit.prevent="submit">
            <div v-if="!recovery" class="grid gap-2">
                <Label for="code">Code from your authenticator app</Label>
                <Input
                    id="code"
                    v-model="form.code"
                    inputmode="numeric"
                    autocomplete="one-time-code"
                    autofocus
                    required
                />
                <p v-if="form.errors.code" class="error">{{ form.errors.code }}</p>
            </div>
            <div v-else class="grid gap-2">
                <Label for="recovery_code">Recovery code</Label>
                <Input id="recovery_code" v-model="form.recovery_code" class="font-mono" autocomplete="off" required />
                <p v-if="form.errors.recovery_code" class="error">{{ form.errors.recovery_code }}</p>
            </div>
            <Button type="submit" class="w-full" :disabled="form.processing">Log in</Button>
            <Button type="button" variant="link" class="h-auto p-0" @click="recovery = !recovery">
                {{ recovery ? 'Use an authenticator code' : 'Use a recovery code' }}
            </Button>
        </form>
    </GuestLayout>
</template>
