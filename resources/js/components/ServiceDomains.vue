<script setup lang="ts">
import { Dices, ExternalLink, Globe, PenBox, Server, Trash2 } from '@lucide/vue';
import { router, useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
import EmptyState from '@/components/EmptyState.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import type { Domain, Service } from '@/types';
import { confirmAction } from '@/lib/confirm';

const props = defineProps<{
    service: Service;
    composeServices?: string[];
    canOperate: boolean;
}>();

const opts = { preserveScroll: true, preserveState: true };
const blank = () => ({
    host: '',
    port: '' as number | string,
    path_prefix: '/',
    internal_path: '/',
    strip_path: false,
    https_enabled: false,
    certificate_type: 'letsencrypt' as Domain['certificate_type'],
    www_redirect: false,
    compose_service: '',
});
const form = useForm(blank());
const editing = ref<Domain | null>(null);
const open = ref(false);

function edit(d: Domain | null) {
    editing.value = d;
    form.defaults(
        d
            ? {
                  ...blank(),
                  ...d,
                  port: d.port ?? '',
                  compose_service: d.compose_service ?? '',
              }
            : blank(),
    );
    form.reset();
    form.clearErrors();
    open.value = true;
}
function save() {
    const request = form.transform((d) => ({
        ...d,
        port: d.port === '' ? null : Number(d.port),
        compose_service: d.compose_service || null,
    }));
    const done = { ...opts, onSuccess: () => (open.value = false) };
    if (editing.value) request.put(`/domains/${editing.value.id}`, done);
    else request.post(`/services/${props.service.id}/domains`, done);
}
async function remove(d: Domain) {
    if (
        await confirmAction({
            title: `Delete the domain ${d.host}?`,
            description: 'It stops routing to this service after the next deploy.',
            confirm: 'Delete',
            destructive: true,
        })
    )
        router.delete(`/domains/${d.id}`, opts);
}

// The server suggests <name>-<random>-<ip>.sslip.io, like Dokploy, looking up the IP itself when it must.
const generating = ref(false);
const generateError = ref('');
async function generate() {
    generating.value = true;
    generateError.value = '';
    try {
        const response = await fetch(`/services/${props.service.id}/generated-domain`, {
            headers: { Accept: 'application/json' },
        });
        const body = await response.json();
        if (response.ok) form.host = body.host;
        else generateError.value = body.error ?? 'The domain could not be generated.';
    } catch {
        generateError.value = 'The domain could not be generated.';
    } finally {
        generating.value = false;
    }
}

type DNSCheck = { addresses: string[] | null; expected: string[] | null; ok: boolean; error?: string };
const dns = ref<Record<string, DNSCheck>>({});
async function checkDNS(id: string) {
    const response = await fetch(`/domains/${id}/dns`, { headers: { Accept: 'application/json' } });
    if (response.ok) dns.value = { ...dns.value, [id]: await response.json() };
}
function dnsSummary(check: DNSCheck) {
    if (check.error) return check.error;
    const found = (check.addresses ?? []).join(', ');
    if (check.ok) return `Points here (${found}).`;
    if (!check.expected?.length) return `Resolves to ${found}; set this server's public IP in Settings to compare.`;
    return `Resolves to ${found}, expected ${check.expected.join(', ')}.`;
}
const url = (d: Domain) => `${d.https_enabled ? 'https' : 'http'}://${d.host}${d.path_prefix}`;
</script>

<template>
    <Card>
        <CardHeader>
            <CardTitle class="text-xl">Domains</CardTitle>
            <CardDescription>Domains are used to access to the application</CardDescription>
            <CardAction v-if="canOperate && service.domains?.length">
                <Button @click="edit(null)"><Globe /> Add Domain</Button>
            </CardAction>
        </CardHeader>
        <CardContent>
            <EmptyState
                v-if="!service.domains?.length"
                :icon="Globe"
                text="To access the application it is required to set at least 1 domain"
            >
                <Button v-if="canOperate" @click="edit(null)"><Globe /> Add Domain</Button>
            </EmptyState>
            <div v-else class="grid min-h-[40vh] w-full grid-cols-1 content-start gap-4 xl:grid-cols-2">
                <Card
                    v-for="d in service.domains"
                    :key="d.id"
                    class="h-fit bg-transparent transition-all hover:shadow-md"
                >
                    <CardContent class="flex flex-col gap-4">
                        <div class="flex flex-wrap items-center justify-between gap-y-2">
                            <Badge v-if="d.compose_service" variant="outline"><Server /> {{ d.compose_service }}</Badge>
                            <div class="ml-auto flex flex-wrap gap-2">
                                <Button
                                    v-if="!d.host.endsWith('sslip.io')"
                                    variant="outline"
                                    size="sm"
                                    @click="checkDNS(d.id)"
                                    >Validate DNS</Button
                                >
                                <template v-if="canOperate">
                                    <Button variant="ghost" size="icon" aria-label="Edit domain" @click="edit(d)">
                                        <PenBox class="size-3.5" />
                                    </Button>
                                    <Button variant="ghost" size="icon" aria-label="Delete domain" @click="remove(d)">
                                        <Trash2 class="hover:text-destructive" />
                                    </Button>
                                </template>
                            </div>
                        </div>
                        <a
                            :href="url(d)"
                            target="_blank"
                            rel="noopener"
                            class="flex items-center gap-2 font-medium break-all hover:underline"
                        >
                            {{ d.host }} <ExternalLink class="size-4 shrink-0" />
                        </a>
                        <div class="flex flex-wrap gap-2">
                            <Badge variant="secondary">Path: {{ d.path_prefix || '/' }}</Badge>
                            <Badge v-if="d.internal_path && d.internal_path !== '/'" variant="secondary"
                                >Internal: {{ d.internal_path }}</Badge
                            >
                            <Badge v-if="d.strip_path" variant="secondary">Strip path</Badge>
                            <Badge variant="secondary">Port: {{ d.port ?? service.internal_port }}</Badge>
                            <Badge :variant="d.https_enabled ? 'outline' : 'secondary'">{{
                                d.https_enabled ? 'HTTPS' : 'HTTP'
                            }}</Badge>
                            <Badge v-if="d.https_enabled" variant="outline">Cert: {{ d.certificate_type }}</Badge>
                            <Badge v-if="d.www_redirect" variant="outline">www redirect</Badge>
                        </div>
                        <p
                            v-if="dns[d.id]"
                            class="text-xs"
                            :class="dns[d.id].ok ? 'text-emerald-600 dark:text-emerald-400' : 'text-destructive'"
                        >
                            {{ dnsSummary(dns[d.id]) }}
                        </p>
                    </CardContent>
                </Card>
            </div>
        </CardContent>

        <Dialog v-model:open="open">
            <DialogContent class="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
                <form class="grid gap-4" @submit.prevent="save">
                    <DialogHeader>
                        <DialogTitle>Domain</DialogTitle>
                        <DialogDescription>{{
                            editing ? 'Edit the domain' : 'In this section you can add domains'
                        }}</DialogDescription>
                    </DialogHeader>

                    <div v-if="composeServices" class="grid gap-2">
                        <Label>Service Name</Label>
                        <Select v-model="form.compose_service">
                            <SelectTrigger class="w-full"
                                ><SelectValue placeholder="Select a service name"
                            /></SelectTrigger>
                            <SelectContent>
                                <SelectItem v-for="name in composeServices" :key="name" :value="name">{{
                                    name
                                }}</SelectItem>
                            </SelectContent>
                        </Select>
                        <p v-if="form.errors.compose_service" class="error">{{ form.errors.compose_service }}</p>
                    </div>

                    <div class="grid gap-2">
                        <Label for="domain-host">Host</Label>
                        <div class="flex gap-2">
                            <Input id="domain-host" v-model="form.host" placeholder="api.example.com" required />
                            <Button
                                type="button"
                                variant="secondary"
                                size="icon"
                                title="Generate sslip.io domain"
                                aria-label="Generate sslip.io domain"
                                :disabled="generating"
                                @click="generate"
                            >
                                <Dices />
                            </Button>
                        </div>
                        <p v-if="form.errors.host" class="error">{{ form.errors.host }}</p>
                        <p v-if="generateError" class="error">{{ generateError }}</p>
                    </div>

                    <div class="grid gap-2">
                        <Label for="domain-path">Path</Label>
                        <Input id="domain-path" v-model="form.path_prefix" class="font-mono" placeholder="/" />
                        <p v-if="form.errors.path_prefix" class="error">{{ form.errors.path_prefix }}</p>
                    </div>

                    <div class="grid gap-2">
                        <Label for="domain-internal">Internal Path</Label>
                        <p class="text-[0.8rem] text-muted-foreground">
                            The path where your application expects to receive requests internally (defaults to "/")
                        </p>
                        <Input id="domain-internal" v-model="form.internal_path" class="font-mono" placeholder="/" />
                        <p v-if="form.errors.internal_path" class="error">{{ form.errors.internal_path }}</p>
                    </div>

                    <div class="flex items-center justify-between gap-4 rounded-lg border p-3 shadow-sm">
                        <div class="space-y-0.5">
                            <Label for="domain-strip">Strip Path</Label>
                            <p class="text-[0.8rem] text-muted-foreground">
                                Remove the external path from the request before forwarding to the application
                            </p>
                            <p v-if="form.errors.strip_path" class="error">{{ form.errors.strip_path }}</p>
                        </div>
                        <Switch id="domain-strip" v-model="form.strip_path" />
                    </div>

                    <div class="grid gap-2">
                        <Label for="domain-port">Container Port</Label>
                        <p class="text-[0.8rem] text-muted-foreground">
                            The port where your application is running inside the container (default:
                            {{ service.internal_port ?? 'none' }})
                        </p>
                        <Input
                            id="domain-port"
                            v-model="form.port"
                            type="number"
                            :placeholder="String(service.internal_port ?? '3000')"
                        />
                        <p v-if="form.errors.port" class="error">{{ form.errors.port }}</p>
                    </div>

                    <div class="flex items-center justify-between gap-4 rounded-lg border p-3 shadow-sm">
                        <div class="space-y-0.5">
                            <Label for="domain-https">HTTPS</Label>
                            <p class="text-[0.8rem] text-muted-foreground">Automatically provision SSL Certificate.</p>
                        </div>
                        <Switch id="domain-https" v-model="form.https_enabled" />
                    </div>

                    <div v-if="form.https_enabled" class="grid gap-2">
                        <Label>Certificate Provider</Label>
                        <Select v-model="form.certificate_type">
                            <SelectTrigger class="w-full"><SelectValue /></SelectTrigger>
                            <SelectContent>
                                <SelectItem value="none">None</SelectItem>
                                <SelectItem value="letsencrypt">Let's Encrypt</SelectItem>
                            </SelectContent>
                        </Select>
                        <p class="text-[0.8rem] text-muted-foreground">
                            <strong>None</strong> serves TLS using any certificate Traefik already has.
                            <strong>Let's Encrypt</strong> auto-provisions a free certificate; the domain must point at
                            this server.
                        </p>
                        <p v-if="form.errors.certificate_type" class="error">{{ form.errors.certificate_type }}</p>
                    </div>

                    <div
                        v-if="!form.host.startsWith('www.')"
                        class="flex items-center justify-between gap-4 rounded-lg border p-3 shadow-sm"
                    >
                        <div class="space-y-0.5">
                            <Label for="domain-www">Redirect www</Label>
                            <p class="text-[0.8rem] text-muted-foreground">Send www.{{ form.host || 'host' }} here.</p>
                        </div>
                        <Switch id="domain-www" v-model="form.www_redirect" />
                    </div>

                    <DialogFooter>
                        <Button type="submit" :disabled="form.processing">{{ editing ? 'Update' : 'Create' }}</Button>
                    </DialogFooter>
                </form>
            </DialogContent>
        </Dialog>
    </Card>
</template>
