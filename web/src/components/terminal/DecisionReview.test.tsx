import { it, expect } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { DecisionReview } from './DecisionReview'
import type { DecisionRecord } from '../../types'
it('shows stored output, switches cycle and masks credentials', () => {
  const rows = [2, 1].map((n) => ({
    cycle_number: n,
    timestamp: `2026-12-30T01:0${n}:00Z`,
    raw_response: `reply${n}`,
    input_prompt: `input${n} api_key=fixture`,
    success: true,
  })) as DecisionRecord[]
  render(<DecisionReview records={rows} />)
  expect(screen.getByText('reply2')).toBeTruthy()
  fireEvent.click(screen.getByText('用户输入'))
  expect(screen.getByText('input2 api_key=••••')).toBeTruthy()
  fireEvent.click(screen.getByText('#1'))
  expect(screen.getByText('input1 api_key=••••')).toBeTruthy()
})

it('renders distinct loading, empty and error states', () => {
  const { rerender } = render(<DecisionReview />)
  expect(screen.getByText('尚未获取决策记录')).toBeTruthy()
  rerender(<DecisionReview records={[]} />)
  expect(screen.getByText(/暂无已保存/)).toBeTruthy()
  rerender(<DecisionReview error />)
  expect(screen.getByRole('alert')).toBeTruthy()
})
it('expands, displays failures and protects secrets in JSON', () => {
  const row = {
    cycle_number: 1,
    timestamp: '2026-12-30T01:01:00Z',
    success: false,
    error_message: 'Authorization: Bearer fixture',
    decision_json: '{"apiKey":"secret value"}',
  } as DecisionRecord
  const { container } = render(<DecisionReview records={[row]} />)
  expect(container.textContent).not.toContain('fixture')
  fireEvent.click(screen.getByText('解析结果'))
  expect(container.textContent).not.toContain('secret value')
  fireEvent.click(screen.getByText('展开阅读'))
  expect(screen.getByText('收起').getAttribute('aria-expanded')).toBe('true')
})
