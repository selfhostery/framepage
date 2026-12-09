import type { ComponentProps } from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '@/lib/utils'

// shadcn's Button pattern: cva variants, className merged last with cn().
// Hover and active read on any ground (bg, surface, raised) in both themes: ghost and secondary tint with the text colour,
// the filled ones change brightness. Disabled buttons take no pointer events, so no hover.
// 44 px touch height on touch screens (DESIGN.md); the pointer keeps the compact look.
const buttonVariants = cva(
  "inline-flex shrink-0 items-center justify-center gap-2 rounded-xl text-sm font-bold whitespace-nowrap cursor-pointer transition-[background-color,filter] duration-150 ease-out motion-reduce:transition-none disabled:pointer-events-none disabled:cursor-default disabled:opacity-60 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-5",
  {
    variants: {
      variant: {
        primary: 'bg-primary text-primary-fg hover:brightness-110 active:brightness-90',
        secondary: 'bg-raised text-text hover:bg-[color-mix(in_srgb,var(--text)_12%,var(--raised))] active:bg-[color-mix(in_srgb,var(--text)_22%,var(--raised))]',
        ghost: 'bg-transparent text-text ring-1 ring-line ring-inset hover:bg-text/5 hover:ring-text/30 active:bg-text/[0.07] active:ring-text/40 active:scale-[0.98] motion-reduce:active:scale-100',
        danger: 'bg-danger text-bg hover:brightness-110 active:brightness-90',
      },
      size: {
        default: 'px-4 py-2.5 [@media(any-pointer:coarse)]:min-h-11',
        sm: 'px-3 py-1.5 [@media(any-pointer:coarse)]:min-h-11',
        icon: 'size-10 [@media(any-pointer:coarse)]:size-11',
      },
    },
    defaultVariants: { variant: 'primary', size: 'default' },
  },
)

export function Button({
  variant,
  size,
  className,
  type = 'button',
  ...props
}: ComponentProps<'button'> & VariantProps<typeof buttonVariants>) {
  return <button type={type} className={cn(buttonVariants({ variant, size }), className)} {...props} />
}
