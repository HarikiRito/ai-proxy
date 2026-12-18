import { describe, expect, it, vi } from 'vitest';
import type { ModelsDevPreset } from '#src/features/modelsdev/modelsdev.svelte.js';
import {
	canBenchmarkModel,
	canTestModel,
	capacityOf,
	createProvidersStore,
	formatBenchmark,
	modelsInput,
	opencodeKeysNote,
	type Provider,
	pathsInput,
	setThinkingLevel,
	setThinkingParams
} from './providers.svelte';

const SECRET = 'sk-DISTINCTIVE-secret-abcd1234';

const provider = (over: Partial<Provider> = {}): Provider => ({
	id: 'p1',
	name: 'openai',
	kind: 'openai_compatible',
	baseUrl: 'https://api.openai.com/v1',
	enabled: true,
	models: [],
	paths: [],
	cacheAffinitySeconds: 600,
	maxInFlight: 0,
	capacity: 0,
	keys: [],
	...over
});

const openai: ModelsDevPreset = {
	id: 'openai',
	name: 'OpenAI',
	api: 'https://api.openai.com/v1',
	kind: 'openai_compatible',
	models: [
		{ id: 'gpt-4o', name: 'GPT-4o' },
		{ id: 'text-embedding', name: 'Emb', type: 'embedding' }
	]
};
const anthropic: ModelsDevPreset = {
	id: 'anthropic',
	name: 'Anthropic',
	api: 'https://api.anthropic.com',
	kind: 'anthropic',
	models: []
};

const key = (over = {}) => ({
	id: 'k1',
	name: 'main',
	enabled: true,
	maxInFlight: 4,
	weight: 1,
	maskedKey: '••••1234',
	...over
});

function setup(providers: Provider[] = [], override?: (op: string) => Response | undefined) {
	const calls: { op: string; variables: Record<string, unknown> }[] = [];
	const authFetch = vi.fn((_input: RequestInfo | URL, init?: RequestInit) => {
		const { query, variables } = JSON.parse(init?.body as string);
		const op =
			/\b(createProvider|updateProvider|deleteProvider|addProviderKey|updateProviderKey|deleteProviderKey|testProviderModel|benchmarkProviderModel|providers)\b/.exec(
				query
			)?.[1] ?? '';
		calls.push({ op, variables });
		const res =
			override?.(op) ??
			Response.json({ data: op === 'providers' ? { providers } : { [op]: { id: 'x' } } });
		return Promise.resolve(res);
	});
	return { store: createProvidersStore(authFetch), authFetch, calls };
}

describe('capacityOf', () => {
	it('sums max in flight of enabled keys only', () => {
		expect(
			capacityOf([
				key({ maxInFlight: 4 }),
				key({ maxInFlight: 10, enabled: false }),
				key({ maxInFlight: 2 })
			])
		).toBe(6);
	});
});

describe('serializers', () => {
	it('modelsInput trims, drops blanks and dedupes by id and kind keeping order', () => {
		expect(
			modelsInput([
				{ id: ' a ', kind: 'chat', thinking: [] },
				{ id: '', kind: 'chat', thinking: [] },
				{ id: 'a', kind: 'chat', thinking: [] },
				{ id: 'a', kind: 'decision', thinking: [] }
			])
		).toEqual([
			{ id: 'a', kind: 'chat', thinking: [] },
			{ id: 'a', kind: 'decision', thinking: [] }
		]);
	});

	it('thinking helpers keep canonical order and modelsInput defaults blank params', () => {
		const on = setThinkingLevel(setThinkingLevel([], 'high', true), 'none', true);
		expect(on.map((l) => l.level)).toEqual(['none', 'high']);
		expect(setThinkingLevel(on, 'none', false).map((l) => l.level)).toEqual(['high']);
		const set = setThinkingParams(on, 'high', ' {"reasoning_effort":"high"} ');
		expect(modelsInput([{ id: 'a', kind: 'chat', thinking: set }])[0].thinking).toEqual([
			{ level: 'none', params: '{}' },
			{ level: 'high', params: '{"reasoning_effort":"high"}' }
		]);
	});

	it('pathsInput omits empty overrides', () => {
		expect(
			pathsInput({ chat: ' ', decision: ' /openai/v1/decisions ', transcription: '' })
		).toEqual([{ kind: 'decision', path: '/openai/v1/decisions' }]);
		expect(pathsInput({ chat: '', decision: '', transcription: '' })).toEqual([]);
	});
});

