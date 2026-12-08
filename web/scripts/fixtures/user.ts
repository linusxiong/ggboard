/**
 * The demo user of the unit tests and the mock servers. Its expiry and next traffic reset are counted from now; with fixed
 * dates the demo plan would expire in every test and mock once those dates had passed.
 */
const DAY = 86_400_000
const inDays = (days: number): string => new Date(Date.now() + days * DAY).toISOString()

export default {
  id: 1,
  email: 'demo@example.com',
  uuid: '00000000-0000-4000-8000-000000000000',
  plan_id: 2,
  plan: { id: 2, name: 'Pro' },
  group_id: 1,
  transfer_enable: 536_870_912_000,
  u: 21_474_836_480,
  d: 107_374_182_400,
  expired_at: inDays(90),
  next_reset_at: inDays(10),
  speed_limit: null,
  device_limit: 5,
  conn_limit: 64,
  balance: 1200,
  commission_balance: 0,
  commission_rate: null,
  discount: null,
  remind_expire: true,
  remind_traffic: true,
  is_admin: true,
  is_staff: false,
  banned: false,
  avatar_url: '',
  created_at: '2026-01-01T00:00:00Z',
  last_login_at: '2026-10-21T00:00:00Z',
}
