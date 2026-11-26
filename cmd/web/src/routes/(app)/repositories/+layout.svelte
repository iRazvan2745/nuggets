<script lang="ts">
    import RepositoriesSidebar from "#lib/components/repositories-sidebar.svelte";
    import type { LayoutProps } from "./$types";

    let { children }: LayoutProps = $props();
</script>

<RepositoriesSidebar />
{@render children()}
