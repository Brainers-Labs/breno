import React from 'react';
import Link from 'next/link';
import { BrandMark } from './BrandMark';

export const Footer: React.FC = () => {
  return (
    <footer className="footer">
      <div className="container">
        <div className="footer-grid">
          <div className="footer-brand">
            <Link className="brand" href="/">
              <BrandMark />
              <span className="brand-name">
                BrainerX<span className="brand-suffix">&nbsp;Labs</span>
              </span>
            </Link>
            <p className="footer-tag">The enterprise AI development company.</p>
            <span className="status-pill">
              <i></i>All Systems Operational
            </span>
          </div>

          <div className="footer-col">
            <h4>SOLUTIONS</h4>
            <Link href="/solutions/finance/">Finance</Link>
            <Link href="/solutions/insurance/">Insurance</Link>
            <Link href="/solutions/industrials/">Industrials</Link>
            <Link href="/solutions/education/">Education</Link>
            <Link href="/solutions/government/">Government</Link>
            <Link href="/solutions/healthcare/">Healthcare</Link>
            <Link href="/solutions/legal-teams/">Legal Teams</Link>
          </div>

          <div className="footer-col">
            <h4>COMPANY</h4>
            <Link href="/security-harness/">Security Harness</Link>
            <Link href="/blog/">Blog</Link>
            <Link href="/company/about/">About</Link>
            <Link href="/company/careers/">Careers</Link>
            <Link href="/company/partnerships/">Partnerships</Link>
            <Link href="/company/contact/">Contact</Link>
            <Link href="/brand/">Brand Toolkit</Link>
          </div>

          <div className="footer-col">
            <h4>LEGAL</h4>
            <Link href="/legal/privacy/">Privacy Policy</Link>
            <Link href="/legal/terms/">Terms</Link>
            <Link href="/legal/dpa/">DPA</Link>
            <Link href="/legal/soc2/">SOC 2 Report</Link>
            <Link href="/legal/baa/">Sign BAA With Us</Link>
          </div>
        </div>

        <div className="footer-bottom">
          <p>©2026 BrainerX Labs. All rights reserved.</p>
          <p>Engineered with precision, worldwide.</p>
        </div>
      </div>
    </footer>
  );
};
