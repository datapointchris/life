import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import HomeView from '../HomeView.vue'
import { PROJECT_LINKS, SERVICE_LINKS } from '@/config/homeLinks'

describe('HomeView', () => {
  it('renders heading and tagline', () => {
    const wrapper = mount(HomeView)
    expect(wrapper.text()).toContain('Chris Birch')
    expect(wrapper.text()).toContain('Data Engineer')
    expect(wrapper.text()).toContain('Nothing Is Truly Gone')
    expect(wrapper.text()).toContain('git log --all --full-history')
  })

  it('renders every project and service link', () => {
    const hrefs = mount(HomeView)
      .findAll('.home-links a')
      .map((el) => el.attributes('href'))
    expect(hrefs).toEqual([...PROJECT_LINKS, ...SERVICE_LINKS].map((link) => link.url))
  })

  it('all links open in new tabs', () => {
    const links = mount(HomeView).findAll('.home-links a')
    for (const link of links) {
      expect(link.attributes('target')).toBe('_blank')
    }
  })
})
