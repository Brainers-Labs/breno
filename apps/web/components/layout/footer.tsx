import React from "react";

export const Footer: React.FC = () => {
  return (
    <footer className="h-12 border-t border-slate-100 dark:border-white/[0.08] bg-surface dark:bg-av-surface px-8 flex items-center justify-between text-[11px] text-slate-400 dark:text-av-faint select-none">
      <div>
        <span>&copy; 2026 Breno</span>
      </div>
      <div className="flex items-center gap-4">
        <a href="#" className="hover:text-slate-600 dark:hover:text-white transition-colors duration-150">Terms</a>
        <a href="#" className="hover:text-slate-600 dark:hover:text-white transition-colors duration-150">Privacy</a>
        <a href="#" className="hover:text-slate-600 dark:hover:text-white transition-colors duration-150">Help</a>
      </div>
    </footer>
  );
};
export default Footer;
