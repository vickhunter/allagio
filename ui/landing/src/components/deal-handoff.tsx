import { motion } from "motion/react"
import { Bot, PenLine } from "lucide-react"

const ink = "rgb(35 39 32)"
const fadedInk = "rgb(35 39 32 / 0.22)"
const paper = "rgb(255 252 247)"
const gold = "rgb(198 79 56)"

export function DealHandoff({ reducedMotion }: { reducedMotion: boolean }) {
  const pulseClass = reducedMotion ? "" : "animate-pulse"
  const moving = reducedMotion
    ? { x: 450, y: 44, opacity: 1, rotate: 0 }
    : {
        x: [118, 285, 450, 615, 782],
        y: [105, 58, 44, 58, 105],
        opacity: [0, 1, 1, 1, 0],
        rotate: [-5, 2, 0, -2, 5],
      }

  return (
    <div className="relative h-36 overflow-hidden border-b border-line bg-[linear-gradient(180deg,rgb(255_252_247/0.92),rgb(239_233_222/0.55))] sm:h-44" aria-hidden="true">
      <svg className="absolute inset-0 h-full w-full" viewBox="0 0 900 180" preserveAspectRatio="xMidYMid slice">
        <defs>
          <linearGradient id="handoff-wash" x1="0" x2="1" y1="0" y2="0">
            <stop offset="0" stopColor="rgb(168 64 44)" stopOpacity="0.12" />
            <stop offset="0.52" stopColor="rgb(35 39 32)" stopOpacity="0.05" />
            <stop offset="1" stopColor="rgb(63 92 53)" stopOpacity="0.14" />
          </linearGradient>
        </defs>

        <rect width="900" height="180" fill="url(#handoff-wash)" />
        <g fill="none" stroke={fadedInk} strokeWidth="1">
          <path d="M-30 154 C 130 112, 225 114, 350 154 S 590 198, 730 150 S 875 109, 950 142" />
          <path d="M-40 164 C 135 128, 240 128, 370 164 S 594 202, 742 162 S 884 130, 950 154" opacity="0.65" />
          <path d="M90 140 Q 450 -62 810 140" strokeDasharray="2 6" />
          <path d="M135 145 Q 450 -18 765 145" opacity="0.45" />
          <path d="M205 150 Q 450 28 695 150" opacity="0.3" />
          <path d="M0 170 H900" opacity="0.45" />
          <path d="M42 34 H168 M732 34 H858" opacity="0.35" />
          <path d="M52 42 H154 M746 42 H848" opacity="0.22" />
        </g>

        <motion.path
          d="M118 105 C 285 42, 615 42, 782 105"
          fill="none"
          stroke={gold}
          strokeWidth="2.5"
          strokeLinecap="round"
          initial={reducedMotion ? false : { pathLength: 0, opacity: 0 }}
          animate={reducedMotion ? { pathLength: 1, opacity: 0.5 } : { pathLength: [0, 1, 1, 0], opacity: [0, 0.75, 0.75, 0] }}
          transition={reducedMotion ? undefined : { duration: 6.5, repeat: Infinity, ease: "easeInOut", times: [0, 0.48, 0.82, 1] }}
        />
        <motion.g
          initial={reducedMotion ? false : { x: 118, y: 105, opacity: 0, rotate: -5 }}
          animate={moving}
          transition={reducedMotion ? undefined : { duration: 6.5, repeat: Infinity, ease: "easeInOut", times: [0, 0.28, 0.5, 0.72, 1] }}
        >
          <rect x="-25" y="-17" width="50" height="34" rx="5" fill={paper} stroke={ink} strokeWidth="1.4" />
          <path d="M-16 -7 H16 M-16 1 H10 M-16 9 H7" stroke={ink} strokeWidth="1.2" strokeLinecap="round" />
          <circle cx="15" cy="9" r="7" fill={gold} opacity="0.9" />
          <path d="M11.5 9 L14 11.5 L18.5 6.5" fill="none" stroke={paper} strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" />
        </motion.g>

        <motion.g
          initial={reducedMotion ? false : { opacity: 0, scale: 0.8 }}
          animate={reducedMotion ? { opacity: 1 } : { opacity: [0, 0, 0.9, 0, 0], scale: [0.8, 0.8, 1, 0.94, 0.8] }}
          transition={reducedMotion ? undefined : { duration: 6.5, repeat: Infinity, ease: "easeInOut", times: [0, 0.42, 0.5, 0.64, 1] }}
          transform="translate(450 43)"
        >
          <circle r="27" fill="none" stroke={gold} strokeWidth="1.5" strokeDasharray="3 5" />
          <path d="M-10 0 L-3 7 L11 -7" fill="none" stroke={gold} strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" />
        </motion.g>
      </svg>
      <div className={`absolute left-5 top-1/2 flex size-14 -translate-y-1/2 ${pulseClass} items-center justify-center rounded-full border border-maker/35 bg-s0/90 text-maker shadow-sm sm:left-8 sm:size-16`}>
        <span className="absolute inset-1 rounded-full border border-maker/15" />
        <Bot className="size-6 sm:size-7" strokeWidth={1.7} />
      </div>
      <div className="absolute right-5 top-1/2 flex size-14 -translate-y-1/2 items-center justify-center rounded-full border border-pub/35 bg-s0/90 text-pub shadow-sm sm:right-8 sm:size-16">
        <span className="absolute inset-1 rounded-full border border-pub/15" />
        <PenLine className="size-6 sm:size-7" strokeWidth={1.7} />
      </div>
    </div>
  )
}
