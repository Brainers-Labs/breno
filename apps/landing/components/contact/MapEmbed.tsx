'use client';

import React, { useState } from 'react';

import { OFFICE } from '@/lib/site';

/**
 * The office on a map: interactive, but only once asked for.
 *
 * Until the button is pressed this is a drawn card and nothing is requested from
 * anyone. Pressing it loads Google Maps' embed, searched by the office address
 * (no API key; the embed accepts a place query), which pans and zooms in place.
 * That is a request to Google, which may set its own cookies, so it is gated and
 * said out loud here and in the privacy and cookie notices — the rest of the
 * site loads no third-party embed, and a map that quietly broke that would make
 * those notices wrong.
 *
 * The search is by text, so the pin is wherever Google resolves the address.
 * If it lands wrong, change OFFICE.oneLine in lib/site.ts (or pass coordinates
 * as the query: "9.91,8.89").
 */
export const MapEmbed: React.FC = () => {
  const [on, setOn] = useState(false);
  const q = encodeURIComponent(OFFICE.oneLine);
  const open = `https://www.google.com/maps/search/?api=1&query=${q}`;
  const dir = `https://www.google.com/maps/dir/?api=1&destination=${q}`;

  return (
    <div className="ct-map">
      {on ? (
        <iframe
          title="Map of the Breno office"
          src={`https://www.google.com/maps?q=${q}&z=16&output=embed`}
          loading="lazy"
          referrerPolicy="no-referrer-when-downgrade"
          allowFullScreen
        />
      ) : (
        <div className="ct-map__poster">
          <span className="ct-map__grid" aria-hidden="true" />
          <span className="ct-map__pin" aria-hidden="true">
            <svg viewBox="0 0 24 24" width="30" height="30" fill="currentColor"><path d="M12 2a7 7 0 0 0-7 7c0 5.2 7 13 7 13s7-7.8 7-13a7 7 0 0 0-7-7Zm0 9.5A2.5 2.5 0 1 1 12 6.5a2.5 2.5 0 0 1 0 5Z" /></svg>
          </span>
          <div className="ct-map__card">
            <b>{OFFICE.lines[0]}</b>
            <span>{OFFICE.lines.slice(1).join(', ')}</span>
            <button type="button" className="ct-submit ct-submit--sm" onClick={() => setOn(true)}>
              Load the interactive map
            </button>
            <small>Loading the map connects your browser to Google Maps.</small>
          </div>
        </div>
      )}
      <div className="ct-map__links">
        <a href={open} target="_blank" rel="noreferrer">Open in Google Maps</a>
        <a href={dir} target="_blank" rel="noreferrer">Get directions</a>
      </div>
    </div>
  );
};
