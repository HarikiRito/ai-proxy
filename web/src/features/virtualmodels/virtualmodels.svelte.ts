import { SvelteSet } from 'svelte/reactivity';

export const KINDS = ['chat', 'transcription', 'decision'] as const;
export type Kind = (typeof KINDS)[number];

export const STRATEGIES = [
	'round_robin',
	'weighted_round_robin',
	'priority_overflow',
	'least_in_flight'
] as const;
export type Strategy = (typeof STRATEGIES)[number];

export const STRATEGY_LABELS: Record<Strategy, string> = {
	round_robin: 'Round robin',
	weighted_round_robin: 'Weighted round robin',
	priority_overflow: 'Priority overflow',
	least_in_flight: 'Least in flight'
};

export const KIND_LABELS: Record<Kind, string> = {
	chat: 'Chat',
	transcription: 'Transcription',
	decision: 'Decision'
};

export type EntryStatus = 'ok' | 'provider_missing' | 'provider_disabled' | 'provider_incompatible';

export const STATUS_REASONS: Record<EntryStatus, string> = {
	ok: '',
	provider_missing: 'Provider was deleted',
	provider_disabled: 'Provider is disabled',
	provider_incompatible: 'Provider cannot serve this kind (needs OpenAI compatible)'
};

export interface ModelEntry {
	id: string;
	providerId: string;
	providerName: string;
	model: string;
	weight: number;
	dropParams: string[];
	status: EntryStatus;
}

export interface VirtualModel {
	id: string;
	name: string;
	kind: Kind;
	strategy: Strategy;
	cacheAffinity: boolean;
	thinking: string;
	tiers: { priority: number; enabled: boolean; entries: ModelEntry[] }[];
	createdAt: string;
	updatedAt: string;
}

export interface ProviderOption {
	id: string;
	name: string;
	kind: string;
	models: string[];
	enabled: boolean;
	cacheAffinitySeconds: number;
}

export interface DraftEntry {
	providerId: string;
	model: string;
	weight: number;
	dropParams: string; // comma separated, parsed on submit so typing is not reformatted
}
export interface DraftTier {
	enabled: boolean;
	entries: DraftEntry[];
}
export interface Draft {
	name: string;
	kind: Kind;
	strategy: Strategy;
	cacheAffinity: boolean;
	// "" = follow the client, else a pinned level
	thinking: string;
	tiers: DraftTier[];
}

