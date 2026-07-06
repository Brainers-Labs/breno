import { NextRequest, NextResponse } from 'next/server'

const API_BASE = process.env.API_URL || 'http://localhost:8080'

export async function GET(req: NextRequest) {
  const res = await fetch(`${API_BASE}/api/v1/connectors/catalog`, {
    headers: { 'Content-Type': 'application/json' },
  })
  return NextResponse.json(await res.json(), { status: res.status })
}
