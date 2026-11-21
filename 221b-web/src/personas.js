export const PERSONAS = [
  {
    id: 'alice',
    sub: 'alice',
    tenant: 'bank-hk-01',
    roles: ['analyst', 'mlro'],
    label: 'Alice（analyst + mlro）',
  },
  {
    id: 'bob',
    sub: 'bob',
    tenant: 'bank-hk-01',
    roles: ['mlro'],
    label: 'Bob（mlro）',
  },
  {
    id: 'ingest',
    sub: 'ingest',
    tenant: 'bank-hk-01',
    roles: ['ingestor'],
    label: 'Ingest（ingestor）',
  },
  {
    id: 'other',
    sub: 'carol',
    tenant: 'bank-other',
    roles: ['analyst'],
    label: 'Carol（bank-other analyst）',
  },
]