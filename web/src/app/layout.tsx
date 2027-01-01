import type { Metadata, Viewport } from "next";
import { Geist, Geist_Mono } from "next/font/google";
import "./globals.css";
import { Watermark } from "@/components/watermark";
import { PwaRegister } from "@/components/install-app";

const geistSans = Geist({ variable: "--font-geist-sans", subsets: ["latin"] });
const geistMono = Geist_Mono({ variable: "--font-geist-mono", subsets: ["latin"] });

export const metadata: Metadata = {
  title: "MyPC — control your computer from anywhere",
  description: "Shut down, lock, sleep and control your PC from your phone, over any connection.",
  applicationName: "MyPC",
  appleWebApp: { capable: true, title: "MyPC", statusBarStyle: "black-translucent" },
  icons: { apple: "/apple-touch-icon.png" },
};

export const viewport: Viewport = {
  themeColor: "#0a0b0d",
  width: "device-width",
  initialScale: 1,
  viewportFit: "cover",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en" className={`${geistSans.variable} ${geistMono.variable} h-full antialiased`}>
      <body className="min-h-full flex flex-col pb-8">
        {children}
        <Watermark />
        <PwaRegister />
      </body>
    </html>
  );
}
