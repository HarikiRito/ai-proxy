<script lang="ts">
	import { page } from '$app/state';
	import ProviderPage from '#src/features/providers/provider-page.svelte';
</script>

<ProviderPage id={page.params.id} />