export type AuthFetch = (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>;

interface GraphQLBody {
	data?: Record<string, unknown>;
	errors?: { message: string }[];
}

const REQUEST_FAILED = 'Request failed';
const HTTP_ERRORS: Record<number, string> = { 401: 'Signed out', 403: 'Access denied' };
const OPENAI_PROVIDER_KIND = 'openai_compatible';

const LIST_QUERY = `{ virtualModels { id name kind strategy cacheAffinity thinking createdAt updatedAt
  tiers { priority enabled entries { id providerId providerName model weight dropParams status } } }
  providers { id name kind models { id } enabled cacheAffinitySeconds } }`;

const MUTATIONS = {
	createVirtualModel:
		'mutation($input: CreateVirtualModelInput!) { createVirtualModel(input: $input) { id } }',
	updateVirtualModel:
		'mutation($id: ID!, $input: UpdateVirtualModelInput!) { updateVirtualModel(id: $id, input: $input) { id } }',
	deleteVirtualModel: 'mutation($id: ID!) { deleteVirtualModel(id: $id) }',
	setVirtualModelTierEnabled:
		'mutation($id: ID!, $priority: Int!, $enabled: Boolean!) { setVirtualModelTierEnabled(id: $id, priority: $priority, enabled: $enabled) { id } }'
} as const;

const blankEntry = (): DraftEntry => ({ providerId: '', model: '', weight: 1, dropParams: '' });
const blankTier = (): DraftTier => ({ enabled: true, entries: [blankEntry()] });

const emptyDraft = (): Draft => ({
	name: '',
	kind: 'chat',
	strategy: 'round_robin',
	cacheAffinity: true,
	thinking: '',
	tiers: [blankTier()]
});

const mapTier = (tiers: DraftTier[], index: number, fn: (t: DraftTier) => DraftTier) =>
	tiers.map((t, i) => (i === index ? fn(t) : t));

export const addTier = (tiers: DraftTier[]): DraftTier[] => [...tiers, blankTier()];

export const removeTier = (tiers: DraftTier[], index: number): DraftTier[] =>
	tiers.filter((_, i) => i !== index);

export function moveTier(tiers: DraftTier[], index: number, direction: 'up' | 'down'): DraftTier[] {
	const target = direction === 'up' ? index - 1 : index + 1;
	if (target < 0 || target >= tiers.length) return tiers;
	const out = [...tiers];
	[out[index], out[target]] = [out[target], out[index]];
	return out;
}

export const addEntry = (tiers: DraftTier[], tierIndex: number): DraftTier[] =>
	mapTier(tiers, tierIndex, (t) => ({ ...t, entries: [...t.entries, blankEntry()] }));

export const removeEntry = (tiers: DraftTier[], tierIndex: number, entryIndex: number) =>
	mapTier(tiers, tierIndex, (t) => ({
		...t,
		entries: t.entries.filter((_, i) => i !== entryIndex)
	}));

export const updateEntry = (
	tiers: DraftTier[],
	tierIndex: number,
	entryIndex: number,
	patch: Partial<DraftEntry>
) =>
	mapTier(tiers, tierIndex, (t) => ({
		...t,
		entries: t.entries.map((e, i) => (i === entryIndex ? { ...e, ...patch } : e))
	}));

export const setTierEnabled = (tiers: DraftTier[], index: number, enabled: boolean): DraftTier[] =>
	mapTier(tiers, index, (t) => ({ ...t, enabled }));

export const parseDropParams = (text: string): string[] =>
	text
		.split(',')
		.map((s) => s.trim())
		.filter((s, i, all) => s && all.indexOf(s) === i);

export const formatDropParams = (names: string[]): string => names.join(', ');

export const modelSuggestions = (providers: ProviderOption[], providerId: string): string[] =>
	providers.find((p) => p.id === providerId)?.models ?? [];

// Cache affinity locks a conversation to one target; with several targets a move costs the provider cache.
export function affinityWarning(
	cacheAffinity: boolean,
	providerIds: string[],
	providers: ProviderOption[]
): string | null {
	const ids = providerIds.filter(Boolean);
	const seconds = Math.max(
		0,
		...ids.map((id) => providers.find((p) => p.id === id)?.cacheAffinitySeconds ?? 0)
	);
	if (!cacheAffinity || ids.length < 2 || seconds === 0) return null;
	return `${ids.length} targets: a conversation stays locked to one target for ${seconds}s after its last request; if that target is full/down it moves and the provider cache is lost`;
}

// Disabled providers are never offered (the backend rejects them); transcription and decision also need OpenAI-compatible.
export const providerOptionsFor = (kind: Kind, providers: ProviderOption[]): ProviderOption[] =>
	providers.filter((p) => p.enabled && (kind === 'chat' || p.kind === OPENAI_PROVIDER_KIND));

export const draftFromModel = (m: VirtualModel): Draft => ({
	name: m.name,
	kind: m.kind,
	strategy: m.strategy,
	cacheAffinity: m.cacheAffinity,
	thinking: m.thinking,
	tiers: m.tiers.map((t) => ({
		enabled: t.enabled,
		entries: t.entries.map((e) => ({
			providerId: e.providerId,
			model: e.model,
			weight: e.weight,
			dropParams: formatDropParams(e.dropParams)
		}))
	}))
});

// Names are immutable, so the update input never carries one.
export function toInput(draft: Draft, editing: boolean) {
	const { name, ...rest } = draft;
	const settings = {
		...rest,
		tiers: rest.tiers.map((t) => ({
			enabled: t.enabled,
			entries: t.entries.map((e) => ({ ...e, dropParams: parseDropParams(e.dropParams) }))
		}))
	};
	return editing ? settings : { name, ...settings };
}

export function createVirtualModelsStore(
	authFetch: AuthFetch = (input, init) => fetch(input, init)
) {
	let models = $state<VirtualModel[]>([]);
	let providers = $state<ProviderOption[]>([]);
	let error = $state('');
	let loading = $state(false);
	let draft = $state<Draft>(emptyDraft());
	let editingId = $state<string | null>(null);
	let editingNames = $state<Record<string, string>>({});
	const pendingTiers = new SvelteSet<string>();

	// Returns the GraphQL data, or null after recording why it failed.
	async function request(
		query: string,
		variables?: Record<string, unknown>
	): Promise<Record<string, unknown> | null> {
		const res = await authFetch('/graphql', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ query, variables })
		}).catch(() => null);
		if (!res?.ok) {
			error = (res && HTTP_ERRORS[res.status]) ?? REQUEST_FAILED;
			return null;
		}
		const body = (await res.json().catch(() => null)) as GraphQLBody | null;
		if (body?.errors?.length) {
			error = body.errors[0].message;
			return null;
		}
		return body?.data ?? null;
	}

	async function load(): Promise<void> {
		loading = true;
		const data = await request(LIST_QUERY);
		if (data) {
			models = data.virtualModels as VirtualModel[];
			providers = (
				data.providers as (Omit<ProviderOption, 'models'> & { models: { id: string }[] })[]
			).map((p) => ({
				...p,
				models: p.models.map((m) => m.id).filter((id, i, ids) => ids.indexOf(id) === i)
			}));
			error = '';
		}
		loading = false;
	}

	async function mutate(
		name: keyof typeof MUTATIONS,
		variables: Record<string, unknown>
	): Promise<boolean> {
		error = '';
		const ok = (await request(MUTATIONS[name], variables)) !== null;
		if (ok) await load();
		return ok;
	}

	// Keeps the error: after a save it may be the failure of the reload.
	function resetDraft(): void {
		editingId = null;
		draft = emptyDraft();
		editingNames = {};
	}

	function startCreate(): void {
		error = '';
		resetDraft();
	}

	function startEdit(m: VirtualModel): void {
		error = '';
		editingId = m.id;
		draft = draftFromModel(m);
		editingNames = Object.fromEntries(
			m.tiers.flatMap((t) => t.entries.map((e) => [e.providerId, e.providerName]))
		);
	}

	// A selected provider that is no longer offered keeps its name, flagged.
	function providerLabel(id: string): string {
		if (!id) return 'Provider';
		const found = providers.find((p) => p.id === id);
		const name = found?.name ?? (editingNames[id] || 'Unknown provider');
		return providerOptionsFor(draft.kind, providers).some((p) => p.id === id)
			? name
			: `${name} (unavailable)`;
	}

	function updateDraft(patch: Partial<Draft>): void {
		draft = { ...draft, ...patch };
		if (patch.kind) clearIncompatibleProviders();
	}

	function clearIncompatibleProviders(): void {
		const allowed = providerOptionsFor(draft.kind, providers).map((p) => p.id);
		draft.tiers = draft.tiers.map((t) => ({
			...t,
			entries: t.entries.map((e) => (allowed.includes(e.providerId) ? e : { ...e, providerId: '' }))
		}));
	}

	const tierKey = (id: string, priority: number) => `${id}:${priority}`;
	const isTierPending = (id: string, priority: number) => pendingTiers.has(tierKey(id, priority));

	const withTier = (id: string, priority: number, value: boolean) =>
		models.map((m) =>
			m.id === id
				? {
						...m,
						tiers: m.tiers.map((t) => (t.priority === priority ? { ...t, enabled: value } : t))
					}
				: m
		);

	// Optimistic: flips the tier at once, restores only that tier if the server refuses.
	// Returns null on success, else the failure message (not kept in `error`, the caller shows it once).
	async function setListTierEnabled(
		id: string,
		priority: number,
		enabled: boolean
	): Promise<string | null> {
		const key = tierKey(id, priority);
		if (pendingTiers.has(key)) return 'Update already in progress';
		pendingTiers.add(key);
		models = withTier(id, priority, enabled);
		const ok = await mutate('setVirtualModelTierEnabled', { id, priority, enabled });
		pendingTiers.delete(key);
		if (ok) return null;
		models = withTier(id, priority, !enabled);
		const message = error || REQUEST_FAILED;
		error = '';
		return message;
	}

	async function submit(): Promise<boolean> {
		const input = toInput(draft, editingId !== null);
		const ok = editingId
			? await mutate('updateVirtualModel', { id: editingId, input })
			: await mutate('createVirtualModel', { input });
		if (ok) resetDraft();
		return ok;
	}

	return {
		get models() {
			return models;
		},
		get providers() {
			return providers;
		},
		get providerOptions() {
			return providerOptionsFor(draft.kind, providers);
		},
		get error() {
			return error;
		},
		get loading() {
			return loading;
		},
		get draft() {
			return draft;
		},
		get editingId() {
			return editingId;
		},
		load,
		resetDraft,
		startCreate,
		startEdit,
		providerLabel,
		updateDraft,
		submit,
		clearError: () => {
			error = '';
		},
		addTier: () => {
			draft.tiers = addTier(draft.tiers);
		},
		removeTier: (index: number) => {
			draft.tiers = removeTier(draft.tiers, index);
		},
		moveTier: (index: number, direction: 'up' | 'down') => {
			draft.tiers = moveTier(draft.tiers, index, direction);
		},
		addEntry: (tierIndex: number) => {
			draft.tiers = addEntry(draft.tiers, tierIndex);
		},
		removeEntry: (tierIndex: number, entryIndex: number) => {
			draft.tiers = removeEntry(draft.tiers, tierIndex, entryIndex);
		},
		updateEntry: (tierIndex: number, entryIndex: number, patch: Partial<DraftEntry>) => {
			draft.tiers = updateEntry(draft.tiers, tierIndex, entryIndex, patch);
		},
		setDraftTierEnabled: (index: number, enabled: boolean) => {
			draft.tiers = setTierEnabled(draft.tiers, index, enabled);
		},
		isTierPending,
		setTierEnabled: setListTierEnabled,
		remove: (id: string) => mutate('deleteVirtualModel', { id })
	};
}
