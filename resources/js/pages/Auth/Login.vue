<script setup lang="ts">
import { Head, useForm } from '@inertiajs/vue3';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import GuestLayout from '@/layouts/GuestLayout.vue';

const form = useForm({ email: '', password: '', remember: false });

function submit() {
    form.post('/login', { onFinish: () => form.reset('password') });
}
</script>

<template>
    <Head title="Log in" />
    <GuestLayout title="Sign in" description="Enter your email and password to sign in">
        <form class="grid gap-4" @submit.prevent="submit">
            <div class="grid gap-2">
                <Label for="email">Email</Label>
                <Input id="email" v-model="form.email" type="email" autocomplete="username" required autofocus />
                <p v-if="form.errors.email" class="error">{{ form.errors.email }}</p>
            </div>
            <div class="grid gap-2">
                <Label for="password">Password</Label>
                <Input id="password" v-model="form.password" type="password" autocomplete="current-password" required />
                <p v-if="form.errors.password" class="error">{{ form.errors.password }}</p>
            </div>
            <Label class="font-normal"><Checkbox v-model="form.remember" /> Remember me</Label>
            <Button type="submit" class="w-full" :disabled="form.processing">Log in</Button>
        </form>
    </GuestLayout>
</template>