describe('load', () => {
	it('posts the providers query to /graphql and exposes the list', async () => {
		const { store, authFetch } = setup([provider()]);
		await store.load();
		expect(authFetch).toHaveBeenCalledWith('/graphql', expect.objectContaining({ method: 'POST' }));
		expect(store.providers.map((p) => p.name)).toEqual(['openai']);
		expect(store.error).toBe('');
	});

	it.each([
		[401, 'Signed out'],
		[403, 'Access denied'],
		[500, 'Request failed']
	])('maps HTTP %i to "%s" without rejecting', async (status, message) => {
		const { store } = setup([], () => new Response(null, { status }));
		await store.load();
		expect(store.error).toBe(message);
	});

	it('surfaces GraphQL error messages', async () => {
		const { store } = setup([], () =>
			Response.json({ errors: [{ message: 'name already exists' }] })
		);
		await store.load();
		expect(store.error).toBe('name already exists');
	});

	it('surfaces network failures as a message', async () => {
		const store = createProvidersStore(() => Promise.reject(new TypeError('down')));
		await store.load();
		expect(store.error).toBe('Request failed');
	});
});

describe('presets and draft', () => {
	it('applyPreset prefills kind, base URL, cache affinity and name, all still editable', () => {
		const { store } = setup();
		store.applyPreset(anthropic);
		expect(store.draft).toMatchObject({
			presetId: 'anthropic',
			name: 'Anthropic',
			kind: 'anthropic',
			baseUrl: 'https://api.anthropic.com',
			cacheAffinitySeconds: 300
		});
		store.updateDraft({ baseUrl: 'https://proxy.example.com' });
		expect(store.draft.baseUrl).toBe('https://proxy.example.com');
	});

	it('applyPreset fills models with the preset chat models, editable afterwards', () => {
		const { store } = setup();
		store.applyPreset(openai);
		expect(store.draft.models).toMatchObject([{ id: 'gpt-4o', kind: 'chat', thinking: [] }]);
		store.addModel();
		store.updateModel(store.draft.models[1].key, { id: 'mine', kind: 'decision', thinking: [] });
		expect(store.draft.models).toMatchObject([
			{ id: 'gpt-4o', kind: 'chat', thinking: [] },
			{ id: 'mine', kind: 'decision', thinking: [] }
		]);
		store.removeModel(store.draft.models[0].key);
		expect(store.draft.models).toMatchObject([{ id: 'mine', kind: 'decision', thinking: [] }]);
	});

	it('startEdit loads stored models and path overrides', () => {
		const { store } = setup();
		store.startEdit(
			provider({
				models: [{ id: 'a', kind: 'decision', thinking: [] }],
				paths: [{ kind: 'decision', path: '/d' }]
			})
		);
		expect(store.draft.models).toMatchObject([{ id: 'a', kind: 'decision', thinking: [] }]);
		expect(store.draft.paths).toEqual({ chat: '', decision: '/d', transcription: '' });
	});

	it('keeps a typed name when a preset is applied', () => {
		const { store } = setup();
		store.updateDraft({ name: 'my-groq' });
		store.applyPreset(openai);
		expect(store.draft.name).toBe('my-groq');
	});

	it('custom preset keeps whatever address was typed', () => {
		const { store } = setup();
		store.applyPreset(openai);
		store.applyPreset(undefined);
		expect(store.draft).toMatchObject({ presetId: 'custom', baseUrl: 'https://api.openai.com/v1' });
	});
});

describe('submitDraft', () => {
	it('creates the provider from the draft, reloads and resets the draft', async () => {
		const { store, calls } = setup([provider()]);
		store.applyPreset(openai);
		await store.submitDraft();
		expect(calls[0].op).toBe('createProvider');
		expect(calls[0].variables.input).toMatchObject({
			name: 'OpenAI',
			kind: 'openai_compatible',
			baseUrl: 'https://api.openai.com/v1',
			models: [{ id: 'gpt-4o', kind: 'chat', thinking: [] }],
			paths: [],
			cacheAffinitySeconds: 600,
			enabled: true
		});
		expect(calls[1].op).toBe('providers');
		expect(store.providers).toHaveLength(1);
		expect(store.draft.name).toBe('');
	});

	it('updates when editing an existing provider', async () => {
		const { store, calls } = setup();
		store.startEdit(
			provider({
				id: 'p9',
				models: [
					{ id: 'a', kind: 'chat', thinking: [] },
					{ id: 'a', kind: 'chat', thinking: [] }
				],
				maxInFlight: 3
			})
		);
		store.updateDraft({ enabled: false });
		await store.submitDraft();
		expect(calls[0].op).toBe('updateProvider');
		expect(calls[0].variables).toMatchObject({
			id: 'p9',
			input: { enabled: false, models: [{ id: 'a', kind: 'chat', thinking: [] }], maxInFlight: 3 }
		});
	});

	it('keeps the draft and shows the error when the server rejects it', async () => {
		const { store } = setup([], (op) =>
			op === 'createProvider'
				? Response.json({ errors: [{ message: 'base URL must be an http(s) URL with a host' }] })
				: undefined
		);
		store.updateDraft({ name: 'x', baseUrl: 'nope' });
		await store.submitDraft();
		expect(store.error).toContain('base URL');
		expect(store.draft.name).toBe('x');
	});
});

