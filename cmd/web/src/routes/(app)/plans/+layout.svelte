<script lang="ts">
    import PlansSidebar from "#lib/components/plans-sidebar.svelte";
    import type { LayoutProps } from "./$types";

    let { children }: LayoutProps = $props();
</script>

<PlansSidebar />
{@render children()}
