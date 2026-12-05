<script setup lang="ts">
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import GuestLayout from '@/layouts/GuestLayout.vue';
import type { SharedProps } from '@/types';

defineProps<{ team: string; email: string; role: string; hasAccount: boolean }>();

const page = usePage<SharedProps>();
const user = computed(() => page.props.auth.user);
const form = useForm({ name: '', password: '', password_confirmation: '' });
const emailError = computed(() => (page.props.errors as Record<string, string>).email);

function accept() {
    form.post(page.url, { onFinish: () => form.reset('password', 'password_confirmation') });
}
</script>

<template>
    <Head title="Invitation" />
    <GuestLayout :title="`Join ${team}`" :description="`You're invited as ${role} (${email}).`">
        <p v-if="emailError" class="error mb-4">{{ emailError }}</p>

        <form v-if="user" @submit.prevent="accept">
            <Button type="submit" class="w-full" :disabled="form.processing">Accept invitation</Button>
        </form>
        <p v-else-if="hasAccount" class="text-sm">
            You already have an account. <Link href="/login" class="underline">Log in</Link>, then open this link again.
        </p>
        <form v-else class="grid gap-4" @submit.prevent="accept">
            <div class="grid gap-2">
                <Label for="name">Your name</Label>
                <Input id="name" v-model="form.name" autocomplete="name" required />
                <p v-if="form.errors.name" class="error">{{ form.errors.name }}</p>
            </div>
            <div class="grid gap-2">
                <Label for="password">Password (at least 12 characters)</Label>
                <Input id="password" v-model="form.password" type="password" autocomplete="new-password" required />
                <p v-if="form.errors.password" class="error">{{ form.errors.password }}</p>
            </div>
            <div class="grid gap-2">
                <Label for="password_confirmation">Confirm password</Label>
                <Input
                    id="password_confirmation"
                    v-model="form.password_confirmation"
                    type="password"
                    autocomplete="new-password"
                    required
                />
            </div>
            <Button type="submit" class="w-full" :disabled="form.processing">Create account and join</Button>
        </form>
    </GuestLayout>
</template>
