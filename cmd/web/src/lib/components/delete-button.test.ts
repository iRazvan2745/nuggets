// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { beforeEach, expect, test, vi } from 'vite-plus/test';
import Fixture from './delete-button-fixture.test.svelte';

const m = vi.hoisted(() => ({ del: vi.fn(), goto: vi.fn(), invalidate: vi.fn() }));
vi.mock('#lib/pb/superuser.ts', () => ({ pb: { collection: () => ({ delete: m.del }) } }));
vi.mock('$app/navigation', () => ({ goto: m.goto }));
vi.mock('@tanstack/svelte-query', () => ({ useQueryClient: () => ({ invalidateQueries: m.invalidate }) }));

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
	Object.assign(document.createElement('style'), { textContent: '[popover] { display: block !important }' })
);

beforeEach(() => vi.clearAllMocks());

async function openDialog() {
	render(Fixture);
	await fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
	const dialog = await waitFor(() => {
		const el = document.querySelector<HTMLElement>('[data-slot="alert-dialog-content"]');
		if (!el) throw new Error('no dialog');
		return el;
	});
	expect(dialog.getAttribute('role')).toBe('alertdialog');
	expect(within(dialog).getByText('Delete plan "irazz"?')).toBeTruthy();
	expect(within(dialog).getByText('Its run history goes too.')).toBeTruthy();
	return dialog;
}

test('cancel keeps the record', async () => {
	const dialog = await openDialog();
	await fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
	await new Promise((r) => setTimeout(r, 0));
	expect(m.del).not.toHaveBeenCalled();
	expect(m.goto).not.toHaveBeenCalled();
});

test('confirm deletes, then leaves the page', async () => {
	m.del.mockResolvedValue(true);
	const dialog = await openDialog();
	await fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }));
	await waitFor(() => expect(m.goto).toHaveBeenCalledWith('/plans'));
	expect(m.del).toHaveBeenCalledWith('p1');
	expect(m.invalidate).toHaveBeenCalled();
});

test('a refused delete shows why', async () => {
	m.del.mockRejectedValue(new Error('part of a required relation reference'));
	const dialog = await openDialog();
	await fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }));
	expect((await screen.findByRole('alert')).textContent).toContain('required relation reference');
	expect(m.goto).not.toHaveBeenCalled();
});
