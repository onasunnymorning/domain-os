import type { Metadata } from "next";
import { Geist, Geist_Mono, Mulish } from "next/font/google";
import { PublicEnvScript } from "next-runtime-env";
import "./globals.css";
import { Providers } from "@/components/providers";
import { Toaster } from "@/components/ui/sonner";
import { Backdrop } from "@/components/layout/Backdrop";

// The three faces of the design system (docs/ui/DESIGN.md): Geist for UI and
// body, Geist Mono for handles and tabular figures, Mulish for headlines. Each
// is exposed as a CSS variable; app/globals.css maps them to font-sans,
// font-mono and font-headline.
//
// The variables go on <html>, not <body>: tokens declared on :root refer to
// them (--font-console does), and a custom property that points at a variable
// defined further down the tree is invalid for everything that inherits it.
const geist = Geist({ subsets: ["latin"], variable: "--font-geist-sans" });
const geistMono = Geist_Mono({ subsets: ["latin"], variable: "--font-geist-mono" });
const mulish = Mulish({ subsets: ["latin"], variable: "--font-mulish" });

export const metadata: Metadata = {
  title: 'CO Registry',
  description: "Registry administration dashboard",
  icons: {
    icon: '/favicon-co.svg',
    apple: '/favicon-co.svg',
  },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={`${geist.variable} ${geistMono.variable} ${mulish.variable}`}
      suppressHydrationWarning
    >
      <head>
        {/* disableNextScript emits a plain inline <script> so window.__ENV is set
            before instrumentation-client.ts initialises PostHog. next/script's
            beforeInteractive strategy does not guarantee that ordering. */}
        <PublicEnvScript disableNextScript />
      </head>
      <body>
        <Backdrop />
        <Providers>
          {children}
          <Toaster />
        </Providers>
      </body>
    </html>
  );
}
