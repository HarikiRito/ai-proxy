import { describe, expect, it, vi } from 'vitest';
import {
	addEntry,
	addTier,
	affinityWarning,
	createVirtualModelsStore,
	type DraftTier,
	draftFromModel,
	formatDropParams,
	modelSuggestions,
	moveTier,
	type ProviderOption,
	parseDropParams,
	providerOptionsFor,
	removeEntry,
	removeTier,
	toInput,
	updateEntry,
	type VirtualModel
} from './virtualmodels.svelte';

const tier = (...models: string[]): DraftTier => ({
	enabled: true,
	entries: models.map((model) => ({ providerId: 'p1', model, weight: 1, dropParams: '' }))
});
const names = (tiers: DraftTier[]) => tiers.map((t) => t.entries.map((e) => e.model).join(','));

const providers: ProviderOption[] = [
	{
		id: 'p1',
		name: 'openai',
		kind: 'openai_compatible',
		models: ['m1'],
		enabled: true,
		cacheAffinitySeconds: 0
	},
	{
		id: 'p2',
		name: 'claude',
		kind: 'anthropic',
		models: ['m1'],
		enabled: true,
		cacheAffinitySeconds: 0
	},
	{
		id: 'p4',
		name: 'sleepy',
		kind: 'openai_compatible',
		models: ['m1'],
		enabled: false,
		cacheAffinitySeconds: 0
	}
];

const wireProviders = providers.map((p) => ({ ...p, models: p.models.map((id) => ({ id })) }));

const model = (over: Partial<VirtualModel> = {}): VirtualModel => ({
	id: 'm1',
	name: 'smart',
	kind: 'chat',
	strategy: 'weighted_round_robin',
	cacheAffinity: false,
	thinking: '',
	tiers: [
		{
			priority: 0,
			enabled: true,
			entries: [
				{
					id: 'e1',
					providerId: 'p1',
					providerName: 'openai',
					model: 'gpt-5',
					weight: 3,
					dropParams: [],
					status: 'ok'
				}
			]
		}
	],
	createdAt: '',
	updatedAt: '',
	...over
});

describe('tier helpers', () => {
	it('addTier appends an empty tier with one blank entry', () => {
		const out = addTier([tier('a')]);
		expect(out).toHaveLength(2);
		expect(out[1].entries).toEqual([{ providerId: '', model: '', weight: 1, dropParams: '' }]);
	});

	it('removeTier drops the tier and keeps the order of the rest', () => {
		expect(names(removeTier([tier('a'), tier('b'), tier('c')], 1))).toEqual(['a', 'c']);
	});

	it('moveTier swaps with the neighbour and ignores moves off the ends', () => {
		const tiers = [tier('a'), tier('b'), tier('c')];
		expect(names(moveTier(tiers, 2, 'up'))).toEqual(['a', 'c', 'b']);
		expect(names(moveTier(tiers, 0, 'down'))).toEqual(['b', 'a', 'c']);
		expect(names(moveTier(tiers, 0, 'up'))).toEqual(['a', 'b', 'c']);
		expect(names(moveTier(tiers, 2, 'down'))).toEqual(['a', 'b', 'c']);
	});

	it('entry helpers only touch the addressed tier and never mutate the input', () => {
		const tiers = [tier('a'), tier('b')];
		const added = addEntry(tiers, 1);
		expect(names(added)).toEqual(['a', 'b,']);
		const edited = updateEntry(added, 1, 1, { model: 'x', weight: 4 });
		expect(edited[1].entries[1]).toEqual({ providerId: '', model: 'x', weight: 4, dropParams: '' });
		expect(names(removeEntry(edited, 1, 0))).toEqual(['a', 'x']);
		expect(names(tiers)).toEqual(['a', 'b']);
	});
});

describe('providerOptionsFor', () => {
	it('chat offers every enabled provider, never a disabled one', () => {
		expect(providerOptionsFor('chat', providers).map((p) => p.id)).toEqual(['p1', 'p2']);
	});

	it.each(['transcription', 'decision'] as const)(
		'%s offers only enabled openai_compatible providers',
		(kind) => {
			expect(providerOptionsFor(kind, providers).map((p) => p.id)).toEqual(['p1']);
		}
	);
});

describe('draft mapping', () => {
	it('draftFromModel then toInput round-trips, and update has no name', () => {
		const draft = draftFromModel(model());
		expect(toInput(draft, false)).toEqual({
			name: 'smart',
			kind: 'chat',
			strategy: 'weighted_round_robin',
			cacheAffinity: false,
			thinking: '',
			tiers: [
				{
					enabled: true,
					entries: [{ providerId: 'p1', model: 'gpt-5', weight: 3, dropParams: [] }]
				}
			]
		});
		expect(toInput(draftFromModel(model({ thinking: 'high' })), true).thinking).toBe('high');
		expect(toInput(draft, true)).not.toHaveProperty('name');
	});
});

