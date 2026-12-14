<script lang="ts">
	import type { Snippet } from 'svelte';

	const { message, children }: { message: string; children?: Snippet } = $props();
</script>

<main class="flex min-h-svh items-center justify-center p-4">
	<div class="flex w-full max-w-sm flex-col items-center gap-4 rounded-lg border bg-card p-8">
		<span class="flex items-center gap-2 text-[15px] font-semibold">
			<span class="size-5 rounded-md bg-primary" aria-hidden="true"></span>
			ai-proxy
		</span>
		<p class="text-center text-sm text-muted-foreground" role="status">{message}</p>
		{@render children?.()}
	</div>
</main>
