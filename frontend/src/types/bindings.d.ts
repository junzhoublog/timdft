// Wails v3 generates plain-JS bindings (no .d.ts). Declaring the modules as
// any keeps the generated layer out of type-check scope; the call sites
// annotate their own shapes.
declare module '*/bindings/github.com/junzhoublog/timdft/app';
declare module '*/bindings/github.com/junzhoublog/timdft/backend/store/models';
declare module '*/bindings/github.com/junzhoublog/timdft/backend/sync/models';
