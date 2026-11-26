// @vitest-environment jsdom
import { render, screen, within } from '@testing-library/svelte';
import { createAgent } from '@ui-sdk/svelte/agent';
import { expect, test } from 'vite-plus/test';
import Fixture from './sidebar-fixture.test.svelte';

globalThis.ResizeObserver ??= class {
	observe() {}
	unobserve() {}
	disconnect() {}
};

const agent = createAgent();

test('renders a labelled nav with header, items and footer', () => {
	render(Fixture);
	const nav = screen.getByRole('navigation', { name: 'Instances' });
	const links = within(nav).getAllByRole('link');
	expect(links.map((a) => a.getAttribute('href'))).toEqual(['/instances/a', '/instances/b']);
	expect(within(nav).getByRole('link', { name: 'Alpha id-a' })).toBeTruthy();
	expect(within(nav).getByRole('link', { name: 'Online: Beta' })).toBeTruthy();
	expect(screen.getAllByRole('separator')).toHaveLength(2);
	expect(screen.getByRole('button', { name: 'Sign out' })).toBeTruthy();
	const back = screen.getByRole('link', { name: 'Instances (Back to menu)' });
	expect(back.getAttribute('href')).toBe('/');
	expect(nav.contains(back)).toBe(false);
});

test('only the current item has aria-current', () => {
	render(Fixture);
	const nav = screen.getByRole('navigation', { name: 'Instances' });
	const [alpha, beta] = within(nav).getAllByRole('link');
	expect(alpha.hasAttribute('aria-current')).toBe(false);
	expect(beta.getAttribute('aria-current')).toBe('page');
});

test('every component an agent sees is named', () => {
	render(Fixture);
	for (const entry of agent.snapshot().filter((e) => !e.offPage && e.component !== 'more')) {
		expect(entry.label, `${entry.component} ${entry.ref} has no name`).toBeTruthy();
	}
});
