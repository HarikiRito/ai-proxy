<script lang="ts">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import MenuIcon from '@lucide/svelte/icons/menu';
	import XIcon from '@lucide/svelte/icons/x';
	import AppThemeToggle from '#src/components/ui/AppThemeToggle.svelte';
	import { Button } from '#src/components/ui/button/index.js';
	import { cn } from '#src/utils.js';

	interface Props {
		email?: string;
		onSignOut?: () => void;
		children: Snippet;
	}

	const { email = '', onSignOut, children }: Props = $props();

	const tabs = [
		{ href: '/', label: 'Home' },
		{ href: '/providers', label: 'Providers' },
		{ href: '/proxy-keys', label: 'Proxy keys' },
		{ href: '/virtual-models', label: 'Virtual models' },
		{ href: '/usage', label: 'Usage' },
		{ href: '/settings', label: 'Settings' }
	];

	let menuOpen = $state(false);

	const isActive = (href: string) =>
		href === '/' ? page.url.pathname === '/' : page.url.pathname.startsWith(href);
</script>

<header class="sticky top-0 z-40 border-b bg-background">
	<div class="mx-auto flex h-14 max-w-6xl items-center gap-6 px-4 md:px-6">
		<a href="/" class="flex items-center gap-2 text-[15px] font-semibold">
			<span class="size-5 rounded-md bg-primary" aria-hidden="true"></span>
			ai-proxy
		</a>

		{#if onSignOut}
			<nav class="hidden h-full items-stretch gap-1 lg:flex" aria-label="Main">
				{#each tabs as tab (tab.href)}
					<a
						href={tab.href}
						aria-current={isActive(tab.href) ? 'page' : undefined}
						class={cn(
							'-mb-px flex items-center border-b-2 px-3 text-sm font-medium transition-colors',
							isActive(tab.href)
								? 'border-primary text-foreground'
								: 'border-transparent text-muted-foreground hover:text-foreground'
						)}>{tab.label}</a
					>
				{/each}
			</nav>
		{/if}

		<div class="ml-auto flex items-center gap-2">
			<AppThemeToggle />
			{#if onSignOut}
				<span data-testid="viewer-email" class="hidden text-sm text-muted-foreground md:inline"
					>{email}</span
				>
				<Button variant="outline" size="sm" onclick={onSignOut}>Sign out</Button>
				<Button
					variant="ghost"
					size="icon"
					class="lg:hidden"
					aria-label="Menu"
					aria-expanded={menuOpen}
					onclick={() => (menuOpen = !menuOpen)}
				>
					{#if menuOpen}<XIcon />{:else}<MenuIcon />{/if}
				</Button>
			{/if}
		</div>
	</div>

	{#if onSignOut && menuOpen}
		<nav class="flex flex-col border-t px-2 py-2 lg:hidden" aria-label="Main">
			{#each tabs as tab (tab.href)}
				<a
					href={tab.href}
					aria-current={isActive(tab.href) ? 'page' : undefined}
					onclick={() => (menuOpen = false)}
					class={cn(
						'rounded-md px-3 py-2 text-sm font-medium',
						isActive(tab.href) ? 'bg-accent text-foreground' : 'text-muted-foreground'
					)}>{tab.label}</a
				>
			{/each}
		</nav>
	{/if}
</header>

<main class="mx-auto max-w-6xl px-4 py-6 md:px-6">
	{@render children()}
</main>
