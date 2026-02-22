import { test, expect } from '@playwright/test'

test.describe('Topics', () => {
  test('shows topics list page', async ({ page }) => {
    await page.goto('/#/topics')
    await expect(page.getByRole('heading', { name: 'Topics' })).toBeVisible()
    // Either empty state or a table should appear
    await expect(
      page.getByText('No topics yet').or(page.getByRole('table'))
    ).toBeVisible()
  })

  test('navigates to create topic form', async ({ page }) => {
    await page.goto('/#/topics')
    await page.getByRole('link', { name: /New Topic/i }).click()
    await expect(page).toHaveURL(/#\/topics\/new/)
    await expect(page.getByRole('heading', { name: 'Create Topic' })).toBeVisible()
  })

  test('shows validation error for invalid topic name', async ({ page }) => {
    await page.goto('/#/topics/new')
    await page.getByLabel(/Name/i).fill('INVALID_NAME')
    await page.getByRole('button', { name: /Create Topic/i }).click()
    // Either HTML5 validation or a visible error message
    const nameInput = page.getByLabel(/Name/i)
    const isInvalid = await nameInput.evaluate((el: HTMLInputElement) => !el.validity.valid)
    expect(isInvalid).toBe(true)
  })
})
