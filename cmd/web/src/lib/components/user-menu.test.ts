// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor, within } from "@testing-library/svelte";
import { createAgent } from "@ui-sdk/svelte/agent";
import { expect, test, vi } from "vite-plus/test";
import UserMenu from "./user-menu.svelte";

const m = vi.hoisted(() => ({ clear: vi.fn() }));
vi.mock("#lib/pb/superuser.ts", () => ({
  pb: { authStore: { record: { email: "admin@test.local" }, clear: m.clear } },
}));

// jsdom has no top layer: stub popovers and show them, per ui-sdk's testing guide.
HTMLElement.prototype.showPopover = function () {};
HTMLElement.prototype.hidePopover = function () {};
Element.prototype.getAnimations = () => [];
Element.prototype.scrollIntoView = function () {};
Element.prototype.checkVisibility = () => true;
Element.prototype.getClientRects = () => [] as unknown as DOMRectList;
document.elementFromPoint = () => null;
document.elementsFromPoint = () => [];
document.head.append(
  Object.assign(document.createElement("style"), {
    textContent: "[popover] { display: block !important }",
  }),
);

async function open() {
  render(UserMenu);
  await fireEvent.click(screen.getByRole("button", { name: "Account: admin@test.local" }));
  return waitFor(() => screen.getByRole("menu"));
}

test("links to the Admin and its settings", async () => {
  const menu = await open();
  const href = (name: string) => within(menu).getByRole("menuitem", { name }).getAttribute("href");
  expect(href("Admin")).toBe("/_/");
  expect(href("Settings")).toBe("/_/#/settings");
});

test("sign out clears the session", async () => {
  const menu = await open();
  await fireEvent.click(within(menu).getByRole("menuitem", { name: "Sign out" }));
  await waitFor(() => expect(m.clear).toHaveBeenCalled());
});

test("every component an agent sees is named", async () => {
  const agent = createAgent();
  await open();
  for (const entry of agent.snapshot().filter((e) => !e.offPage && e.component !== "more")) {
    expect(entry.label, `${entry.component} ${entry.ref} has no name`).toBeTruthy();
  }
});
