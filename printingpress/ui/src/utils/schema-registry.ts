import {loadAsset} from './asset-loader.js';

export interface RegistryEntry {
    name: string;
    componentType: string;
    description?: string;
    typeSlug: string;
    slug: string;
    href: string;
    pageDataBase: string;
    hasExample?: boolean;
}

export interface CanonicalModelData {
    name: string;
    componentType: string;
    description?: string;
    typeSlug: string;
    slug: string;
    schemaJson: string;
    mockJson?: string;
    rawYaml?: string;
    schemaRawYaml?: string;
    schemaRawJson?: string;
}

interface ModelAssetPayload {
    model?: CanonicalModelData;
}

const registry: Map<string, RegistryEntry> = new Map();
const modelCache: Map<string, CanonicalModelData> = new Map();
const pageGlobalName = '__PP_PAGE_DATA__';

export function setSchemaRegistryEntries(data: Record<string, RegistryEntry>) {
    registry.clear();
    for (const [key, entry] of Object.entries(data)) {
        registry.set(key, entry);
    }
}

export function getSchemaEntry(key: string): RegistryEntry | undefined {
    return registry.get(key);
}

export function getSchemaEntryByRef(ref: string): RegistryEntry | undefined {
    if (!ref?.startsWith('#/components/')) return undefined;
    const key = ref.replace('#/components/', '');
    return getSchemaEntry(key);
}

export function getCachedSchemaModel(key: string): CanonicalModelData | undefined {
    return modelCache.get(key);
}

export function getCachedSchemaModelByRef(ref: string): CanonicalModelData | undefined {
    if (!ref?.startsWith('#/components/')) return undefined;
    return getCachedSchemaModel(ref.replace('#/components/', ''));
}

export async function loadSchemaModel(key: string): Promise<CanonicalModelData | undefined> {
    const cached = modelCache.get(key);
    if (cached) return cached;

    const entry = getSchemaEntry(key);
    if (!entry?.pageDataBase) return undefined;

    const payload = await loadAsset<ModelAssetPayload>(entry.pageDataBase, pageGlobalName);
    if (!payload?.model) return undefined;

    modelCache.set(key, payload.model);
    return payload.model;
}

export async function loadSchemaModelByRef(ref: string): Promise<CanonicalModelData | undefined> {
    if (!ref?.startsWith('#/components/')) return undefined;
    return loadSchemaModel(ref.replace('#/components/', ''));
}

/** Previews merge allOf ancestors but leave models reached through fields on demand. */
export async function preloadSchemaReferences(schema: unknown, visited = new Set<string>(),
    scope: 'all' | 'composition' = 'all'): Promise<void> {
    const refs = collectSchemaRefs(schema, new Set(), scope === 'composition');
    for (const ref of refs) {
        if (visited.has(ref)) continue;
        visited.add(ref);
        try {
            const model = await loadSchemaModelByRef(ref);
            if (!model?.schemaJson) continue;
            const parsed = JSON.parse(model.schemaJson);
            await preloadSchemaReferences(parsed, visited, scope);
        } catch {
            // Keep the reference link if a model asset is missing or malformed.
        }
    }
}

function collectSchemaRefs(value: any, refs: Set<string>, compositionOnly: boolean): Set<string> {
    if (!value || typeof value !== 'object') return refs;
    if (Array.isArray(value)) {
        for (const item of value) collectSchemaRefs(item, refs, compositionOnly);
        return refs;
    }
    if (typeof value.$ref === 'string') {
        refs.add(value.$ref);
    }
    if (compositionOnly) {
        collectSchemaRefs(value.allOf, refs, true);
        collectSchemaRefs(value.items, refs, true);
    } else {
        for (const child of Object.values(value)) collectSchemaRefs(child, refs, false);
    }
    return refs;
}

/** @internal test-only: reset the registry so a fresh fixture can be injected */
export function resetRegistry() {
    registry.clear();
    modelCache.clear();
}

/** @internal test-only: seed canonical model payloads without fetching assets */
export function seedCachedSchemaModels(data: Record<string, CanonicalModelData>) {
    modelCache.clear();
    for (const [key, model] of Object.entries(data)) {
        modelCache.set(key, model);
    }
}
