import React from "react";

export const Footer: React.FC = () => {
  return (
    <footer className="h-12 border-t border-slate-100 dark:border-slate-800 bg-surface dark:bg-slate-900 px-8 flex items-center justify-between text-[10px] text-slate-400 dark:text-slate-500 select-none">
      <div>
        <span>&copy; 2026 Company Brain Platform</span>
      </div>
      <div className="flex items-center gap-4">
        <a href="#" className="hover:text-slate-600 transition-colors duration-150">Terms</a>
        <a href="#" className="hover:text-slate-600 transition-colors duration-150">Privacy</a>
        <a href="#" className="hover:text-slate-600 transition-colors duration-150">Help</a>
      </div>
    </footer>
  );
};
export default Footer;
