<script setup lang="ts">
import { Eye, EyeOff } from '@lucide/vue';
import { ref } from 'vue';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';

defineProps<{ id?: string; readonly?: boolean }>();
const model = defineModel<string>({ required: true });
const shown = ref(false);
</script>

<template>
    <div class="flex gap-2">
        <Input
            :id="id"
            v-model="model"
            :type="shown ? 'text' : 'password'"
            :readonly="readonly"
            autocomplete="off"
            spellcheck="false"
            class="font-mono"
        />
        <Button
            type="button"
            variant="outline"
            size="icon"
            :aria-label="shown ? 'Hide' : 'Show'"
            @click="shown = !shown"
        >
            <component :is="shown ? EyeOff : Eye" />
        </Button>
        <slot />
    </div>
</template>
