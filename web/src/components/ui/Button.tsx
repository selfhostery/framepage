import type { ButtonHTMLAttributes } from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '@/lib/utils'

// shadcn's Button pattern: cva variants, className merged last with cn().
// 44 px touch height on touch screens (DESIGN.md); the pointer keeps the compact look.
const buttonVariants = cva(
  "inline-flex shrink-0 items-center justify-center gap-2 rounded-xl text-sm font-bold whitespace-nowrap transition disabled:pointer-events-none disabled:cursor-default disabled:opacity-60 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-5",
  {
    variants: {
      variant: {
        primary: 'bg-primary text-primary-fg hover:opacity-90',
        secondary: 'bg-raised text-text hover:opacity-90',
        ghost: 'bg-transparent text-text ring-1 ring-line ring-inset hover:bg-surface',
        danger: 'bg-danger text-bg hover:opacity-90',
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
}: ButtonHTMLAttributes<HTMLButtonElement> & VariantProps<typeof buttonVariants>) {
  return <button type={type} className={cn(buttonVariants({ variant, size }), className)} {...props} />
}
