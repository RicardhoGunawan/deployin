import '../css/app.css';
import { createInertiaApp } from '@inertiajs/vue3';

void createInertiaApp({
    serverHead: true,
    progress: {
        color: 'oklch(0.556 0 0)',
    },
});
