<script lang="ts">
    import { page } from "$app/state";
    import PlanForm from "#lib/components/plan-form.svelte";
</script>

<main class="flex min-w-0 flex-1 flex-col gap-6 p-6">
    <h1 class="text-xl font-semibold">New plan</h1>
    <!-- ?instance= preselects it, when coming from an instance page -->
    <PlanForm instance={page.url.searchParams.get("instance") ?? undefined} />
</main>
