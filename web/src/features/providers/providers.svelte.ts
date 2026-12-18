import { SvelteURL } from 'svelte/reactivity';
import { type ModelsDevPreset, presetModelIds } from '#src/features/modelsdev/modelsdev.svelte.js';
import { formatTokens } from '#src/utils.js';
import {
	ANTHROPIC_CACHE_AFFINITY_SECONDS,
	DEFAULT_CACHE_AFFINITY_SECONDS,
	type ProviderKind,
	THINKING_LEVELS,
	type ThinkingLevel,
	type ThinkingLevelName
} from './presets';

export interface ProviderKey {
	id: string;
	name: string;
	enabled: boolean;
	maxInFlight: number;
	weight: number;
	maskedKey: string;
}

export type ModelKind = 'chat' | 'decision' | 'transcription';

export const MODEL_KINDS: { value: ModelKind; label: string; defaultPath: string }[] = [
	{ value: 'chat', label: 'Chat', defaultPath: '/chat/completions' },
	{ value: 'decision', label: 'Decision', defaultPath: '/decisions' },
	{ value: 'transcription', label: 'Transcription', defaultPath: '/audio/transcriptions' }
];

export interface ModelRow {
	id: string;
	kind: ModelKind;
	// Supported levels, weakest first; empty = request fields pass through.
	thinking: ThinkingLevel[];
}

// A draft row has a client-only key so a test result stays with its row while rows are edited and removed.
export interface DraftModel extends ModelRow {
	key: number;
}

export interface TestResult {
	ok: boolean;
	status: number;
	statusText: string;
	latencyMs: number;
	url: string;
	snippet: string;
}

export interface BenchmarkResult {
	ok: boolean;
	ttftMs: number;
	durationMs: number;
	tokens: number;
	tokensPerSec: number;
	approx: boolean;
	url: string;
	snippet: string;
}

export interface ProbeState<R> {
	loading: boolean;
	result?: R;
	error?: string;
}

export interface Provider {
	id: string;
	name: string;
	kind: ProviderKind;
	baseUrl: string;
	enabled: boolean;
	models: ModelRow[];
	// Only kinds with an override.
	paths: { kind: ModelKind; path: string }[];
	cacheAffinitySeconds: number;
	// 0 = no provider-wide cap
	maxInFlight: number;
	capacity: number;
	keys: ProviderKey[];
}

export interface Draft {
	presetId: string;
	name: string;
	kind: ProviderKind;
	baseUrl: string;
	enabled: boolean;
	models: DraftModel[];
	// Upstream path override per kind; empty = default.
	paths: Record<ModelKind, string>;
	cacheAffinitySeconds: number;
	// 0 = unlimited
	maxInFlight: number;
}

export interface NewKey {
	name: string;
	secret: string;
	maxInFlight: number;
	weight: number;
}

export type KeyPatch = Partial<Omit<NewKey, 'name'>> & { name?: string; enabled?: boolean };

