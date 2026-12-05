<script setup lang="ts">
import { Head, useForm } from '@inertiajs/vue3';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import GuestLayout from '@/layouts/GuestLayout.vue';

const form = useForm({
    name: '',
    email: '',
    password: '',
    password_confirmation: '',
    team_name: '',
    base_domain: '',
    acme_email: '',
});
</script>

<template>
    <Head title="Setup" />
    <GuestLayout
        title="Set up your platform"
        description="Create the first admin account. Public sign-up stays closed after this."
    >
        <form class="grid gap-4" @submit.prevent="form.post('/setup')">
            <div class="grid gap-2">
                <Label for="name">Name</Label>
                <Input id="name" v-model="form.name" autocomplete="name" required />
                <p v-if="form.errors.name" class="error">{{ form.errors.name }}</p>
            </div>
            <div class="grid gap-2">
                <Label for="email">Email</Label>
                <Input id="email" v-model="form.email" type="email" autocomplete="email" required />
                <p v-if="form.errors.email" class="error">{{ form.errors.email }}</p>
            </div>
            <div class="grid gap-2">
                <Label for="password">Password (12+ characters)</Label>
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
            <div class="grid gap-2">
                <Label for="team_name">Team name</Label>
                <Input id="team_name" v-model="form.team_name" required />
                <p v-if="form.errors.team_name" class="error">{{ form.errors.team_name }}</p>
            </div>
            <div class="grid gap-2">
                <Label for="base_domain">Base domain (optional)</Label>
                <Input id="base_domain" v-model="form.base_domain" placeholder="apps.example.com" />
                <p v-if="form.errors.base_domain" class="error">{{ form.errors.base_domain }}</p>
            </div>
            <div class="grid gap-2">
                <Label for="acme_email">Email for Let's Encrypt certificates (optional)</Label>
                <Input id="acme_email" v-model="form.acme_email" type="email" />
                <p v-if="form.errors.acme_email" class="error">{{ form.errors.acme_email }}</p>
            </div>
            <Button type="submit" class="w-full" :disabled="form.processing">Create admin</Button>
        </form>
    </GuestLayout>
</template>
