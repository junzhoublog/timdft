// Wails v3 generates plain-JS bindings (no .d.ts). Declaring the modules as
// any keeps the generated layer out of type-check scope; the call sites
// annotate their own shapes.
declare module '*/bindings/com.teleagent.timdft/app';
declare module '*/bindings/com.teleagent.timdft/backend/store/models';
declare module '*/bindings/com.teleagent.timdft/backend/sync/models';
