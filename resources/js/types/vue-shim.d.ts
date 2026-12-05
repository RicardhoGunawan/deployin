// The linter's type checker can't read .vue files; vue-tsc resolves the real components and ignores this.
declare module '*.vue' {
    import type { DefineComponent } from 'vue';
    const component: DefineComponent;
    export default component;
}
