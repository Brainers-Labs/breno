"use client";

import { Download } from "lucide-react";

// Saves a CSV that the server already built from the rows on screen. Nothing is fetched.
export function DownloadCsv({ filename, csv, count }: { filename: string; csv: string; count: number }) {
  function save() {
    const url = URL.createObjectURL(new Blob(["﻿", csv], { type: "text/csv;charset=utf-8" }));
    const a = document.createElement("a");
    a.href = url; a.download = filename;
    document.body.appendChild(a); a.click(); a.remove();
    URL.revokeObjectURL(url);
  }
  return (
    <button type="button" onClick={save} className="btn btn-sm" title={`${count} rows, as shown`}>
      <Download size={14} aria-hidden /> Export CSV
    </button>
  );
}
