import { clsx, type ClassValue } from "clsx"
import { extendTailwindMerge } from "tailwind-merge"

/**
 * The type scale of app/globals.css (`--text-headline-md` and so on). They
 * have to be named here: tailwind-merge cannot read the theme, and takes an
 * unknown `text-…` class for a colour. Without this, `cn('text-mono-md',
 * 'text-destructive')` drops the size as if it were an earlier colour.
 *
 * Add a name here when a `--text-*` size is added to the theme.
 */
const TYPE_SCALE = [
  "display-lg",
  "headline-lg",
  "headline-md",
  "title-md",
  "body-md",
  "body-sm",
  "label-lg",
  "label-md",
  "label-sm",
  "mono-md",
  "mono-sm",
]

const twMerge = extendTailwindMerge({
  extend: {
    classGroups: {
      "font-size": [{ text: TYPE_SCALE }],
    },
  },
})

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}
