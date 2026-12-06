import { describe, expect, it } from 'vitest'
import keyUsage from '../../views/KeyUsageView.vue?raw'
import userMenu from '../../components/layout/UserMenu.vue?raw'

const entryPoints = [
  ['account menu', userMenu],
  ['API key usage', keyUsage],
]

describe('project navigation', () => {
  it.each(entryPoints)('omits the repository shortcut from %s', (_name, source) => {
    expect(source).not.toMatch(/github\.com|PROJECT_GITHUB_URL|nav\.github|>GitHub</i)
  })
})