function setup(over?: (op: string) => Response | undefined) {
	const calls: { query: string; variables: Record<string, unknown> }[] = [];
	const authFetch = vi.fn((_input: RequestInfo | URL, init?: RequestInit) => {
		const { query, variables } = JSON.parse(init?.body as string);
		calls.push({ query, variables });
		const op =
			/\b(createVirtualModel|updateVirtualModel|deleteVirtualModel|setVirtualModelTierEnabled|virtualModels)\b/.exec(
				query
			)?.[1];
		return Promise.resolve(
			over?.(op ?? '') ??
				Response.json({
					data:
						op === 'virtualModels'
							? { virtualModels: [model()], providers: wireProviders }
							: { [op ?? '']: {} }
				})
		);
	});
	return { store: createVirtualModelsStore(authFetch), calls };
}

describe('store', () => {
	it('load fetches virtual models and providers', async () => {
		const { store } = setup();
		await store.load();
		expect(store.models.map((m) => m.name)).toEqual(['smart']);
		expect(store.providers).toHaveLength(3);
		expect(store.error).toBe('');
	});

	it('submit creates with the full draft, reloads and resets', async () => {
		const { store, calls } = setup();
		store.updateDraft({ name: 'fresh', strategy: 'priority_overflow', cacheAffinity: false });
		store.updateEntry(0, 0, { providerId: 'p1', model: 'gpt-5', weight: 2 });
		expect(await store.submit()).toBe(true);
		expect(calls[0].variables).toEqual({
			input: {
				name: 'fresh',
				kind: 'chat',
				strategy: 'priority_overflow',
				cacheAffinity: false,
				thinking: '',
				tiers: [
					{
						enabled: true,
						entries: [{ providerId: 'p1', model: 'gpt-5', weight: 2, dropParams: [] }]
					}
				]
			}
		});
		expect(calls[0].query).toContain('createVirtualModel');
		expect(calls[1].query).toContain('virtualModels');
		expect(store.draft.name).toBe('');
		expect(store.editingId).toBeNull();
	});

	it('submit while editing updates by id and never sends the name', async () => {
		const { store, calls } = setup();
		store.startEdit(model());
		store.updateDraft({ name: 'renamed' });
		expect(store.editingId).toBe('m1');
		expect(await store.submit()).toBe(true);
		expect(calls[0].query).toContain('updateVirtualModel');
		expect(calls[0].variables.id).toBe('m1');
		expect(calls[0].variables.input).not.toHaveProperty('name');
	});

	it('switching to transcription clears providers that cannot transcribe', async () => {
		const { store } = setup();
		await store.load();
		store.updateDraft({ kind: 'chat' });
		store.addEntry(0);
		store.updateEntry(0, 0, { providerId: 'p1' });
		store.updateEntry(0, 1, { providerId: 'p2' });
		store.updateDraft({ kind: 'transcription' });
		expect(store.draft.tiers[0].entries.map((e) => e.providerId)).toEqual(['p1', '']);
		expect(store.providerOptions.map((p) => p.id)).toEqual(['p1']);
	});

	it('providerLabel flags a selected provider that is disabled or gone, keeping its name', async () => {
		const { store } = setup();
		await store.load();
		store.startEdit(
			model({
				tiers: [
					{
						priority: 0,
						enabled: true,
						entries: [
							{
								id: 'e1',
								providerId: 'p4',
								providerName: 'sleepy',
								model: 'a',
								weight: 1,
								dropParams: [],
								status: 'provider_disabled'
							},
							{
								id: 'e2',
								providerId: 'gone',
								providerName: '',
								model: 'b',
								weight: 1,
								dropParams: [],
								status: 'provider_missing'
							}
						]
					}
				]
			})
		);
		expect(store.providerLabel('p1')).toBe('openai');
		expect(store.providerLabel('p4')).toBe('sleepy (unavailable)');
		expect(store.providerLabel('gone')).toBe('Unknown provider (unavailable)');
		expect(store.providerLabel('')).toBe('Provider');
	});

	it('keeps the error of a failed reload after a successful save', async () => {
		const { store } = setup((op) =>
			op === 'virtualModels' ? new Response('', { status: 500 }) : undefined
		);
		store.updateDraft({ name: 'fresh' });
		store.updateEntry(0, 0, { providerId: 'p1', model: 'gpt-5' });
		expect(await store.submit()).toBe(true);
		expect(store.error).toBe('Request failed');
	});

	it('startCreate and startEdit clear a previous error', async () => {
		const { store } = setup(() => new Response('', { status: 401 }));
		await store.load();
		expect(store.error).toBe('Signed out');
		store.startCreate();
		expect(store.error).toBe('');
		await store.load();
		store.startEdit(model());
		expect(store.error).toBe('');
	});

	it('remove deletes by id and reloads', async () => {
		const { store, calls } = setup();
		expect(await store.remove('m1')).toBe(true);
		expect(calls[0].variables).toEqual({ id: 'm1' });
		expect(calls[1].query).toContain('virtualModels');
	});

	it('setTierEnabled flips the tier at once, sends the mutation and reloads', async () => {
		const { store, calls } = setup();
		await store.load();
		const pending = store.setTierEnabled('m1', 0, false);
		expect(store.models[0].tiers[0].enabled).toBe(false);
		expect(await pending).toBeNull();
		expect(calls[1].query).toContain('setVirtualModelTierEnabled');
		expect(calls[1].variables).toEqual({ id: 'm1', priority: 0, enabled: false });
		expect(calls[2].query).toContain('virtualModels');
	});

	it('setTierEnabled restores only that tier and returns the error without keeping it', async () => {
		const two = model();
		two.tiers = [two.tiers[0], { ...two.tiers[0], priority: 1 }];
		const { store } = setup((op) =>
			op === 'setVirtualModelTierEnabled'
				? Response.json({ errors: [{ message: 'tier not found' }] })
				: op === 'virtualModels'
					? Response.json({ data: { virtualModels: [two], providers: wireProviders } })
					: undefined
		);
		await store.load();
		const failing = store.setTierEnabled('m1', 0, false);
		expect(await failing).toBe('tier not found');
		expect(store.models[0].tiers.map((t) => t.enabled)).toEqual([true, true]);
		expect(store.error).toBe('');
	});

	it('setTierEnabled ignores a second toggle of the same tier while pending, not other tiers', async () => {
		const two = model();
		two.tiers = [two.tiers[0], { ...two.tiers[0], priority: 1 }];
		const { store, calls } = setup((op) =>
			op === 'virtualModels'
				? Response.json({ data: { virtualModels: [two], providers: wireProviders } })
				: undefined
		);
		await store.load();
		const first = store.setTierEnabled('m1', 0, false);
		expect(store.isTierPending('m1', 0)).toBe(true);
		expect(store.isTierPending('m1', 1)).toBe(false);
		expect(await store.setTierEnabled('m1', 0, true)).not.toBeNull();
		const other = store.setTierEnabled('m1', 1, false);
		await Promise.all([first, other]);
		expect(store.isTierPending('m1', 0)).toBe(false);
		expect(calls.filter((c) => c.query.includes('setVirtualModelTierEnabled'))).toHaveLength(2);
	});

	it('saving the form keeps a disabled tier disabled', async () => {
		const { store, calls } = setup();
		store.startEdit(
			model({
				tiers: [
					{ ...model().tiers[0], enabled: false },
					{ ...model().tiers[0], priority: 1 }
				]
			})
		);
		store.setDraftTierEnabled(1, false);
		store.updateEntry(0, 0, { weight: 5 });
		await store.submit();
		const input = calls[0].variables.input as { tiers: { enabled: boolean }[] };
		expect(input.tiers.map((t) => t.enabled)).toEqual([false, false]);
	});

	it('maps 401, 403 and the first GraphQL error without rejecting', async () => {
		for (const [status, message] of [
			[401, 'Signed out'],
			[403, 'Access denied']
		] as const) {
			const { store } = setup(() => new Response('', { status }));
			await store.load();
			expect(store.error).toBe(message);
		}
		const gql = setup((op) =>
			op === 'createVirtualModel'
				? Response.json({ errors: [{ message: 'name already exists' }, { message: 'other' }] })
				: undefined
		);
		expect(await gql.store.submit()).toBe(false);
		expect(gql.store.error).toBe('name already exists');
		const down = createVirtualModelsStore(() => Promise.reject(new Error('offline')));
		await expect(down.load()).resolves.toBeUndefined();
		expect(down.error).toBe('Request failed');
	});
});

