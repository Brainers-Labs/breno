"use client";

import React, { useEffect } from "react";
import { CheckCircle2 } from "lucide-react";

interface IntelligenceSpotlightModalProps {
  isOpen: boolean;
  onClose: () => void;
  onAction?: () => void;
  title?: string;
  subtitle?: string;
  actionText?: string;
  badgeText?: string;
}

export const IntelligenceSpotlightModal: React.FC<IntelligenceSpotlightModalProps> = ({
  isOpen,
  onClose,
  onAction,
  title = "Activate Your Intelligence Layer",
  subtitle = "Surface institutional memory and proactive intelligence across your team's workflow",
  actionText = "Get roadmap for free",
  badgeText = "Free 80-Page Roadmap",
}) => {
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && isOpen) {
        onClose();
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [isOpen, onClose]);

  if (!isOpen) return null;

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="spotlight-title"
      className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-brand-deep/75 backdrop-blur-md transition-all duration-300"
      onClick={onClose}
    >
      {/* Modal Card (440px x 600px Ratio) */}
      <div
        className="relative w-full max-w-[440px] h-[600px] rounded-[32px] bg-surface shadow-2xl overflow-hidden border border-hairline flex flex-col justify-between select-none"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Top Fluid Gradient & Preview Theater (Flex 1) */}
        <div className="relative flex-1 pt-8 overflow-hidden bg-gradient-ambient-light dark:bg-gradient-ambient-dark flex flex-col justify-between">

          {/* LAYER 1: Animated Amber Aura (Breathing Warm Core) */}
          <div className="animate-aurora-amber absolute -top-8 left-1/2 w-72 h-72 rounded-full bg-gradient-aurora-amber blur-3xl pointer-events-none" />

          {/* LAYER 2: Animated Violet/Lavender Aura (Counter-cycling Glow) */}
          <div className="animate-aurora-purple absolute top-14 left-1/2 w-80 h-64 rounded-full bg-gradient-aurora-purple blur-3xl pointer-events-none" />

          {/* Rotating 8-Point Asterisk Icon */}
          <div className="relative z-10 flex justify-center pb-2">
            <svg
              className="w-8 h-8 text-intelligence-accent animate-spin-slow drop-shadow-sm"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2.2"
              strokeLinecap="round"
            >
              <line x1="12" y1="2" x2="12" y2="6" />
              <line x1="12" y1="18" x2="12" y2="22" />
              <line x1="4.93" y1="4.93" x2="7.76" y2="7.76" />
              <line x1="16.24" y1="16.24" x2="19.07" y2="19.07" />
              <line x1="2" y1="12" x2="6" y2="12" />
              <line x1="18" y1="12" x2="22" y2="12" />
              <line x1="4.93" y1="19.07" x2="7.76" y2="16.24" />
              <line x1="16.24" y1="7.76" x2="19.07" y2="4.93" />
            </svg>
          </div>

          {/* Marquee Carousel with Edge Fading */}
          <div className="relative w-full overflow-hidden mask-fade-x my-auto">
            <div className="flex w-max animate-marquee gap-3.5 py-1 px-3 hover:[animation-play-state:paused]">
              
              {/* Card 1: Core Components */}
              <div className="w-[210px] h-[132px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3.5 flex flex-col justify-between flex-shrink-0">
                <div className="flex justify-between items-center border-b border-hairline pb-1.5">
                  <span className="text-[9px] font-bold text-primary">Align Core Components</span>
                  <span className="text-[8px] font-mono text-secondary">01</span>
                </div>
                <div className="space-y-1.5">
                  <div className="h-1.5 w-full bg-surface-subtle rounded" />
                  <div className="h-1.5 w-4/5 bg-surface-subtle rounded" />
                </div>
                <div className="flex items-center justify-center gap-1.5">
                  <div className="px-2 py-0.5 bg-surface-subtle border border-hairline rounded text-[7px] text-secondary font-medium">Button</div>
                  <span className="text-secondary text-[8px]">→</span>
                  <div className="px-2 py-0.5 bg-surface-subtle border border-hairline rounded text-[7px] text-secondary font-medium">Tokens</div>
                </div>
              </div>

              {/* Card 2: Token Taxonomy */}
              <div className="w-[210px] h-[132px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3.5 flex flex-col justify-between flex-shrink-0">
                <div className="flex justify-between items-center border-b border-hairline pb-1.5">
                  <span className="text-[9px] font-bold text-primary">Token Taxonomy</span>
                  <span className="text-[8px] font-mono text-secondary">02</span>
                </div>
                <div className="space-y-1.5">
                  <div className="h-1.5 w-full bg-surface-subtle rounded" />
                  <div className="h-1.5 w-3/4 bg-surface-subtle rounded" />
                </div>
                <div className="grid grid-cols-2 gap-1.5">
                  <div className="h-4 bg-intelligence-soft border border-hairline rounded flex items-center justify-center text-[7px] text-intelligence-accent font-medium">color.brand</div>
                  <div className="h-4 bg-intelligence-soft border border-hairline rounded flex items-center justify-center text-[7px] text-brand-lavender font-medium">space.16</div>
                </div>
              </div>

              {/* Card 3: Governance & Memory */}
              <div className="w-[210px] h-[132px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3.5 flex flex-col justify-between flex-shrink-0">
                <div className="flex justify-between items-center border-b border-hairline pb-1.5">
                  <span className="text-[9px] font-bold text-primary">Governance & Memory</span>
                  <span className="text-[8px] font-mono text-secondary">03</span>
                </div>
                <div className="space-y-1.5">
                  <div className="h-1.5 w-full bg-surface-subtle rounded" />
                  <div className="h-1.5 w-5/6 bg-surface-subtle rounded" />
                </div>
                <div className="flex items-center gap-1.5">
                  <CheckCircle2 size={9} className="text-action-primary shrink-0" />
                  <span className="text-[8px] text-secondary font-medium">Verified Pipeline</span>
                </div>
              </div>

              {/* DUPLICATE SET (for seamless infinite loop) */}
              <div className="w-[210px] h-[132px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3.5 flex flex-col justify-between flex-shrink-0">
                <div className="flex justify-between items-center border-b border-hairline pb-1.5">
                  <span className="text-[9px] font-bold text-primary">Align Core Components</span>
                  <span className="text-[8px] font-mono text-secondary">01</span>
                </div>
                <div className="space-y-1.5">
                  <div className="h-1.5 w-full bg-surface-subtle rounded" />
                  <div className="h-1.5 w-4/5 bg-surface-subtle rounded" />
                </div>
                <div className="flex items-center justify-center gap-1.5">
                  <div className="px-2 py-0.5 bg-surface-subtle border border-hairline rounded text-[7px] text-secondary font-medium">Button</div>
                  <span className="text-secondary text-[8px]">→</span>
                  <div className="px-2 py-0.5 bg-surface-subtle border border-hairline rounded text-[7px] text-secondary font-medium">Tokens</div>
                </div>
              </div>

              <div className="w-[210px] h-[132px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3.5 flex flex-col justify-between flex-shrink-0">
                <div className="flex justify-between items-center border-b border-hairline pb-1.5">
                  <span className="text-[9px] font-bold text-primary">Token Taxonomy</span>
                  <span className="text-[8px] font-mono text-secondary">02</span>
                </div>
                <div className="space-y-1.5">
                  <div className="h-1.5 w-full bg-surface-subtle rounded" />
                  <div className="h-1.5 w-3/4 bg-surface-subtle rounded" />
                </div>
                <div className="grid grid-cols-2 gap-1.5">
                  <div className="h-4 bg-intelligence-soft border border-hairline rounded flex items-center justify-center text-[7px] text-intelligence-accent font-medium">color.brand</div>
                  <div className="h-4 bg-intelligence-soft border border-hairline rounded flex items-center justify-center text-[7px] text-brand-lavender font-medium">space.16</div>
                </div>
              </div>

              <div className="w-[210px] h-[132px] bg-surface/95 backdrop-blur-sm rounded-xl border border-hairline shadow-sm p-3.5 flex flex-col justify-between flex-shrink-0">
                <div className="flex justify-between items-center border-b border-hairline pb-1.5">
                  <span className="text-[9px] font-bold text-primary">Governance & Memory</span>
                  <span className="text-[8px] font-mono text-secondary">03</span>
                </div>
                <div className="space-y-1.5">
                  <div className="h-1.5 w-full bg-surface-subtle rounded" />
                  <div className="h-1.5 w-5/6 bg-surface-subtle rounded" />
                </div>
                <div className="flex items-center gap-1.5">
                  <CheckCircle2 size={9} className="text-action-primary shrink-0" />
                  <span className="text-[8px] text-secondary font-medium">Verified Pipeline</span>
                </div>
              </div>

            </div>
          </div>

          {/* Floating Pill Badge Anchored Under Marquee */}
          <div className="relative flex justify-center -mb-3.5 z-20">
            <span className="inline-flex items-center px-3.5 py-1 rounded-full text-[10px] font-bold tracking-wider bg-brand-forest text-brand-white shadow-md uppercase border border-hairline">
              {badgeText}
            </span>
          </div>
        </div>

        {/* Bottom Content & Action Section */}
        <div className="px-8 pt-7 pb-8 text-center space-y-4 bg-surface z-10">
          <div className="space-y-2">
            <h3
              id="spotlight-title"
              className="text-[22px] font-bold text-primary tracking-tight leading-snug"
            >
              {title}
            </h3>
            <p className="text-[13px] text-secondary font-normal leading-relaxed max-w-[290px] mx-auto">
              {subtitle}
            </p>
          </div>

          {/* Action Button */}
          <button
            type="button"
            onClick={onAction}
            className="w-full py-3.5 px-4 rounded-xl text-[14px] font-semibold text-action-primary-text shadow-lg bg-gradient-intelligence hover:opacity-95 active:scale-[0.99] transition-all duration-150 shadow-action-glow focus-visible:ring-2 focus-visible:ring-action-primary focus-visible:outline-none"
          >
            {actionText}
          </button>

          {/* Dismiss Button */}
          <button
            type="button"
            onClick={onClose}
            className="block w-full text-xs text-secondary hover:text-primary transition-colors pt-1 focus-visible:outline-none focus-visible:underline"
          >
            No thanks, I'll check it later
          </button>
        </div>
      </div>
    </div>
  );
};
