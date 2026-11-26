<script lang="ts">
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import { Sidebar, SidebarItem } from '#lib/components/sidebar/index.ts';
	import UserMenu from '#lib/components/user-menu.svelte';
</script>

<!-- Runs join here once they have a page. -->
<Sidebar label="Menu">
	{#snippet header()}
		<div class="-ml-2 flex items-center gap-1">
			<!-- decorative: the name is right beside it -->
			<img src="/nugget.png" alt="" height="20" width="20" />
			<span>Nuggets</span>
		</div>
	{/snippet}
	<SidebarItem href={resolve('/(app)')} current={page.route.id === '/(app)'}>Overview</SidebarItem>
	<SidebarItem href={resolve('/(app)/instances')}>Instances</SidebarItem>
	<SidebarItem href={resolve('/(app)/plans')}>Plans</SidebarItem>
	<SidebarItem href={resolve('/(app)/repositories')}>Repositories</SidebarItem>
	{#snippet footer()}<UserMenu />{/snippet}
</Sidebar>
