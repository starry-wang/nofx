import { render, screen, fireEvent } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { MemoryRouter } from 'react-router-dom'
import { LanguageProvider, useLanguage } from './LanguageContext'
import HeaderBar from '../components/common/HeaderBar'
vi.mock('../components/common/HyperliquidWalletConnect', () => ({ HyperliquidWalletConnect: () => null }))
function Probe() {
  const { language, setLanguage } = useLanguage()
  return <HeaderBar language={language} onLanguageChange={setLanguage} />
}
function mount() {
  return render(<MemoryRouter><LanguageProvider><Probe /></LanguageProvider></MemoryRouter>)
}
describe('Language preference', () => {
  beforeEach(() => localStorage.clear())
  it('respects saved Chinese on first render', () => {
    localStorage.setItem('language', 'zh')
    mount()
    expect(screen.getByText('市场')).toBeTruthy()
    expect(document.documentElement.lang).toBe('zh-CN')
  })
  it('switches languages from navigation and survives remount', () => {
    localStorage.setItem('language', 'en')
    const view = mount()
    fireEvent.click(screen.getByText('中文'))
    expect(localStorage.getItem('language')).toBe('zh')
    view.unmount()
    mount()
    fireEvent.click(screen.getByText('English'))
    expect(screen.getByText('Market')).toBeTruthy()
    expect(document.documentElement.lang).toBe('en')
    expect(localStorage.getItem('language')).toBe('en')
  })
})
