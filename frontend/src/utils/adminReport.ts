export function isReportCanceled(error: unknown) {
  const reason = error as { name?: string; code?: string } | null
  return reason?.name === 'AbortError' || reason?.name === 'CanceledError' || reason?.code === 'ERR_CANCELED'
}

export function lastDayRange(now = new Date()) {
  const local = (date: Date) => new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 19)
  return { start: local(new Date(now.getTime() - 86400000)), end: local(now) }
}
