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
  fireEvent.change(screen.getByLabelText('决策轮次'), {
    target: { value: rows[1].timestamp + '-1' },
  })
  expect(screen.getByText('input1 api_key=••••')).toBeTruthy()
})