export type AuthFetch = (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>;

interface GraphQLBody {
	data?: Record<string, unknown>;
	errors?: { message: string }[];
}

const CUSTOM = 'custom';

const REQUEST_FAILED = 'Request failed';

const LIST_QUERY = `{ providers { id name kind baseUrl enabled models { id kind thinking { level params } } paths { kind path } cacheAffinitySeconds maxInFlight capacity
  keys { id name enabled maxInFlight weight maskedKey } } }`;

const MUTATIONS = {
	createProvider: 'mutation($input: ProviderInput!) { createProvider(input: $input) { id } }',
	updateProvider:
		'mutation($id: ID!, $input: ProviderInput!) { updateProvider(id: $id, input: $input) { id } }',
	deleteProvider: 'mutation($id: ID!) { deleteProvider(id: $id) }',
	addProviderKey:
		'mutation($providerId: ID!, $input: ProviderKeyInput!) { addProviderKey(providerId: $providerId, input: $input) { id } }',
	updateProviderKey:
		'mutation($id: ID!, $input: ProviderKeyInput!) { updateProviderKey(id: $id, input: $input) { id } }',
	deleteProviderKey: 'mutation($id: ID!) { deleteProviderKey(id: $id) }'
} as const;

const TEST_MUTATION = `mutation($providerId: ID!, $model: String!, $kind: VirtualModelKind!) {
  testProviderModel(providerId: $providerId, model: $model, kind: $kind) { ok status statusText latencyMs url snippet } }`;

const BENCHMARK_MUTATION = `mutation($providerId: ID!, $model: String!, $kind: VirtualModelKind!) {
  benchmarkProviderModel(providerId: $providerId, model: $model, kind: $kind) { ok ttftMs durationMs tokens tokensPerSec approx url snippet } }`;

const HTTP_ERRORS: Record<number, string> = { 401: 'Signed out', 403: 'Access denied' };

// Test needs a saved provider and a model id; transcription needs audio, which a test cannot send.
export const canTestModel = (row: ModelRow, editingId: string | null): boolean =>
	editingId !== null && row.kind !== 'transcription' && row.id.trim() !== '';

// Benchmark also needs a chat model: only chat streams text to measure.
export const canBenchmarkModel = (row: ModelRow, editingId: string | null): boolean =>
	canTestModel(row, editingId) && row.kind === 'chat';

export const formatBenchmark = (r: BenchmarkResult): string =>
	`${r.tokensPerSec.toFixed(1)} tok/s - TTFT ${r.ttftMs} ms - ${formatTokens(r.tokens)} tokens in ${(r.durationMs / 1000).toFixed(1)} s${r.approx ? ' (approx)' : ''}`;

const emptyPaths = (): Record<ModelKind, string> => ({ chat: '', decision: '', transcription: '' });

// Checking a level adds it with empty params, in canonical order; unchecking removes it.
export const setThinkingLevel = (
	levels: ThinkingLevel[],
	level: ThinkingLevelName,
	on: boolean
): ThinkingLevel[] => {
	const rest = levels.filter((l) => l.level !== level);
	return on
		? [...rest, { level, params: '{}' }].sort(
				(a, b) => THINKING_LEVELS.indexOf(a.level) - THINKING_LEVELS.indexOf(b.level)
			)
		: rest;
};

export const setThinkingParams = (
	levels: ThinkingLevel[],
	level: ThinkingLevelName,
	params: string
): ThinkingLevel[] => levels.map((l) => (l.level === level ? { ...l, params } : l));

// Trimmed rows without blanks or (id, kind) duplicates, in order; blank params mean no patch.
export const modelsInput = (rows: ModelRow[]): ModelRow[] =>
	rows
		.map((r) => ({
			id: r.id.trim(),
			kind: r.kind,
			thinking: r.thinking.map((l) => ({ level: l.level, params: l.params.trim() || '{}' }))
		}))
		.filter((r, i, all) => r.id && all.findIndex((o) => o.id === r.id && o.kind === r.kind) === i);

// Only kinds with a non-empty override.
export const pathsInput = (paths: Record<ModelKind, string>) =>
	MODEL_KINDS.map(({ value }) => ({ kind: value, path: paths[value].trim() })).filter(
		(p) => p.path
	);

// OpenCode caches per session and per account, so a second key on one provider splits the cache.
export const opencodeKeysNote = (baseUrl: string, keyCount: number): string | null => {
	const host = URL.canParse(baseUrl) ? new SvelteURL(baseUrl).hostname.toLowerCase() : '';
	const opencode = host === 'opencode.ai' || host.endsWith('.opencode.ai');
	return opencode && keyCount > 1
		? 'OpenCode caches per session and per account: a conversation that moves to another key starts with a cold cache.'
		: null;
};

export const capacityOf = (keys: Pick<ProviderKey, 'enabled' | 'maxInFlight'>[]): number =>
	keys.filter((k) => k.enabled).reduce((sum, k) => sum + k.maxInFlight, 0);

const cacheAffinityFor = (kind: ProviderKind) =>
	kind === 'openai_compatible' ? DEFAULT_CACHE_AFFINITY_SECONDS : ANTHROPIC_CACHE_AFFINITY_SECONDS;

const emptyDraft = (): Draft => ({
	presetId: CUSTOM,
	name: '',
	kind: 'openai_compatible',
	baseUrl: '',
	enabled: true,
	models: [],
	paths: emptyPaths(),
	cacheAffinitySeconds: DEFAULT_CACHE_AFFINITY_SECONDS,
	maxInFlight: 0
});

export function createProvidersStore(authFetch: AuthFetch = (input, init) => fetch(input, init)) {
	let providers = $state<Provider[]>([]);
	let error = $state('');
	let loading = $state(false);
	let draft = $state<Draft>(emptyDraft());
	let editingId = $state<string | null>(null);
	let tests = $state<Record<number, ProbeState<TestResult>>>({});
	let benchmarks = $state<Record<number, ProbeState<BenchmarkResult>>>({});
	let nextKey = 0;

	const draftModels = (rows: ModelRow[]): DraftModel[] =>
		rows.map((r) => ({ id: r.id, kind: r.kind, thinking: r.thinking, key: nextKey++ }));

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
			providers = data.providers as Provider[];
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

	function applyPreset(preset?: ModelsDevPreset): void {
		if (!preset) {
			draft.presetId = CUSTOM;
			return;
		}
		draft = {
			...draft,
			presetId: preset.id,
			name: draft.name || preset.name,
			kind: preset.kind,
			baseUrl: preset.api,
			models: draftModels(presetModelIds(preset).map((id) => ({ id, kind: 'chat', thinking: [] }))),
			cacheAffinitySeconds: cacheAffinityFor(preset.kind)
		};
	}

	function updateDraft(patch: Partial<Draft>): void {
		const { kind } = patch;
		draft = {
			...draft,
			...(kind && kind !== draft.kind && { cacheAffinitySeconds: cacheAffinityFor(kind) }),
			...patch
		};
	}

	function startEdit(p: Provider): void {
		error = '';
		tests = {};
		benchmarks = {};
		editingId = p.id;
		draft = {
			presetId: CUSTOM,
			name: p.name,
			kind: p.kind,
			baseUrl: p.baseUrl,
			enabled: p.enabled,
			models: draftModels(p.models),
			paths: { ...emptyPaths(), ...Object.fromEntries(p.paths.map((o) => [o.kind, o.path])) },
			cacheAffinitySeconds: p.cacheAffinitySeconds,
			maxInFlight: p.maxInFlight
		};
	}

	const without = <T>(rows: Record<number, T>, key: number) =>
		Object.fromEntries(Object.entries(rows).filter(([k]) => Number(k) !== key));

	function dropProbes(key: number): void {
		tests = without(tests, key);
		benchmarks = without(benchmarks, key);
	}

	function addModel(): void {
		draft.models.push(...draftModels([{ id: '', kind: 'chat', thinking: [] }]));
	}

	function updateModel(key: number, patch: Partial<ModelRow>): void {
		const row = draft.models.find((m) => m.key === key);
		if (!row) return;
		Object.assign(row, patch);
		dropProbes(key);
	}

	function removeModel(key: number): void {
		draft.models = draft.models.filter((m) => m.key !== key);
		dropProbes(key);
	}

	// Sends one real request for the saved provider; the row's result replaces any earlier one.
	async function testModel(key: number): Promise<void> {
		const row = draft.models.find((m) => m.key === key);
		if (!row || !canTestModel(row, editingId)) return;
		tests[key] = { loading: true };
		const data = await request(TEST_MUTATION, {
			providerId: editingId,
			model: row.id.trim(),
			kind: row.kind
		});
		// A row edited or removed meanwhile drops the answer.
		if (!draft.models.some((m) => m.key === key) || !tests[key]?.loading) return;
		if (data) {
			tests[key] = { loading: false, result: data.testProviderModel as TestResult };
		} else {
			tests[key] = { loading: false, error };
			error = '';
		}
	}

	// Streams 5 seconds of output, counted from the first token, from the saved provider's chat model and measures its speed.
	async function benchmarkModel(key: number): Promise<void> {
		const row = draft.models.find((m) => m.key === key);
		if (!row || !canBenchmarkModel(row, editingId)) return;
		benchmarks[key] = { loading: true };
		const data = await request(BENCHMARK_MUTATION, {
			providerId: editingId,
			model: row.id.trim(),
			kind: row.kind
		});
		if (!draft.models.some((m) => m.key === key) || !benchmarks[key]?.loading) return;
		if (data) {
			benchmarks[key] = { loading: false, result: data.benchmarkProviderModel as BenchmarkResult };
		} else {
			benchmarks[key] = { loading: false, error };
			error = '';
		}
	}

	function resetDraft(): void {
		tests = {};
		benchmarks = {};
		error = '';
		editingId = null;
		draft = emptyDraft();
	}

	async function submitDraft(): Promise<boolean> {
		const input = {
			name: draft.name,
			kind: draft.kind,
			baseUrl: draft.baseUrl,
			enabled: draft.enabled,
			models: modelsInput(draft.models),
			paths: pathsInput(draft.paths),
			cacheAffinitySeconds: draft.cacheAffinitySeconds,
			maxInFlight: draft.maxInFlight
		};
		const ok = editingId
			? await mutate('updateProvider', { id: editingId, input })
			: await mutate('createProvider', { input });
		if (ok) resetDraft();
		return ok;
	}

	return {
		get providers() {
			return providers;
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
		get tests() {
			return tests;
		},
		get benchmarks() {
			return benchmarks;
		},
		load,
		applyPreset,
		updateDraft,
		startEdit,
		addModel,
		updateModel,
		removeModel,
		testModel,
		benchmarkModel,
		resetDraft,
		clearError: () => {
			error = '';
		},
		submitDraft,
		deleteProvider: (id: string) => mutate('deleteProvider', { id }),
		addKey: (providerId: string, input: NewKey) => mutate('addProviderKey', { providerId, input }),
		// A blank secret means keep the current one.
		updateKey: (id: string, { secret, ...rest }: KeyPatch) =>
			mutate('updateProviderKey', { id, input: secret ? { ...rest, secret } : rest }),
		deleteKey: (id: string) => mutate('deleteProviderKey', { id })
	};
}
