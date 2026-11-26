<script lang="ts">
    import Server from "@lucide/svelte/icons/server";
    import { resolve } from "$app/paths";
    import { Sidebar, SidebarItem } from "#lib/components/sidebar/index.ts";
</script>

<!-- Runs join here once they have a page. -->
<Sidebar label="Menu">
    {#snippet header()}
        <div class="flex items-center gap-1 -ml-2">
            <img src="nugget.png" height="20" width="20" />
            <span>Nuggets</span>
        </div>
    {/snippet}
    <SidebarItem href={resolve("/(app)/instances")}>Instances</SidebarItem>
    <SidebarItem href={resolve("/(app)/plans")}>Plans</SidebarItem>
    <SidebarItem href={resolve("/(app)/repositories")}>Repositories</SidebarItem>
</Sidebar>
