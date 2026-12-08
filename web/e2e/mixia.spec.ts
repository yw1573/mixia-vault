import { expect, test } from '@playwright/test'

// uid 隔离方案：extraHTTPHeaders 是静态配置，无法每次运行都变；
// 故在 spec 模块加载时生成唯一 uid，用 test.use 覆盖全局配置，
// 每次运行都是全新用户（走 /setup 建库），无需清理 .e2e-data。
const uid = `e2e-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`

test.use({ extraHTTPHeaders: { 'X-Debug-User-ID': uid } })

test('create vault, add group and entry, lock and unlock', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveURL(/#\/setup/)

  await page.getByTestId('password').fill('correct horse battery staple')
  await page.getByTestId('confirm').fill('correct horse battery staple')
  await page.getByRole('button', { name: '创建' }).click()
  await expect(page).toHaveURL(/#\/vault/)

  await page.getByRole('button', { name: '新建分组' }).click()
  await page.getByTestId('dialog-input').fill('Work')
  await page.getByTestId('dialog-confirm').click()

  await page.getByTestId('new-entry').click()
  await expect(page.getByTestId('entry-dialog')).toBeVisible()
  await page.getByTestId('title').fill('GitHub')
  await page.getByTestId('username').fill('alice')
  await page.getByTestId('url').fill('https://github.com')
  await page.getByTestId('password').fill('s3cret')
  await page.getByRole('button', { name: '保存' }).click()
  await expect(page.getByTestId('entry-dialog')).not.toBeVisible()
  // exact 匹配：否则 'GitHub' 会同时命中 url 'https://github.com'，strict 模式报错
  await expect(page.getByText('GitHub', { exact: true })).toBeVisible()

  await page.getByRole('button', { name: '设置' }).click()
  await page.getByRole('button', { name: '锁定密码库' }).click()
  await expect(page).toHaveURL(/#\/unlock/)

  await page.getByTestId('password').fill('correct horse battery staple')
  await page.getByRole('button', { name: '解锁' }).click()
  await expect(page).toHaveURL(/#\/vault/)
})
