import { reactive } from 'vue';

export interface ConfirmOptions {
    title: string;
    description?: string;
    confirm?: string;
    destructive?: boolean;
}

// One dialog for the whole app (mounted in the layouts), so every action asks the same way instead of window.confirm.
export const confirmState = reactive<{ open: boolean; options: ConfirmOptions; resolve: (ok: boolean) => void }>({
    open: false,
    options: { title: '' },
    resolve: () => {},
});

export function confirmAction(options: ConfirmOptions): Promise<boolean> {
    confirmState.resolve(false);
    return new Promise((resolve) => {
        Object.assign(confirmState, { open: true, options, resolve });
    });
}

export async function confirmThen(options: ConfirmOptions, run: () => void) {
    if (await confirmAction(options)) run();
}
