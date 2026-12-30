import { expect, test } from '@playwright/test'

// 英文环境：按浏览器语言自动显示英文界面，并可在设置页切换为中文
const uid = `e2e-i18n-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`

test.use({ locale: 'en-US', extraHTTPHeaders: { 'Ugreen-User-ID': uid } })

test('renders English UI by default and switches language at runtime', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveURL(/#\/setup/)
  await expect(page.getByRole('heading', { name: 'Create Vault' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'en-US')
  // 文件选择控件文案同样本地化（不显示浏览器原生的“选择文件”）
  await expect(page.getByText('Choose File')).toBeVisible()
  await expect(page.getByText('No file chosen')).toBeVisible()
  await expect(page.getByText('选择文件')).toHaveCount(0)

  await page.getByTestId('password').fill('correct horse battery staple')
  await page.getByTestId('confirm').fill('correct horse battery staple')
  await page.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(page).toHaveURL(/#\/vault/)
  await expect(page.getByRole('button', { name: 'New Entry' })).toBeVisible()
  await expect(page.getByTestId('statusbar')).toContainText('Total entries')

  // 设置页切到简体中文，立即生效
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await expect(page).toHaveURL(/#\/settings/)
  await page.getByTestId('locale-select').selectOption('zh-CN')
  await expect(page.getByRole('heading', { name: '设置' })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN')
  await expect(page.getByText('空闲自动锁定秒数')).toBeVisible()

  // 刷新后保持用户选择的中文（localStorage 持久化）；刷新触发 pagehide 锁定，回到解锁页
  await page.reload()
  await expect(page).toHaveURL(/#\/unlock/)
  await expect(page.getByRole('heading', { name: '解锁密码库' })).toBeVisible()
  await page.getByTestId('password').fill('correct horse battery staple')
  await page.getByRole('button', { name: '解锁' }).click()
  await expect(page).toHaveURL(/#\/vault/)
  await expect(page.getByRole('button', { name: '新建条目' })).toBeVisible()

  // 切回英文
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await page.getByTestId('locale-select').selectOption('en-US')
  await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible()
})
