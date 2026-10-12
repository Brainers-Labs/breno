'use client';

import React, { useState, useEffect } from 'react';
import Link from 'next/link';
import { BrandMark } from './BrandMark';

export const Navbar: React.FC = () => {
  const [isScrolled, setIsScrolled] = useState(false);
  const [isNavOpen, setIsNavOpen] = useState(false);

  useEffect(() => {
    const handleScroll = () => {
      setIsScrolled(window.scrollY > 8);
    };
    window.addEventListener('scroll', handleScroll, { passive: true });
    return () => window.removeEventListener('scroll', handleScroll);
  }, []);

  const closeMenu = () => setIsNavOpen(false);

  return (
    <header
      className={`nav-wrap ${isScrolled ? 'scrolled' : ''} ${isNavOpen ? 'nav-open' : ''}`}
      id="navWrap"
    >
      <nav className="nav container">
        <Link className="brand" href="/" onClick={closeMenu}>
          <BrandMark />
          <span className="brand-name">
            BrainerX<span className="brand-suffix">&nbsp;Labs</span>
          </span>
        </Link>

        <ul className="nav-links">
          <li className="has-dropdown">
            <Link href="/#solutions">
              Solutions{' '}
              <svg className="chev" viewBox="0 0 10 6" aria-hidden="true">
                <path
                  d="M1 1l4 4 4-4"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                />
              </svg>
            </Link>
            <div className="nav-dropdown">
              <div className="nav-dropdown-panel">
                <Link href="/solutions/finance/">
                  <span className="nd-title">Finance</span>
                  <span className="nd-sub">Reconciliation and research</span>
                </Link>
                <Link href="/solutions/insurance/">
                  <span className="nd-title">Insurance</span>
                  <span className="nd-sub">Claims and underwriting</span>
                </Link>
                <Link href="/solutions/industrials/">
                  <span className="nd-title">Industrials</span>
                  <span className="nd-sub">Plants, assets, suppliers</span>
                </Link>
                <Link href="/solutions/education/">
                  <span className="nd-title">Education</span>
                  <span className="nd-sub">Student and staff assistants</span>
                </Link>
                <Link href="/solutions/government/">
                  <span className="nd-title">Government</span>
                  <span className="nd-sub">Casework and records</span>
                </Link>
                <Link href="/solutions/healthcare/">
                  <span className="nd-title">Healthcare</span>
                  <span className="nd-sub">Prior auth and documentation</span>
                </Link>
                <Link href="/solutions/legal-teams/">
                  <span className="nd-title">Legal Teams</span>
                  <span className="nd-sub">Contracts, diligence, review</span>
                </Link>
              </div>
            </div>
          </li>
          <li className="has-dropdown">
            <Link href="/#usecases">
              Use Cases{' '}
              <svg className="chev" viewBox="0 0 10 6" aria-hidden="true">
                <path
                  d="M1 1l4 4 4-4"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                />
              </svg>
            </Link>
            <div className="nav-dropdown">
              <div className="nav-dropdown-panel nav-dropdown-narrow">
                <Link href="/security-harness/">
                  <span className="nd-title">Security Harness</span>
                  <span className="nd-sub">Find vulnerabilities locally</span>
                </Link>
                <Link href="/#usecases">
                  <span className="nd-title">Agentic Workflows</span>
                  <span className="nd-sub">Claims, support, triage, RFPs</span>
                </Link>
              </div>
            </div>
          </li>
          <li>
            <Link href="/company/about/">About</Link>
          </li>
          <li>
            <Link href="/company/contact/">Contact</Link>
          </li>
        </ul>

        <div className="nav-actions">
          <a href="#cta" className="btn btn-dark">
            Get a Demo
          </a>
        </div>

        <button
          className="nav-burger"
          id="navBurger"
          aria-label="Menu"
          onClick={() => setIsNavOpen(!isNavOpen)}
        >
          <span></span>
          <span></span>
        </button>
      </nav>

      {/* Mobile Drawer Navigation */}
      <div className="mobile-menu" id="mobileMenu">
        <div className="mm-sec">USE CASES</div>
        <Link href="/security-harness/" onClick={closeMenu}>
          Security Harness
        </Link>
        <Link href="/#usecases" onClick={closeMenu}>
          Agentic Workflows
        </Link>
        <div className="mm-sec">SOLUTIONS</div>
        <Link href="/solutions/finance/" onClick={closeMenu}>
          Finance
        </Link>
        <Link href="/solutions/insurance/" onClick={closeMenu}>
          Insurance
        </Link>
        <Link href="/solutions/industrials/" onClick={closeMenu}>
          Industrials
        </Link>
        <Link href="/solutions/education/" onClick={closeMenu}>
          Education
        </Link>
        <Link href="/solutions/government/" onClick={closeMenu}>
          Government
        </Link>
        <Link href="/solutions/healthcare/" onClick={closeMenu}>
          Healthcare
        </Link>
        <Link href="/solutions/legal-teams/" onClick={closeMenu}>
          Legal Teams
        </Link>
        <Link href="/company/about/" onClick={closeMenu}>
          About
        </Link>
        <Link href="/company/contact/" onClick={closeMenu}>
          Contact
        </Link>
        <a href="#cta" className="mm-cta" onClick={closeMenu}>
          Get a Demo
        </a>
      </div>
    </header>
  );
};