describe('canTestModel', () => {
	it('disables transcription, blank ids and unsaved providers', () => {
		expect(canTestModel({ id: 'm', kind: 'chat', thinking: [] }, 'p1')).toBe(true);
		expect(canTestModel({ id: 'm', kind: 'decision', thinking: [] }, 'p1')).toBe(true);
		expect(canTestModel({ id: 'm', kind: 'transcription', thinking: [] }, 'p1')).toBe(false);
		expect(canTestModel({ id: ' ', kind: 'chat', thinking: [] }, 'p1')).toBe(false);
		expect(canTestModel({ id: 'm', kind: 'chat', thinking: [] }, null)).toBe(false);
	});
});

describe('testModel', () => {
	const result = {
		ok: true,
		status: 200,
		statusText: 'OK',
		latencyMs: 12,
		url: 'https://x.test/chat/completions',
		snippet: '{}'
	};
	const edit = (override?: (op: string) => Response | undefined) => {
		const s = setup([], override);
		s.store.startEdit(
			provider({
				id: 'p9',
				models: [
					{ id: 'm', kind: 'chat', thinking: [] },
					{ id: 'm', kind: 'decision', thinking: [] }
				]
			})
		);
		return { ...s, keys: s.store.draft.models.map((m) => m.key) };
	};

	it('stores the loading state, then the result, per row', async () => {
		const { store, calls, keys } = edit(() =>
			Response.json({ data: { testProviderModel: result } })
		);
		const done = store.testModel(keys[1]);
		expect(store.tests[keys[1]]).toEqual({ loading: true });
		await done;
		expect(store.tests[keys[1]]).toEqual({ loading: false, result });
		expect(store.tests[keys[0]]).toBeUndefined();
		expect(calls[0]).toEqual({
			op: 'testProviderModel',
			variables: { providerId: 'p9', model: 'm', kind: 'decision' }
		});
	});

	it('keeps a failed result as data, and a request failure as a row error', async () => {
		const failed = { ...result, ok: false, status: 401, statusText: 'Unauthorized' };
		const a = edit(() => Response.json({ data: { testProviderModel: failed } }));
		await a.store.testModel(a.keys[0]);
		expect(a.store.tests[a.keys[0]].result?.ok).toBe(false);

		const b = edit(() => Response.json({ errors: [{ message: 'provider has no enabled key' }] }));
		await b.store.testModel(b.keys[0]);
		expect(b.store.tests[b.keys[0]]).toEqual({
			loading: false,
			error: 'provider has no enabled key'
		});
		expect(b.store.error).toBe('');
	});

	it('clears a row result when that row is edited or removed', async () => {
		const { store, keys } = edit(() => Response.json({ data: { testProviderModel: result } }));
		await store.testModel(keys[0]);
		await store.testModel(keys[1]);
		store.updateModel(keys[0], { id: 'other' });
		expect(store.tests[keys[0]]).toBeUndefined();
		store.removeModel(keys[1]);
		expect(store.tests[keys[1]]).toBeUndefined();
	});

	it('does nothing without a saved provider or a model id', async () => {
		const { store, calls } = setup();
		store.addModel();
		await store.testModel(store.draft.models[0].key);
		expect(calls).toEqual([]);
	});
});

