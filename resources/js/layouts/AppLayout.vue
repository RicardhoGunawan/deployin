<script setup lang="ts">
import {
    Activity,
    Bell,
    ChartBarBig,
    ChevronsUpDown,
    ClipboardList,
    Clock,
    Folder,
    GitBranch,
    HardDrive,
    House,
    LayoutGrid,
    LogOut,
    Moon,
    Plus,
    Server,
    Smartphone,
    Sun,
    User,
    Users,
} from '@lucide/vue';
import { Link, router, usePage } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
import { Avatar, AvatarFallback } from '@/components/ui/avatar';
import {
    Breadcrumb,
    BreadcrumbItem,
    BreadcrumbLink,
    BreadcrumbList,
    BreadcrumbPage,
    BreadcrumbSeparator,
} from '@/components/ui/breadcrumb';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import {
    Sidebar,
    SidebarContent,
    SidebarFooter,
    SidebarGroup,
    SidebarGroupLabel,
    SidebarHeader,
    SidebarInset,
    SidebarMenu,
    SidebarMenuButton,
    SidebarMenuItem,
    SidebarProvider,
    SidebarRail,
    SidebarTrigger,
} from '@/components/ui/sidebar';
import type { Project, Server as ServerType, Service, SharedProps } from '@/types';
import { confirmThen } from '@/lib/confirm';

const page = usePage<SharedProps>();
const user = computed(() => page.props.auth.user);
const team = computed(() => page.props.auth.team);
const teams = computed(() => page.props.auth.teams ?? []);

const dark = ref(document.documentElement.classList.contains('dark'));
function toggleTheme() {
    dark.value = !dark.value;
    document.documentElement.classList.toggle('dark', dark.value);
    localStorage.theme = dark.value ? 'dark' : 'light';
}

const toast = ref<string | null>(null);
watch(
    () => page.flash,
    (flash) => {
        const message = (flash as Record<string, unknown> | undefined)?.toast;
        if (typeof message === 'string') {
            toast.value = message;
            setTimeout(() => (toast.value = null), 4000);
        }
    },
    { immediate: true },
);

const manager = computed(() => ['owner', 'admin'].includes(page.props.auth.role ?? ''));
const groups = computed(() => [
    {
        label: 'Home',
        items: [
            { href: '/', label: 'Home', icon: House },
            { href: '/projects', label: 'Projects', icon: Folder },
            { href: '/overview', label: 'Overview', icon: LayoutGrid },
            { href: '/monitoring', label: 'Monitoring', icon: ChartBarBig },
            { href: '/schedules', label: 'Schedules', icon: Clock },
        ],
    },
    {
        label: 'Settings',
        items: [
            ...(page.props.auth.platform ? [{ href: '/settings', label: 'Web Server', icon: Activity }] : []),
            { href: '/account', label: 'Profile', icon: User },
            { href: '/sessions', label: 'Sessions', icon: Smartphone },
            { href: '/servers', label: 'Remote Servers', icon: Server },
            { href: '/team', label: 'Users', icon: Users },
            ...(manager.value ? [{ href: '/audit-logs', label: 'Audit Logs', icon: ClipboardList }] : []),
            { href: '/git-providers', label: 'Git', icon: GitBranch },
            { href: '/backups', label: 'S3 Destinations', icon: HardDrive },
            { href: '/notifications', label: 'Notifications', icon: Bell },
        ],
    },
]);

function active(href: string) {
    const path = page.url.split('?')[0];
    if (href === '/') return path === '/';
    // A service or deployment belongs to its project in the menu.
    if (href === '/projects') return /^\/(projects|services|deployments)/.test(path);
    return path.startsWith(href);
}

// Breadcrumbs come from the page's own props, so every page gets them without passing anything.
const crumbs = computed(() => {
    const props = page.props as Record<string, unknown>;
    const service = props.service as Service | undefined;
    const project = (props.project as Project | undefined) ?? service?.environment?.project;
    const server = props.server as ServerType | undefined;
    const list: { label: string; href?: string }[] = [];
    if (project) {
        list.push({ label: 'Projects', href: '/projects' }, { label: project.name, href: `/projects/${project.id}` });
        if (service) list.push({ label: service.name });
    } else if (server) {
        list.push({ label: 'Remote Servers', href: '/servers' }, { label: server.name });
    } else {
        const item = groups.value.flatMap((g) => g.items).find((i) => active(i.href));
        if (item) list.push({ label: item.label });
    }
    if (list.length) delete list[list.length - 1].href;
    return list;
});

function initials(name: string) {
    return name
        .split(/\s+/)
        .map((part) => part[0])
        .join('')
        .slice(0, 2)
        .toUpperCase();
}
</script>

