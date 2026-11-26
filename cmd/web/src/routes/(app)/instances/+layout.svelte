<script lang="ts">
    import InstanceSidebar from "#lib/components/instance-sidebar.svelte";
    import type { LayoutProps } from "./$types";

    let { children }: LayoutProps = $props();
</script>

<InstanceSidebar />
{@render children()}