describe('modelSuggestions', () => {
	it("suggests the selected provider's stored models", () => {
		expect(modelSuggestions(providers, 'p1')).toEqual(['m1']);
	});

	it('suggests nothing for an unknown provider', () => {
		expect(modelSuggestions(providers, 'nope')).toEqual([]);
	});
});

describe('affinityWarning', () => {
	const provs = [
		{ ...providers[0], cacheAffinitySeconds: 600 },
		{ ...providers[1], cacheAffinitySeconds: 0 }
	];
	it('warns only with affinity on, several targets and a lock lifetime', () => {
		expect(affinityWarning(true, ['p1', 'p1'], provs)).toContain('2 targets');
		expect(affinityWarning(true, ['p1', 'p1'], provs)).toContain('600s');
		expect(affinityWarning(false, ['p1', 'p1'], provs)).toBeNull();
		expect(affinityWarning(true, ['p1', ''], provs)).toBeNull();
		expect(affinityWarning(true, ['p2', 'p2'], provs)).toBeNull();
	});
});

describe('drop params text', () => {
	it('parses comma separated names: trim, drop blanks, dedupe', () => {
		expect(parseDropParams(' a, b ,,a,  ')).toEqual(['a', 'b']);
		expect(parseDropParams('')).toEqual([]);
	});

	it('round trips through the draft and submits a list', () => {
		expect(formatDropParams(['a', 'b'])).toBe('a, b');
		const d = { ...draftFromModel(model()), name: 'n' };
		d.tiers[0].entries[0].dropParams = 'top_k, top_k';
		expect(toInput(d, true).tiers[0].entries[0].dropParams).toEqual(['top_k']);
	});
});