<template>
    <SidebarProvider>
        <Sidebar collapsible="icon">
            <SidebarHeader>
                <SidebarMenu>
                    <SidebarMenuItem>
                        <DropdownMenu>
                            <DropdownMenuTrigger as-child>
                                <SidebarMenuButton size="lg" class="data-[state=open]:bg-sidebar-accent">
                                    <div
                                        class="flex aspect-square size-8 items-center justify-center rounded-lg bg-sidebar-primary text-sm font-semibold text-sidebar-primary-foreground"
                                    >
                                        {{ initials(team?.name ?? page.props.name) }}
                                    </div>
                                    <div class="grid flex-1 text-left text-sm leading-tight">
                                        <span class="truncate font-semibold">{{ team?.name ?? page.props.name }}</span>
                                        <span class="truncate text-xs text-muted-foreground">{{
                                            page.props.name
                                        }}</span>
                                    </div>
                                    <ChevronsUpDown class="ml-auto" />
                                </SidebarMenuButton>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent class="min-w-56" align="start" side="bottom">
                                <DropdownMenuLabel class="text-xs text-muted-foreground">Teams</DropdownMenuLabel>
                                <DropdownMenuItem
                                    v-for="t in teams"
                                    :key="t.id"
                                    :disabled="t.id === team?.id"
                                    @select="router.put('/current-team', { team_id: t.id })"
                                >
                                    {{ t.name }}
                                </DropdownMenuItem>
                                <DropdownMenuSeparator />
                                <DropdownMenuItem as-child>
                                    <Link href="/team"><Plus /> Create or manage teams</Link>
                                </DropdownMenuItem>
                            </DropdownMenuContent>
                        </DropdownMenu>
                    </SidebarMenuItem>
                </SidebarMenu>
            </SidebarHeader>

            <SidebarContent>
                <SidebarGroup v-for="group in groups" :key="group.label">
                    <SidebarGroupLabel>{{ group.label }}</SidebarGroupLabel>
                    <SidebarMenu>
                        <SidebarMenuItem v-for="item in group.items" :key="item.href">
                            <SidebarMenuButton as-child :is-active="active(item.href)" :tooltip="item.label">
                                <Link :href="item.href">
                                    <component :is="item.icon" />
                                    <span>{{ item.label }}</span>
                                </Link>
                            </SidebarMenuButton>
                        </SidebarMenuItem>
                    </SidebarMenu>
                </SidebarGroup>
            </SidebarContent>

            <SidebarFooter v-if="user">
                <SidebarMenu>
                    <SidebarMenuItem>
                        <DropdownMenu>
                            <DropdownMenuTrigger as-child>
                                <SidebarMenuButton size="lg" class="data-[state=open]:bg-sidebar-accent">
                                    <Avatar class="size-8 rounded-lg">
                                        <AvatarFallback class="rounded-lg">{{ initials(user.name) }}</AvatarFallback>
                                    </Avatar>
                                    <div class="grid flex-1 text-left text-sm leading-tight">
                                        <span class="truncate font-semibold">{{ user.name }}</span>
                                        <span class="truncate text-xs text-muted-foreground">{{ user.email }}</span>
                                    </div>
                                    <ChevronsUpDown class="ml-auto" />
                                </SidebarMenuButton>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent class="min-w-56" side="top" align="start">
                                <DropdownMenuItem as-child>
                                    <Link href="/account"><User /> Profile</Link>
                                </DropdownMenuItem>
                                <DropdownMenuItem @select="toggleTheme">
                                    <component :is="dark ? Sun : Moon" /> {{ dark ? 'Light theme' : 'Dark theme' }}
                                </DropdownMenuItem>
                                <DropdownMenuSeparator />
                                <DropdownMenuItem
                                    @select="
                                        confirmThen(
                                            {
                                                title: 'Log out?',
                                                description: 'You need to sign in again to use the panel.',
                                                confirm: 'Log out',
                                            },
                                            () => router.post('/logout'),
                                        )
                                    "
                                    ><LogOut /> Log out</DropdownMenuItem
                                >
                            </DropdownMenuContent>
                        </DropdownMenu>
                    </SidebarMenuItem>
                </SidebarMenu>
            </SidebarFooter>
            <SidebarRail />
        </Sidebar>

        <SidebarInset>
            <header class="flex h-14 shrink-0 items-center gap-2 border-b px-4">
                <SidebarTrigger class="-ml-1 mr-1" />
                <Breadcrumb>
                    <BreadcrumbList>
                        <template v-for="(crumb, i) in crumbs" :key="i">
                            <BreadcrumbSeparator v-if="i > 0" />
                            <BreadcrumbItem>
                                <BreadcrumbLink v-if="crumb.href" as-child>
                                    <Link :href="crumb.href">{{ crumb.label }}</Link>
                                </BreadcrumbLink>
                                <BreadcrumbPage v-else>{{ crumb.label }}</BreadcrumbPage>
                            </BreadcrumbItem>
                        </template>
                    </BreadcrumbList>
                </Breadcrumb>
            </header>
            <main class="mx-auto w-full max-w-7xl flex-1 p-4 md:p-8">
                <slot />
            </main>
        </SidebarInset>

        <ConfirmDialog />
        <div
            v-if="toast"
            role="status"
            class="fixed right-4 bottom-4 z-50 rounded-md border bg-popover px-4 py-3 text-sm text-popover-foreground shadow-lg"
        >
            {{ toast }}
        </div>
    </SidebarProvider>
</template>
