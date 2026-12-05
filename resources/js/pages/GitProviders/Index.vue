<script setup lang="ts">
import { GitBranch, Trash2 } from '@lucide/vue';
import { Head, router, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import ConnectGitHub from '@/components/ConnectGitHub.vue';
import EmptyState from '@/components/EmptyState.vue';
import Panel from '@/components/Panel.vue';
import PanelItem from '@/components/PanelItem.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import AppLayout from '@/layouts/AppLayout.vue';
import type { GitProvider, SharedProps } from '@/types';
import { confirmAction } from '@/lib/confirm';

defineOptions({ layout: AppLayout });
defineProps<{ providers: GitProvider[]; canManage: boolean }>();

const page = usePage<SharedProps>();
const errors = computed(() => page.props.errors as Record<string, string>);

async function remove(provider: GitProvider) {
    if (
        await confirmAction({
            title: `Disconnect ${provider.name}?`,
            description: 'Services building from it stop deploying on push.',
            confirm: 'Disconnect',
            destructive: true,
        })
    )
        router.delete(`/git-providers/${provider.id}`);
}
</script>

<template>
    <Head title="Git" />
    <Panel
        title="Git"
        description="Connect GitHub to pick repositories and branches; pushes then deploy automatically."
        :icon="GitBranch"
    >
        <template v-if="canManage" #actions>
            <ConnectGitHub />
        </template>

        <p v-if="errors.provider" class="error">{{ errors.provider }}</p>
        <EmptyState v-if="providers.length === 0" :icon="GitBranch" text="No GitHub account connected yet." />
        <PanelItem v-for="provider in providers" :key="provider.id">
            <div class="flex flex-wrap items-center gap-2">
                <span class="text-sm font-medium">{{ provider.name }}</span>
                <Badge variant="secondary">{{ provider.type === 'github' ? 'GitHub' : 'GitLab' }}</Badge>
                <Badge v-if="provider.app_slug" variant="outline">GitHub App</Badge>
                <Badge v-if="provider.app_slug && !provider.installation_id" variant="destructive">Not installed</Badge>
            </div>
            <p class="mt-1 text-xs text-muted-foreground">
                @{{ provider.username }} · <span class="font-mono">{{ provider.api_url }}</span>
            </p>
            <template v-if="canManage" #actions>
                <Button
                    v-if="provider.app_slug"
                    :variant="provider.installation_id ? 'ghost' : 'default'"
                    size="sm"
                    as-child
                >
                    <a :href="`https://github.com/apps/${provider.app_slug}/installations/new`">
                        {{ provider.installation_id ? 'Choose repositories' : 'Install' }}
                    </a>
                </Button>
                <Button variant="ghost" size="icon" aria-label="Disconnect" @click="remove(provider)">
                    <Trash2 class="text-destructive" />
                </Button>
            </template>
        </PanelItem>
    </Panel>
</template>
