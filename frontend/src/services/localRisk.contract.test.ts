import { describe, expect, it } from 'vitest'
import { assessLocalRisk } from './localRisk'
// Same vector set the Go classifier asserts (backend/mcp/risk_contract_test.go).
// The two implementations cannot share regexes (Go RE2 has no lookahead), so
// they share this contract file instead. Imported as JSON so the test needs no
// Node type declarations.
import contract from '../../../backend/mcp/testdata/risk_contract.json'

describe('risk contract shared with backend/mcp', () => {
  it.each(contract.dangerous)('dangerous: %s', (cmd) => {
    expect(assessLocalRisk(cmd)).toBe('dangerous')
  })

  it.each(contract.write)('write: %s', (cmd) => {
    expect(assessLocalRisk(cmd)).toBe('write')
  })

  it.each(contract.read)('read: %s', (cmd) => {
    expect(assessLocalRisk(cmd)).toBe('read')
  })

  it.each(contract.divergentByDesign)('locked divergence: $command', (d) => {
    expect(assessLocalRisk(d.command)).toBe(d.frontend)
  })
})