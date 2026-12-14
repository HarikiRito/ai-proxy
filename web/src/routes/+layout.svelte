<script lang="ts">
	import '#src/app.css';
	import { ModeWatcher } from 'mode-watcher';
	import AppSonner from '#src/components/ui/sonner/AppSonner.svelte';

	const { children } = $props();
</script>

<ModeWatcher />

{@render children()}

<AppSonner />
