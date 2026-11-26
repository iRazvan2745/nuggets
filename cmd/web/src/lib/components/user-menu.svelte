<script lang="ts">
    import ChevronsUpDown from "@lucide/svelte/icons/chevrons-up-down";
    import CircleUser from "@lucide/svelte/icons/circle-user";
    import Database from "@lucide/svelte/icons/database";
    import LogOut from "@lucide/svelte/icons/log-out";
    import Settings from "@lucide/svelte/icons/settings";
    import {
        Menu,
        MenuContent,
        MenuItem,
        MenuItemIcon,
        MenuSeparator,
        MenuTrigger,
    } from "@ui-sdk/svelte/menu";
    import { pb } from "#lib/pb/superuser.ts";

    const email = pb.authStore.record?.email ?? "Account";
    // PocketBase's own dashboard, served by the hub beside this app.
    const links = [
        { href: "/_/", label: "Admin", icon: Database },
        { href: "/_/#/settings", label: "Settings", icon: Settings },
    ];
</script>

<Menu>
    <MenuTrigger
        aria-label={`Account: ${email}`}
        class="flex w-full items-center gap-2 px-4 py-5 text-sm hover:bg-muted focus-visible:bg-muted data-open:bg-muted"
    >
        <CircleUser
            class="size-4 shrink-0 text-muted-foreground"
            aria-hidden="true"
        />
        <span class="min-w-0 flex-1 truncate text-left">{email}</span>
        <ChevronsUpDown
            class="size-4 shrink-0 text-muted-foreground"
            aria-hidden="true"
        />
    </MenuTrigger>
    <MenuContent side="top" align="start" sideOffset={6}>
        {#each links as l (l.href)}
            <MenuItem>
                {#snippet render({ props })}
                    <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- not a SvelteKit route -->
                    <a {...props} href={l.href} target="_blank" rel="noopener">
                        <MenuItemIcon><l.icon /></MenuItemIcon>
                        {l.label}
                    </a>
                {/snippet}
            </MenuItem>
        {/each}
        <MenuSeparator />
        <!-- the app layout redirects to /login once the session is gone -->
        <MenuItem value="sign-out" onSelect={() => pb.authStore.clear()}>
            <MenuItemIcon><LogOut /></MenuItemIcon>
            Sign out
        </MenuItem>
    </MenuContent>
</Menu>
