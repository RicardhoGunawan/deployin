<script setup lang="ts">
import { FitAddon } from '@xterm/addon-fit';
import { Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';
import { onBeforeUnmount, ref } from 'vue';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';

const props = defineProps<{ serviceId: string; composeServices?: string[] }>();

const el = ref<HTMLElement>();
const composeService = ref(props.composeServices?.[0] ?? '');
const state = ref<'idle' | 'connecting' | 'open' | 'closed'>('idle');
const error = ref('');

let term: Terminal | undefined;
let source: EventSource | undefined;
let sessionId = '';
let queue = Promise.resolve();
let refit = () => {};

function csrf(): Record<string, string> {
    const token = document.cookie.split('; ').find((c) => c.startsWith('XSRF-TOKEN='));
    return token ? { 'X-XSRF-TOKEN': decodeURIComponent(token.slice('XSRF-TOKEN='.length)) } : {};
}

// Keystrokes go out one request at a time, so they reach the shell in order.
function send(body: object) {
    queue = queue.then(async () => {
        if (!sessionId) return;
        await fetch(`/terminals/${sessionId}`, {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json', Accept: 'application/json', ...csrf() },
            body: JSON.stringify(body),
        });
    });
}

async function open() {
    error.value = '';
    state.value = 'connecting';
    const response = await fetch(`/services/${props.serviceId}/terminals`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json', ...csrf() },
        body: JSON.stringify(props.composeServices ? { compose_service: composeService.value } : {}),
    });
    const body = await response.json().catch(() => ({}));
    if (!response.ok) {
        error.value = body.errors?.terminal ?? body.message ?? 'Could not open a terminal.';
        state.value = 'idle';
        return;
    }
    sessionId = body.id;

    term?.dispose();
    term = new Terminal({ cursorBlink: true, fontSize: 13, convertEol: false });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(el.value!);
    fit.fit();
    term.focus();
    term.onData((data) => send({ data }));
    term.onResize(({ cols, rows }) => send({ cols, rows }));
    send({ cols: term.cols, rows: term.rows });
    window.removeEventListener('resize', refit);
    refit = () => fit.fit();
    window.addEventListener('resize', refit);

    const decoder = new TextDecoder();
    source = new EventSource(`/terminals/${sessionId}`);
    source.addEventListener('update', (event) => {
        const bytes = Uint8Array.from(atob(event.data), (c) => c.charCodeAt(0));
        term?.write(decoder.decode(bytes, { stream: true }));
    });
    source.addEventListener('exit', () => close());
    source.onerror = () => close();
    state.value = 'open';
}

function close() {
    source?.close();
    if (sessionId) {
        void fetch(`/terminals/${sessionId}`, {
            method: 'DELETE',
            headers: { Accept: 'application/json', ...csrf() },
            keepalive: true,
        });
    }
    sessionId = '';
    if (state.value === 'open') {
        term?.write('\r\n\x1b[90m[session closed]\x1b[0m\r\n');
        state.value = 'closed';
    }
}

onBeforeUnmount(() => {
    window.removeEventListener('resize', refit);
    close();
    term?.dispose();
});
</script>

<template>
    <section class="grid gap-3">
        <div class="flex flex-wrap items-end justify-between gap-3">
            <p class="text-sm text-muted-foreground">Every session is recorded in the audit log.</p>
            <div class="flex items-end gap-2">
                <div v-if="composeServices && state !== 'open'" class="grid gap-2">
                    <Label>Compose service</Label>
                    <Select v-model="composeService">
                        <SelectTrigger class="w-48"><SelectValue /></SelectTrigger>
                        <SelectContent>
                            <SelectItem v-for="name in composeServices" :key="name" :value="name">{{
                                name
                            }}</SelectItem>
                        </SelectContent>
                    </Select>
                </div>
                <Button v-if="state !== 'open'" :disabled="state === 'connecting'" @click="open">
                    {{ state === 'closed' ? 'Reconnect' : 'Open shell' }}
                </Button>
                <Button v-else variant="outline" @click="close">Disconnect</Button>
            </div>
        </div>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <div
            ref="el"
            class="h-[28rem] overflow-hidden rounded-md border bg-black p-2"
            :class="{ hidden: state === 'idle' && !term }"
        ></div>
    </section>
</template>
