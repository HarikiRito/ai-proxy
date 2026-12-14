<script lang="ts">
	import { getContext, onMount } from 'svelte';
	import PageHeader from '#src/components/PageHeader.svelte';
	import { Button } from '#src/components/ui/button/index.js';
	import { Input } from '#src/components/ui/input/index.js';
	import { Label } from '#src/components/ui/label/index.js';
	import { AUTH_FETCH_KEY } from '#src/features/auth/auth.svelte.js';
	import { createSettingsStore, type AuthFetch, type Settings } from './settings.svelte';

	const store = createSettingsStore(getContext<AuthFetch>(AUTH_FETCH_KEY));

	interface Field {
		key: keyof Settings;
		label: string;
		unit: string;
	}

	const sections: { title: string; description: string; fields: Field[] }[] = [
		{
			title: 'Requests',
			description: 'Limits applied to every incoming request.',
			fields: [
				{ key: 'maxBodyBytes', label: 'Max request body', unit: 'bytes' },
				{ key: 'requestTimeoutSeconds', label: 'Request timeout', unit: 'seconds' }
			]
		},
		{
			title: 'Routing',
			description: 'How long requests wait for a free provider key and how long failing keys rest.',
			fields: [
				{ key: 'queueWaitSeconds', label: 'Queue wait', unit: 'seconds' },
				{ key: 'defaultCooldownSeconds', label: 'Default cooldown', unit: 'seconds' }
			]
		}
	];

	let form = $state<Settings | null>(null);
	let saved = $state(false);

	const isDirty = (a: Settings | null, b: Settings | null) =>
		!!a && !!b && (Object.keys(a) as (keyof Settings)[]).some((k) => a[k] !== b[k]);
	const dirty = $derived(isDirty(form, store.settings));

	onMount(() => {
		void store.load().then(() => {
			form = store.settings && { ...store.settings };
		});
	});

	function save(event: SubmitEvent) {
		event.preventDefault();
		if (!form) return;
		saved = false;
		void store.save({ ...form }).then((ok) => {
			saved = ok;
		});
	}
</script>

<div class="mx-auto flex max-w-3xl flex-col gap-6">
	<PageHeader title="Settings" description="Proxy runtime limits." />

	{#if form}
		<form class="flex flex-col gap-6" onsubmit={save}>
			{#each sections as section (section.title)}
				<section class="grid gap-4 border-b pb-6 lg:grid-cols-[1fr_2fr]">
					<div class="flex flex-col gap-1">
						<h2>{section.title}</h2>
						<p class="text-muted-foreground">{section.description}</p>
					</div>
					<div class="flex flex-col gap-4 rounded-lg border bg-card p-4">
						{#each section.fields as field (field.key)}
							<div class="flex flex-col gap-2">
								<Label for="settings-{field.key}">{field.label} ({field.unit})</Label>
								<Input
									id="settings-{field.key}"
									type="number"
									min="1"
									required
									bind:value={form[field.key]}
								/>
							</div>
						{/each}
					</div>
				</section>
			{/each}
			<div class="flex items-center justify-end gap-3">
				{#if store.error}
					<p class="text-sm text-destructive" data-testid="settings-error">{store.error}</p>
				{:else if saved && !dirty}
					<p class="text-sm text-muted-foreground">Saved</p>
				{/if}
				<Button type="submit" disabled={!dirty}>Save</Button>
			</div>
		</form>
	{:else if store.error}
		<p class="text-sm text-destructive" data-testid="settings-error">{store.error}</p>
	{/if}
</div>
