// One online sentinel as shown in the proctoring view. sentinelId is the exam session id the
// server reports in UpdateSessions and expects in SubscribeToSession.
export interface SentinelInfo {
  sentinelId: string
  name: string
}
