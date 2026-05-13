// HTML datetime-local 输出/输入格式："YYYY-MM-DDTHH:mm"，无时区，按本地时间。
export function localInputToRFC3339(local: string): string {
  // local: "2026-06-01T09:00"
  return new Date(local).toISOString() // returns RFC3339 UTC with milliseconds
}
export function rfc3339ToLocalInput(s: string): string {
  const d = new Date(s)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}
export function formatDateTime(s: string | null): string {
  if (!s) return '—'
  const d = new Date(s)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
