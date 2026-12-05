import { expect, test, type Page } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';

// #1294: the sort picked in a library is kept on return, in a new tab and at phone width, and a saved filter brings its sort back.
const row = (p: Page, name: string) => p.getByRole('region', { name: 'Sort' }).getByRole('button', { name: new RegExp(`^${name}`) });
async function openSort(p: Page) {
	await p.goto('/library?kind=movie');
	await p.getByRole('button', { name: /Sort/ }).first().click();
}

test('the Library keeps the sort picked and saves it with a filter', async ({ page, context }) => {
	await signIn(page, owner());
	await openSort(page);
	await row(page, 'Name').click();
	await expect(row(page, 'Name')).toHaveAttribute('aria-pressed', 'true');
	await expect(page).toHaveURL(/sort=name/);

	// Leave and come back without the sort in the address, then in a new tab.
	await openSort(page);
	await expect(page).not.toHaveURL(/sort=/);
	await expect(row(page, 'Name')).toHaveAttribute('aria-pressed', 'true');
	const tab = await context.newPage();
	await openSort(tab);
	await expect(row(tab, 'Name')).toHaveAttribute('aria-pressed', 'true');
	await tab.close();

	// A sort alone can be saved, and the saved filter brings it back.
	const save = page.getByRole('button', { name: 'Save this filter' }).first();
	await expect(save).toBeEnabled();
	await save.click();
	const dialog = page.locator('dialog[open]').last();
	await dialog.getByRole('textbox').fill('A to Z');
	await dialog.getByRole('button', { name: /^Save/ }).last().click();
	await openSort(page);
	await row(page, 'Added').click();
	await expect(row(page, 'Added')).toHaveAttribute('aria-pressed', 'true');
	await page.getByRole('button', { name: 'A to Z' }).first().click();
	await expect(row(page, 'Name')).toHaveAttribute('aria-pressed', 'true');

	// Phone width opens on the kept sort too.
	await page.setViewportSize({ width: 390, height: 844 });
	await openSort(page);
	await expect(row(page, 'Name')).toHaveAttribute('aria-pressed', 'true');
});