describe('benchmarkModel', () => {
	const result = {
		ok: true,
		ttftMs: 380,
		durationMs: 5000,
		tokens: 210,
		tokensPerSec: 42.1,
		approx: false,
		url: 'https://x.test/chat/completions',
		snippet: 'one, two'
	};
	const edit = (override?: (op: string) => Response | undefined) => {
		const s = setup([], override);
		s.store.startEdit(
			provider({
				id: 'p9',
				models: [
					{ id: 'm', kind: 'chat', thinking: [] },
					{ id: 'd', kind: 'decision', thinking: [] }
				]
			})
		);
		return { ...s, keys: s.store.draft.models.map((m) => m.key) };
	};

	it('only chat models of a saved provider can be benchmarked', () => {
		expect(canBenchmarkModel({ id: 'm', kind: 'chat', thinking: [] }, 'p1')).toBe(true);
		expect(canBenchmarkModel({ id: 'm', kind: 'decision', thinking: [] }, 'p1')).toBe(false);
		expect(canBenchmarkModel({ id: 'm', kind: 'chat', thinking: [] }, null)).toBe(false);
	});

	it('stores the loading state, then the result, per row', async () => {
		const { store, calls, keys } = edit(() =>
			Response.json({ data: { benchmarkProviderModel: result } })
		);
		const done = store.benchmarkModel(keys[0]);
		expect(store.benchmarks[keys[0]]).toEqual({ loading: true });
		await done;
		expect(store.benchmarks[keys[0]]).toEqual({ loading: false, result });
		expect(store.tests[keys[0]]).toBeUndefined();
		expect(calls[0]).toEqual({
			op: 'benchmarkProviderModel',
			variables: { providerId: 'p9', model: 'm', kind: 'chat' }
		});
	});

	it('keeps a request failure as a row error', async () => {
		const { store, keys } = edit(() =>
			Response.json({ errors: [{ message: 'provider has no enabled key' }] })
		);
		await store.benchmarkModel(keys[0]);
		expect(store.benchmarks[keys[0]]).toEqual({
			loading: false,
			error: 'provider has no enabled key'
		});
		expect(store.error).toBe('');
	});

	it('does not run for non-chat rows and clears results when the row changes', async () => {
		const { store, calls, keys } = edit(() =>
			Response.json({ data: { benchmarkProviderModel: result } })
		);
		await store.benchmarkModel(keys[1]);
		expect(calls).toEqual([]);
		await store.benchmarkModel(keys[0]);
		store.updateModel(keys[0], { id: 'other' });
		expect(store.benchmarks[keys[0]]).toBeUndefined();
	});

	it('formats the speed line and flags approximate counts', () => {
		expect(formatBenchmark(result)).toBe('42.1 tok/s - TTFT 380 ms - 210 tokens in 5.0 s');
		expect(formatBenchmark({ ...result, approx: true })).toContain('(approx)');
	});
});

describe('provider and key mutations', () => {
	it('deleteProvider and deleteKey send ids and reload', async () => {
		const { store, calls } = setup();
		await store.deleteProvider('p1');
		await store.deleteKey('k1');
		expect(calls.map((c) => c.op)).toEqual([
			'deleteProvider',
			'providers',
			'deleteProviderKey',
			'providers'
		]);
		expect(calls[0].variables).toEqual({ id: 'p1' });
		expect(calls[2].variables).toEqual({ id: 'k1' });
	});

	it('addKey sends the secret once and never retains it in store state', async () => {
		const { store, calls } = setup([provider({ keys: [key()] })]);
		await store.addKey('p1', {
			name: 'main',
			secret: SECRET,
			maxInFlight: 4,
			weight: 1
		});
		expect(calls[0].op).toBe('addProviderKey');
		expect(JSON.stringify(calls[0].variables)).toContain(SECRET);
		const state = JSON.stringify({
			providers: store.providers,
			draft: store.draft,
			error: store.error
		});
		expect(state).not.toContain(SECRET);
	});

	it('updateKey sends only the given fields, a new secret replaces the key', async () => {
		const { store, calls } = setup();
		await store.updateKey('k1', { secret: SECRET, enabled: false });
		expect(calls[0]).toEqual({
			op: 'updateProviderKey',
			variables: { id: 'k1', input: { secret: SECRET, enabled: false } }
		});
		expect(JSON.stringify({ p: store.providers, e: store.error })).not.toContain(SECRET);
	});
});

describe('updateKey', () => {
	it('omits a blank secret so the current one is kept', async () => {
		const { store, calls } = setup();
		await store.updateKey('k1', {
			name: 'n',
			secret: '',
			maxInFlight: 2,
			weight: 3,
			enabled: true
		});
		expect(calls[0].variables).toEqual({
			id: 'k1',
			input: { name: 'n', maxInFlight: 2, weight: 3, enabled: true }
		});
	});

	it('sends a non-empty secret', async () => {
		const { store, calls } = setup();
		await store.updateKey('k1', { secret: SECRET, weight: 2 });
		expect(calls[0].variables).toEqual({ id: 'k1', input: { secret: SECRET, weight: 2 } });
	});
});

describe('error clearing', () => {
	const failing = () => Response.json({ errors: [{ message: 'boom' }] });

	it.each([
		['resetDraft', (s: ReturnType<typeof setup>['store']) => s.resetDraft()],
		['startEdit', (s: ReturnType<typeof setup>['store']) => s.startEdit(provider())],
		['clearError', (s: ReturnType<typeof setup>['store']) => s.clearError()]
	])('%s clears a stale error', async (_name, action) => {
		const { store } = setup([], failing);
		await store.load();
		expect(store.error).toBe('boom');
		action(store);
		expect(store.error).toBe('');
	});
});

describe('opencodeKeysNote', () => {
	it('shows for opencode.ai with several keys only', () => {
		const url = 'https://opencode.ai/inference/go/v1';
		expect(opencodeKeysNote(url, 2)).toContain('per session and per account');
		expect(opencodeKeysNote(url, 1)).toBeNull();
		expect(opencodeKeysNote('https://opencode.ai.evil.test/v1', 3)).toBeNull();
		expect(opencodeKeysNote('not a url', 3)).toBeNull();
	});
});
