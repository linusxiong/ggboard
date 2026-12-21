import {
  Gauge,
  Globe,
  Headset,
  Lock,
  type LucideIcon,
  MonitorSmartphone,
  Play,
  Server,
  ShieldCheck,
  Sparkles,
  Split,
  Wallet,
  Zap,
} from 'lucide-react'
import type { LandingIcon } from '@/lib/api/types'

/** `icon` names of landing feature cards (docs/BRANDING.md §3). */
export const LANDING_ICON: Readonly<Record<LandingIcon, LucideIcon>> = {
  shield: ShieldCheck,
  route: Split,
  devices: MonitorSmartphone,
  bolt: Zap,
  globe: Globe,
  lock: Lock,
  sparkles: Sparkles,
  gauge: Gauge,
  server: Server,
  support: Headset,
  wallet: Wallet,
  play: Play,
}
