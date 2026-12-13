<script lang="ts">
	import { Button } from '#src/components/ui/button/index.js';
	import { browserClipboard, copyText } from './connect';

	let { label, value }: { label: string; value: string } = $props();
	let copied = $state(false);

	async function copy() {
		copied = await copyText(browserClipboard, value);
	}
</script>

<div class="flex flex-col gap-1">
	<span class="text-sm text-muted-foreground">{label}</span>
	<div class="flex items-start gap-2">
		<code class="min-w-0 flex-1 overflow-x-auto rounded bg-muted p-2 text-sm break-all">
			{value}
		</code>
		<Button variant="outline" size="sm" onclick={() => void copy()}>
			{copied ? 'Copied' : 'Copy'}
		</Button>
	</div>
</div>
