<script setup lang="ts">
import { Head, router, useForm, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import { CircleArrowUp, Globe, LockKeyhole, RotateCw, Server } from '@lucide/vue';
import Panel from '@/components/Panel.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import AppLayout from '@/layouts/AppLayout.vue';
import type { SharedProps } from '@/types';
import { confirmAction } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
const props = defineProps<{
    baseDomain: string;
    acmeEmail: string;
    publicIP: string;
    detectedIP: string;
    hasCloudflareToken: boolean;
    version: string;
    latestVersion: string;
    update: boolean;
}>();

const page = usePage<SharedProps>();
const errors = computed(() => page.props.errors as Record<string, string>);
const form = useForm({
    base_domain: props.baseDomain,
    acme_email: props.acmeEmail,
    public_ip: props.publicIP,
    cloudflare_token: '',
    remove_token: false,
});

function save() {
    form.transform((d) => ({ ...d, cloudflare_token: d.cloudflare_token || null })).put('/settings', {
        onSuccess: () => form.reset('cloudflare_token', 'remove_token'),
    });
}
async function restartProxy() {
    if (
        await confirmAction({
            title: 'Restart the proxy now?',
            description: 'Every site on this server is unreachable for a few seconds.',
            confirm: 'Restart',
        })
    ) {
        router.post('/proxy');
    }
}
async function updatePanel() {
    if (
        await confirmAction({
            title: `Update Deployin to ${props.latestVersion}?`,
            description:
                'The panel downloads the new version and restarts, so it is unreachable for a minute or two. Your apps keep running.',
            confirm: 'Update',
        })
    ) {
        router.post('/panel-update');
    }
}
</script>

<template>
    <Head title="Web Server" />
    <div class="flex flex-col gap-4">
        <Panel title="Server Domain" description="Domains and certificates of the apps on this server." :icon="Globe">
            <form class="grid items-start gap-4 md:grid-cols-2" @submit.prevent="save">
                <div class="grid gap-2">
                    <Label for="base-domain">Base domain</Label>
                    <Input id="base-domain" v-model="form.base_domain" placeholder="apps.example.com" />
                    <p class="text-xs text-muted-foreground">
                        Templates and PR previews get &lt;name&gt;.{{ form.base_domain || 'base domain' }}.
                    </p>
                    <p v-if="form.errors.base_domain" class="error">{{ form.errors.base_domain }}</p>
                </div>
                <div class="grid gap-2">
                    <Label for="acme-email">Let's Encrypt email (optional)</Label>
                    <Input id="acme-email" v-model="form.acme_email" type="email" />
                    <p v-if="form.errors.acme_email" class="error">{{ form.errors.acme_email }}</p>
                </div>
                <div class="grid gap-2">
                    <Label for="public-ip">Public IP of this server</Label>
                    <Input
                        id="public-ip"
                        v-model="form.public_ip"
                        class="font-mono"
                        :placeholder="detectedIP || '203.0.113.10'"
                    />
                    <p class="text-xs text-muted-foreground">
                        <template v-if="detectedIP"
                            >Detected automatically: <code class="font-mono">{{ detectedIP }}</code>. Fill this in only
                            if the server is reached at a different address.</template
                        >
                        <template v-else>Not detected yet; it's looked up from the server within a minute.</template>
                        Used for generated sslip.io domains and by "Validate DNS".
                    </p>
                    <p v-if="form.errors.public_ip" class="error">{{ form.errors.public_ip }}</p>
                </div>
                <div class="flex justify-end md:col-span-2">
                    <Button type="submit" :disabled="form.processing">Save</Button>
                </div>
            </form>
        </Panel>

        <Panel
            title="Wildcard certificate"
            description="One *.base-domain certificate shared by every subdomain, through Cloudflare's DNS challenge."
            :icon="LockKeyhole"
        >
            <template #actions>
                <Badge :variant="hasCloudflareToken ? 'default' : 'secondary'">
                    {{ hasCloudflareToken ? 'Token set' : 'Not set' }}
                </Badge>
            </template>
            <form class="grid gap-4" @submit.prevent="save">
                <p class="text-sm text-muted-foreground">
                    Create a Cloudflare API token with Zone → DNS → Edit for the base domain's zone, and point a
                    wildcard DNS record at this server first.
                </p>
                <div class="grid gap-2 md:max-w-md">
                    <Label for="cf-token">{{ hasCloudflareToken ? 'Replace token' : 'Cloudflare API token' }}</Label>
                    <Input
                        id="cf-token"
                        v-model="form.cloudflare_token"
                        type="password"
                        autocomplete="off"
                        class="font-mono"
                    />
                    <p v-if="form.errors.cloudflare_token" class="error">{{ form.errors.cloudflare_token }}</p>
                </div>
                <Label v-if="hasCloudflareToken" class="font-normal">
                    <Checkbox v-model="form.remove_token" /> Remove the token (back to one certificate per domain)
                </Label>
                <div class="flex justify-end">
                    <Button type="submit" :disabled="form.processing">Save</Button>
                </div>
            </form>
        </Panel>

        <Panel title="Web Server" description="Reload the proxy that routes traffic to your apps." :icon="Server">
            <div class="flex flex-wrap items-center justify-between gap-4 rounded-lg border p-4">
                <div>
                    <p class="text-sm font-medium">Traefik</p>
                    <p class="text-sm text-muted-foreground">
                        Restart it with the settings above. Sites are down for a few seconds.
                    </p>
                    <p v-if="errors.proxy" class="error">{{ errors.proxy }}</p>
                </div>
                <Button variant="outline" @click="restartProxy"><RotateCw /> Restart proxy</Button>
            </div>
        </Panel>

        <Panel title="Deployin" description="The version of this panel." :icon="CircleArrowUp">
            <div class="flex flex-wrap items-center justify-between gap-4 rounded-lg border p-4">
                <div>
                    <p class="text-sm font-medium">
                        Version <span class="font-mono">{{ version }}</span>
                        <Badge v-if="update" class="ml-2">{{ latestVersion }} available</Badge>
                    </p>
                    <p class="text-sm text-muted-foreground">
                        {{
                            update
                                ? 'A new version is out. Updating restarts the panel; your apps keep running.'
                                : 'You are up to date. New versions are checked every hour.'
                        }}
                    </p>
                    <p v-if="errors.update" class="error">{{ errors.update }}</p>
                </div>
                <Button v-if="update" @click="updatePanel"><CircleArrowUp /> Update</Button>
            </div>
        </Panel>
    </div>
</template>
