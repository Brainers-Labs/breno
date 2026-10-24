import os
import subprocess

html_content = """<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<title>BRENO: Product Insights & Video Discovery Analysis</title>
<style>
  @page {
    size: A4 portrait;
    margin: 10mm 12mm 10mm 12mm;
  }
  * {
    box-sizing: border-box;
    margin: 0;
    padding: 0;
  }
  body {
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
    color: #18181B;
    background: #FFFFFF;
    line-height: 1.35;
    font-size: 11.5px;
    -webkit-print-color-adjust: exact;
    print-color-adjust: exact;
  }
  
  /* Container locked to exact 1 page */
  .page {
    width: 100%;
    max-height: 275mm;
    overflow: hidden;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
  }

  /* Header */
  .header {
    border-bottom: 2px solid transparent;
    border-image: linear-gradient(90deg, #EA580C 0%, #983472 45%, #6D28D9 100%) 1;
    padding-bottom: 6px;
    margin-bottom: 8px;
  }
  .title-row {
    display: flex;
    justify-content: space-between;
    align-items: flex-end;
  }
  .main-title {
    font-size: 19px;
    font-weight: 800;
    letter-spacing: -0.03em;
    color: #09090B;
  }
  .main-title span {
    color: #6D28D9;
  }
  .doc-tag {
    font-size: 9px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    background: #F4F4F5;
    color: #52525B;
    padding: 2.5px 7px;
    border-radius: 4px;
    border: 1px solid #E4E4E7;
  }
  .subtitle {
    font-size: 10.5px;
    font-weight: 600;
    color: #52525B;
    margin-top: 2px;
  }

  /* Overview Box */
  .overview-box {
    background: #FAFAF8;
    border: 1px solid #E4E4E7;
    border-left: 3.5px solid #6D28D9;
    border-radius: 5px;
    padding: 7px 10px;
    margin-bottom: 8px;
  }
  .overview-text {
    font-size: 10.8px;
    color: #27272A;
    line-height: 1.38;
  }
  .overview-text strong {
    color: #09090B;
    font-weight: 700;
  }

  /* Section Titles */
  .section-title {
    font-size: 11.5px;
    font-weight: 800;
    letter-spacing: -0.01em;
    color: #09090B;
    margin-bottom: 5px;
    display: flex;
    align-items: center;
    gap: 5px;
  }
  .section-title::before {
    content: "";
    display: inline-block;
    width: 3px;
    height: 12px;
    background: #6D28D9;
    border-radius: 2px;
  }

  /* Charts Container */
  .charts-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 10px;
    margin-bottom: 8px;
  }
  .chart-card {
    background: #FFFFFF;
    border: 1px solid #E4E4E7;
    border-radius: 5px;
    padding: 7px 9px 5px 9px;
  }
  .chart-header {
    font-size: 10px;
    font-weight: 700;
    color: #09090B;
    margin-bottom: 6px;
    text-align: center;
    letter-spacing: -0.01em;
  }

  /* Table */
  .metrics-table {
    width: 100%;
    border-collapse: collapse;
    margin-bottom: 8px;
    font-size: 10px;
  }
  .metrics-table th {
    background: #09090B;
    color: #FFFFFF;
    font-weight: 700;
    text-align: left;
    padding: 4.5px 7px;
    font-size: 9.5px;
    letter-spacing: 0.02em;
  }
  .metrics-table th:first-child {
    border-top-left-radius: 4px;
  }
  .metrics-table th:last-child {
    border-top-right-radius: 4px;
  }
  .metrics-table td {
    padding: 4.5px 7px;
    border-bottom: 1px solid #E4E4E7;
    vertical-align: top;
    color: #27272A;
  }
  .metrics-table tr:nth-child(even) td {
    background: #FAFAF8;
  }
  .metrics-table tr:last-child td {
    border-bottom: 1.5px solid #D4D4D8;
  }
  .badge {
    display: inline-block;
    font-size: 8.5px;
    font-weight: 700;
    padding: 1.5px 5px;
    border-radius: 3px;
    white-space: nowrap;
  }
  .badge-metric {
    background: #EDE9FE;
    color: #5B21B6;
    border: 1px solid #DDD6FE;
  }
  .badge-danger {
    background: #FEE2E2;
    color: #991B1B;
    border: 1px solid #FECACA;
  }
  .badge-success {
    background: #DCFCE7;
    color: #166534;
    border: 1px solid #BBF7D0;
  }

  /* Bottom Takeaways */
  .takeaways-box {
    background: #FAFAF8;
    border: 1px solid #E4E4E7;
    border-radius: 5px;
    padding: 7px 10px;
    margin-bottom: 6px;
  }
  .takeaways-grid {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    gap: 8px;
    margin-top: 4px;
  }
  .takeaway-item {
    background: #FFFFFF;
    border: 1px solid #E4E4E7;
    border-radius: 4px;
    padding: 5px 7px;
  }
  .takeaway-title {
    font-size: 9.5px;
    font-weight: 800;
    color: #6D28D9;
    margin-bottom: 2px;
    display: flex;
    align-items: center;
    gap: 3px;
  }
  .takeaway-body {
    font-size: 9.2px;
    color: #3F3F46;
    line-height: 1.32;
  }

  /* Footer */
  .footer {
    border-top: 1px solid #E4E4E7;
    padding-top: 4px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 8.5px;
    color: #71717A;
  }
  .footer-brand {
    font-weight: 700;
    color: #09090B;
  }
  .footer-brand span {
    color: #6D28D9;
  }
</style>
</head>
<body>

<div class="page">
  <!-- Top Header -->
  <div class="header">
    <div class="title-row">
      <div class="main-title">BRENO<span>.</span> PRODUCT INSIGHTS & VIDEO VALIDATION</div>
      <div class="doc-tag">EXECUTIVE BRIEFING | 2026</div>
    </div>
    <div class="subtitle">Empirical Synthesis: 7 In-Depth Executive Video Transcripts + 3 Cohort Validation Surveys (N=54 Total)</div>
  </div>

  <!-- Overview Paragraph -->
  <div class="overview-box">
    <div class="overview-text">
      <strong>Executive Summary:</strong> Field research spanning <strong>7 full-length video discovery interviews (1.7 hours)</strong> alongside 47 survey respondents across AEC, Public Sector MDAs, Systems Engineering, Fintech, and NGOs proves that modern knowledge workers suffer from severe operational friction. Multi-site enterprises lose <strong>24 to 40 hours weekly</strong> searching for past decisions and drawings, while <strong>96.4%</strong> of workers rely on multiple AI models with <strong>89.5%</strong> forced to repeat identical project context daily. With <strong>78.5% expressing willingness to pay</strong> and 100% of leaders demanding source-cited verification, Breno directly solves an acute, unserved market mandate.
    </div>
  </div>

  <!-- Charts Section -->
  <div class="section-title">Quantitative Discovery & Friction Breakdown</div>
  <div class="charts-grid">
    <!-- Chart 1: Horizontal Bar Chart -->
    <div class="chart-card">
      <div class="chart-header">Individual & Practitioner Friction (N=44 Prosumers & Tech Leads)</div>
      <svg viewBox="0 0 320 120" width="100%" height="110" style="display:block;">
        <!-- Grid lines -->
        <line x1="100" y1="10" x2="100" y2="98" stroke="#E4E4E7" stroke-width="1" />
        <line x1="150" y1="10" x2="150" y2="98" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="200" y1="10" x2="200" y2="98" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="250" y1="10" x2="250" y2="98" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="300" y1="10" x2="300" y2="98" stroke="#E4E4E7" stroke-width="1" />

        <!-- Bar 1: Multi-Tool AI Usage (96.4%) -> 200 * 0.964 = 192.8 -> width=193 -->
        <text x="94" y="24" font-size="8.8" font-weight="600" fill="#3F3F46" text-anchor="end">Multi-Tool AI Usage</text>
        <rect x="100" y="14" width="193" height="13" rx="2.5" fill="#18181B" />
        <text x="297" y="24" font-size="8.8" font-weight="700" fill="#18181B" text-anchor="start"> 96.4%</text>

        <!-- Bar 2: Daily AI Context Repetition (89.5%) -> 200 * 0.895 = 179 -> width=179 -->
        <text x="94" y="46" font-size="8.8" font-weight="600" fill="#3F3F46" text-anchor="end">Daily Context Re-entry</text>
        <rect x="100" y="36" width="179" height="13" rx="2.5" fill="#6D28D9" />
        <text x="283" y="46" font-size="8.8" font-weight="700" fill="#6D28D9" text-anchor="start"> 89.5%</text>

        <!-- Bar 3: Cross-Silo Retrieval Friction (71.4%) -> 200 * 0.714 = 142.8 -> width=143 -->
        <text x="94" y="68" font-size="8.8" font-weight="600" fill="#3F3F46" text-anchor="end">Search & Find Friction</text>
        <rect x="100" y="58" width="143" height="13" rx="2.5" fill="#8B5CF6" />
        <text x="247" y="68" font-size="8.8" font-weight="700" fill="#8B5CF6" text-anchor="start"> 71.4%</text>

        <!-- Bar 4: Willingness to Pay (78.5%) -> 200 * 0.785 = 157 -> width=157 -->
        <text x="94" y="90" font-size="8.8" font-weight="600" fill="#3F3F46" text-anchor="end">Willingness to Pay</text>
        <rect x="100" y="80" width="157" height="13" rx="2.5" fill="#C2410C" />
        <text x="261" y="90" font-size="8.8" font-weight="700" fill="#C2410C" text-anchor="start"> 78.5%</text>

        <!-- X Axis labels -->
        <text x="100" y="110" font-size="7.5" fill="#71717A" text-anchor="middle">0%</text>
        <text x="150" y="110" font-size="7.5" fill="#71717A" text-anchor="middle">25%</text>
        <text x="200" y="110" font-size="7.5" fill="#71717A" text-anchor="middle">50%</text>
        <text x="250" y="110" font-size="7.5" fill="#71717A" text-anchor="middle">75%</text>
        <text x="300" y="110" font-size="7.5" fill="#71717A" text-anchor="middle">100%</text>
      </svg>
    </div>

    <!-- Chart 2: Vertical Column Chart -->
    <div class="chart-card">
      <div class="chart-header">Enterprise & Team Leadership Realities (7 Videos + 3 Org CEOs)</div>
      <svg viewBox="0 0 320 120" width="100%" height="110" style="display:block;">
        <!-- Y Grid lines -->
        <line x1="25" y1="20" x2="310" y2="20" stroke="#E4E4E7" stroke-width="1" />
        <line x1="25" y1="45" x2="310" y2="45" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="25" y1="70" x2="310" y2="70" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="25" y1="95" x2="310" y2="95" stroke="#E4E4E7" stroke-width="1" />

        <text x="20" y="23" font-size="7.5" fill="#71717A" text-anchor="end">100%</text>
        <text x="20" y="60" font-size="7.5" fill="#71717A" text-anchor="end">50%</text>
        <text x="20" y="98" font-size="7.5" fill="#71717A" text-anchor="end">0%</text>

        <!-- Col 1: Undocumented Decisions (100%) -> height = 75 (from y=20 to 95) -->
        <rect x="42" y="20" width="45" height="75" rx="3" fill="#18181B" />
        <text x="64.5" y="16" font-size="8.5" font-weight="700" fill="#18181B" text-anchor="middle">100%</text>
        <text x="64.5" y="106" font-size="7.5" font-weight="600" fill="#3F3F46" text-anchor="middle">Undocumented</text>
        <text x="64.5" y="115" font-size="7.5" font-weight="600" fill="#3F3F46" text-anchor="middle">Decisions</text>

        <!-- Col 2: Multi-Cloud Silos (100%) -->
        <rect x="112" y="20" width="45" height="75" rx="3" fill="#6D28D9" />
        <text x="134.5" y="16" font-size="8.5" font-weight="700" fill="#6D28D9" text-anchor="middle">100%</text>
        <text x="134.5" y="106" font-size="7.5" font-weight="600" fill="#3F3F46" text-anchor="middle">Multi-Cloud</text>
        <text x="134.5" y="115" font-size="7.5" font-weight="600" fill="#3F3F46" text-anchor="middle">Storage Silos</text>

        <!-- Col 3: AI Context Failures (100%) -->
        <rect x="182" y="20" width="45" height="75" rx="3" fill="#8B5CF6" />
        <text x="204.5" y="16" font-size="8.5" font-weight="700" fill="#8B5CF6" text-anchor="middle">100%</text>
        <text x="204.5" y="106" font-size="7.5" font-weight="600" fill="#3F3F46" text-anchor="middle">AI Context</text>
        <text x="204.5" y="115" font-size="7.5" font-weight="600" fill="#3F3F46" text-anchor="middle">Hallucinations</text>

        <!-- Col 4: Demand for Citations (100%) -->
        <rect x="252" y="20" width="45" height="75" rx="3" fill="#C2410C" />
        <text x="274.5" y="16" font-size="8.5" font-weight="700" fill="#C2410C" text-anchor="middle">100%</text>
        <text x="274.5" y="106" font-size="7.5" font-weight="600" fill="#3F3F46" text-anchor="middle">Source Citation</text>
        <text x="274.5" y="115" font-size="7.5" font-weight="600" fill="#3F3F46" text-anchor="middle">Requirement</text>
      </svg>
    </div>
  </div>

  <!-- Core Table of Video & Empirical Insights -->
  <div class="section-title">Empirical Evidence Matrix: 7 Executive Video Transcripts & Surveys</div>
  <table class="metrics-table">
    <thead>
      <tr>
        <th style="width: 22%;">Sector & Source</th>
        <th style="width: 32%;">Empirical Evidence & Core Quote</th>
        <th style="width: 14%;">Quantified Impact</th>
        <th style="width: 32%;">Breno Architectural Resolution</th>
      </tr>
    </thead>
    <tbody>
      <tr>
        <td><strong>AEC & Construction</strong><br/><span style="color:#6D28D9; font-weight:600;">archyclouds.mp4</span> (Adnan Ismail, CEO)</td>
        <td>Site engineers forget office-approved revisions. <em>"You wait 2 to 3 days to get what you want... Answers must link to original documents, not blind AI."</em></td>
        <td><span class="badge badge-danger">24–40 hrs/wk</span><br/><span style="font-size:8.5px; color:#71717A;">Lost to search</span></td>
        <td><strong>Federated Document Ingestion:</strong> Connects drawings, revisions & site notes with line-level source citations.</td>
      </tr>
      <tr>
        <td><strong>Public Sector MDAs</strong><br/><span style="color:#6D28D9; font-weight:600;">Chuke.mov</span> (Chuks Maurice, TA to MD)</td>
        <td>Cross-portal blindness: files in OneDrive cannot be searched by Google Drive users. Manual registry codes (<code>0210-...</code>) collapsed under human workflow burden.</td>
        <td><span class="badge badge-danger">Portal Blindness</span><br/><span style="font-size:8.5px; color:#71717A;">Silo isolation</span></td>
        <td><strong>Cross-Model Memory Synchronization:</strong> Auto-generated reference IDs, timestamps & author attribution across all drives.</td>
      </tr>
      <tr>
        <td><strong>Multi-Model Tech</strong><br/><span style="color:#6D28D9; font-weight:600;">Tedx.mov & IMG_4310</span> (Hedette / Joshua)</td>
        <td>Workers constantly switch between Claude, ChatGPT, Gemini & DeepSeek. <em>"You have to start from scratch every time... transfer of memory is the #1 problem."</em></td>
        <td><span class="badge badge-metric">96.4% Multi-AI</span><br/><span style="font-size:8.5px; color:#71717A;">89.5% daily repeat</span></td>
        <td><strong>Persistent Intelligence Layer:</strong> Decoupled memory layer that maintains project context beneath any frontier LLM.</td>
      </tr>
      <tr>
        <td><strong>Engineering & NGOs</strong><br/><span style="color:#6D28D9; font-weight:600;">IMG_4305 & Mrs. Dangote</span> (Daniel / Aisha)</td>
        <td>Departing staff take project context in their heads. <em>"When employees leave, projects stall out... WhatsApp & email records have zero connection."</em></td>
        <td><span class="badge badge-danger">53.6% Lost Work</span><br/><span style="font-size:8.5px; color:#71717A;">Handovers fail</span></td>
        <td><strong>Immutable Organizational Memory:</strong> Automatically retains institutional history, decisions, and communications permanently.</td>
      </tr>
      <tr>
        <td><strong>Market Readiness</strong><br/><span style="color:#6D28D9; font-weight:600;">Surveys (Forms 1, 2, 3)</span> (N=47 Combined)</td>
        <td>Users demand strict data privacy, zero model training on company data, deterministic RBAC, and approval-gated actions. 13 named pilot waitlist leads.</td>
        <td><span class="badge badge-success">78.5% WTP</span><br/><span style="font-size:8.5px; color:#71717A;">0% Refusal</span></td>
        <td><strong>Deterministic Governance:</strong> Strict API-level RBAC (<code>governance/access</code>), self-hostable encryption, and audit logging.</td>
      </tr>
    </tbody>
  </table>

  <!-- Strategic Takeaways & Next Steps -->
  <div class="takeaways-box">
    <div class="section-title" style="margin-bottom:3px;">Strategic Insights & Product Roadmap Realignment</div>
    <div class="takeaways-grid">
      <div class="takeaway-item">
        <div class="takeaway-title">1. Stop Cross-Silo Blindness</div>
        <div class="takeaway-body">Ingestion targeting <strong>1,000 connected sources</strong> (WhatsApp, OneDrive, Google Drive, CAD/PDFs) bridges fragmented portals into one unified neural index.</div>
      </div>
      <div class="takeaway-item">
        <div class="takeaway-title">2. Inter-AI Context Foundation</div>
        <div class="takeaway-body">Position Breno as the neutral memory layer underneath all AI models, eliminating the <strong>89.5% context re-entry tax</strong> when switching between LLMs.</div>
      </div>
      <div class="takeaway-item">
        <div class="takeaway-title">3. Traceable Enterprise Trust</div>
        <div class="takeaway-body">Every answer must provide clickable document citations. Pair zero-hallucination RAG with deterministic, unbypassable access control rules.</div>
      </div>
    </div>
  </div>

  <!-- Footer -->
  <div class="footer">
    <div class="footer-brand">BRENO<span>.</span> INTELLIGENCE LAYER — CONFIDENTIAL EXECUTIVE BRIEFING</div>
    <div>Document ID: BRN-MKT-2026-V1 &nbsp;|&nbsp; Verified by Field Discovery (N=54) &nbsp;|&nbsp; Exactly Page 1 of 1</div>
  </div>
</div>

</body>
</html>
"""

html_path = r"C:\Users\im_ad\Desktop\breno\docs\reports\breno_video_market_analysis.html"
with open(html_path, "w", encoding="utf-8") as f:
    f.write(html_content)

print(f"HTML generated at: {html_path}")

# Run Microsoft Edge to convert HTML to PDF
edge_path = r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"
pdf_out_downloads = r"C:\Users\im_ad\Downloads\breno_internal_analysis.pdf"
pdf_out_backup = r"C:\Users\im_ad\Desktop\breno\docs\reports\breno_internal_analysis.pdf"

cmd = [
    edge_path,
    "--headless",
    "--disable-gpu",
    "--no-pdf-header-footer",
    f"--print-to-pdf={pdf_out_backup}",
    html_path
]

res = subprocess.run(cmd, capture_output=True, text=True)
print("Edge exit code:", res.returncode)
if os.path.exists(pdf_out_backup):
    print("PDF successfully generated at:", pdf_out_backup, "Size:", os.path.getsize(pdf_out_backup))
    # Also copy to Downloads folder as requested
    import shutil
    shutil.copyfile(pdf_out_backup, pdf_out_downloads)
    print("PDF copied to:", pdf_out_downloads)
else:
    print("PDF generation failed:", res.stderr)
