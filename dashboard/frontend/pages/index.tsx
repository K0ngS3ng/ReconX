import { useEffect, useState } from 'react'

export default function Home() {
  const [connected, setConnected] = useState(false)

  useEffect(() => {
    const ws = new WebSocket('ws://localhost:8080/live')
    ws.onopen = () => setConnected(true)
    ws.onclose = () => setConnected(false)
    ws.onerror = () => setConnected(false)
    return () => ws.close()
  }, [])

  return (
    <main style={{padding: 24}}>
      <h1>ReconX Dashboard (Dev)</h1>
      <p>WebSocket connected: {connected ? 'yes' : 'no'}</p>
      <p>Placeholder dashboard. UI will be implemented with Tailwind and Recharts.</p>
    </main>
  )
}
