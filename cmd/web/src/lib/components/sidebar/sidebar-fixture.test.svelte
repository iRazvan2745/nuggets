<script lang="ts">
    import { Sidebar, SidebarItem } from "./index.ts";
</script>

<Sidebar label="Instances" back={{ href: "/", label: "Back to menu" }}>
    {#snippet header()}Instances{/snippet}
    {#snippet footer()}<button>Sign out</button>{/snippet}
    <SidebarItem href="/instances/a" description="id-a">Alpha</SidebarItem>
    <SidebarItem href="/instances/b" current>
        {#snippet leading()}<span class="sr-only">Online:</span>{/snippet}
        Beta
    </SidebarItem>
</Sidebar>
