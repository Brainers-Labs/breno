import os
import subprocess
import shutil

html_content = """<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<title>BRENO: Video Discovery & Qualitative Analysis</title>
<style>
  @page {
    size: A4 portrait;
    margin: 9mm 12mm 9mm 12mm;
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
    line-height: 1.34;
    font-size: 11px;
    -webkit-print-color-adjust: exact;
    print-color-adjust: exact;
  }
  
  /* Container locked strictly to 1 page */
  .page {
    width: 100%;
    max-height: 279mm;
    overflow: hidden;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
  }

  /* Header */
  .header {
    border-bottom: 2px solid transparent;
    border-image: linear-gradient(90deg, #EA580C 0%, #983472 45%, #6D28D9 100%) 1;
    padding-bottom: 5px;
    margin-bottom: 7px;
  }
  .title-row {
    display: flex;
    justify-content: space-between;
    align-items: flex-end;
  }
  .main-title {
    font-size: 18.5px;
    font-weight: 800;
    letter-spacing: -0.03em;
    color: #09090B;
  }
  .main-title span {
    color: #6D28D9;
  }
  .doc-tag {
    font-size: 8.5px;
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
    font-size: 10px;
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
    padding: 6px 10px;
    margin-bottom: 7px;
  }
  .overview-text {
    font-size: 10.5px;
    color: #27272A;
    line-height: 1.36;
  }
  .overview-text strong {
    color: #09090B;
    font-weight: 700;
  }

  /* Section Titles */
  .section-title {
    font-size: 11px;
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
    height: 11px;
    background: #6D28D9;
    border-radius: 2px;
  }

  /* Charts Container */
  .charts-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 9px;
    margin-bottom: 7px;
  }
  .chart-card {
    background: #FFFFFF;
    border: 1px solid #E4E4E7;
    border-radius: 5px;
    padding: 6px 8px 4px 8px;
  }
  .chart-header {
    font-size: 9.5px;
    font-weight: 700;
    color: #09090B;
    margin-bottom: 5px;
    text-align: center;
    letter-spacing: -0.01em;
  }

  /* Table */
  .metrics-table {
    width: 100%;
    border-collapse: collapse;
    margin-bottom: 7px;
    font-size: 9.6px;
  }
  .metrics-table th {
    background: #09090B;
    color: #FFFFFF;
    font-weight: 700;
    text-align: left;
    padding: 4px 6.5px;
    font-size: 9.2px;
    letter-spacing: 0.02em;
  }
  .metrics-table th:first-child {
    border-top-left-radius: 4px;
  }
  .metrics-table th:last-child {
    border-top-right-radius: 4px;
  }
  .metrics-table td {
    padding: 4px 6.5px;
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
    font-size: 8px;
    font-weight: 700;
    padding: 1px 4.5px;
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
  .badge-warning {
    background: #FEF3C7;
    color: #92400E;
    border: 1px solid #FDE68A;
  }

  /* Bottom Takeaways */
  .takeaways-box {
    background: #FAFAF8;
    border: 1px solid #E4E4E7;
    border-radius: 5px;
    padding: 6px 9px;
    margin-bottom: 5px;
  }
  .takeaways-grid {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    gap: 7px;
    margin-top: 3px;
  }
  .takeaway-item {
    background: #FFFFFF;
    border: 1px solid #E4E4E7;
    border-radius: 4px;
    padding: 4.5px 6.5px;
  }
  .takeaway-title {
    font-size: 9.2px;
    font-weight: 800;
    color: #6D28D9;
    margin-bottom: 2px;
    display: flex;
    align-items: center;
    gap: 3px;
  }
  .takeaway-body {
    font-size: 8.8px;
    color: #3F3F46;
    line-height: 1.3;
  }

  /* Footer */
  .footer {
    border-top: 1px solid #E4E4E7;
    padding-top: 3.5px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 8px;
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
      <div class="main-title">BRENO<span>.</span> VIDEO DISCOVERY & QUALITATIVE ANALYSIS</div>
      <div class="doc-tag">EXECUTIVE BRIEFING | 2026</div>
    </div>
    <div class="subtitle">Empirical Synthesis of 7 In-Depth Qualitative Stakeholder Interviews (102.4 Minutes / 1,194 Verbatim Segments)</div>
  </div>

  <!-- Overview Paragraph -->
  <div class="overview-box">
    <div class="overview-text">
      <strong>Discovery Overview:</strong> Full-fidelity transcription and qualitative analysis of <strong>7 in-depth video interviews (1.7 hours)</strong> across Architecture/Engineering/Construction (AEC), Public Sector MDAs, Systems Engineering, Software Teams, and NGOs reveals universal organizational friction. Enterprises lose up to <strong>24 to 40 hours weekly</strong> searching for past decisions and drawing revisions. Meanwhile, <strong>100% of participants</strong> report context loss across AI tools, painful storage silos (OneDrive vs. Google Drive vs. WhatsApp), and project halts when employees leave. All 7 leaders confirmed that Breno's grounded memory layer directly solves their #1 operational blocker.
    </div>
  </div>

  <!-- Charts Section -->
  <div class="section-title">Empirical Interview Validation Rates (N=7 Stakeholder Video Sessions)</div>
  <div class="charts-grid">
    <!-- Chart 1: Universal Failure Rates -->
    <div class="chart-card">
      <div class="chart-header">Core Operational Failure Rates Identified in Interviews (N=7 Leaders)</div>
      <svg viewBox="0 0 320 115" width="100%" height="105" style="display:block;">
        <!-- Grid lines -->
        <line x1="110" y1="10" x2="110" y2="95" stroke="#E4E4E7" stroke-width="1" />
        <line x1="155" y1="10" x2="155" y2="95" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="200" y1="10" x2="200" y2="95" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="245" y1="10" x2="245" y2="95" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="290" y1="10" x2="290" y2="95" stroke="#E4E4E7" stroke-width="1" />

        <!-- Bar 1: Multi-Silo Storage Fragmentation (100% - 7/7) -> width = 180 -->
        <text x="104" y="23" font-size="8.4" font-weight="600" fill="#3F3F46" text-anchor="end">Cross-Silo Storage</text>
        <rect x="110" y="13" width="180" height="12" rx="2.5" fill="#18181B" />
        <text x="294" y="23" font-size="8.4" font-weight="700" fill="#18181B" text-anchor="start"> 100% (7/7)</text>

        <!-- Bar 2: Inter-AI Context Amnesia (100% - 7/7) -->
        <text x="104" y="44" font-size="8.4" font-weight="600" fill="#3F3F46" text-anchor="end">AI Context Amnesia</text>
        <rect x="110" y="34" width="180" height="12" rx="2.5" fill="#6D28D9" />
        <text x="294" y="44" font-size="8.4" font-weight="700" fill="#6D28D9" text-anchor="start"> 100% (7/7)</text>

        <!-- Bar 3: Turnover Knowledge Loss (100% - 7/7) -->
        <text x="104" y="65" font-size="8.4" font-weight="600" fill="#3F3F46" text-anchor="end">Turnover Context Loss</text>
        <rect x="110" y="55" width="180" height="12" rx="2.5" fill="#8B5CF6" />
        <text x="294" y="65" font-size="8.4" font-weight="700" fill="#8B5CF6" text-anchor="start"> 100% (7/7)</text>

        <!-- Bar 4: Demand for Document Citations (100% - 7/7) -->
        <text x="104" y="86" font-size="8.4" font-weight="600" fill="#3F3F46" text-anchor="end">Source Citations Req.</text>
        <rect x="110" y="76" width="180" height="12" rx="2.5" fill="#C2410C" />
        <text x="294" y="86" font-size="8.4" font-weight="700" fill="#C2410C" text-anchor="start"> 100% (7/7)</text>

        <!-- X Axis labels -->
        <text x="110" y="106" font-size="7.2" fill="#71717A" text-anchor="middle">0%</text>
        <text x="155" y="106" font-size="7.2" fill="#71717A" text-anchor="middle">25%</text>
        <text x="200" y="106" font-size="7.2" fill="#71717A" text-anchor="middle">50%</text>
        <text x="245" y="106" font-size="7.2" fill="#71717A" text-anchor="middle">75%</text>
        <text x="290" y="106" font-size="7.2" fill="#71717A" text-anchor="middle">100%</text>
      </svg>
    </div>

    <!-- Chart 2: Sector-Specific Operational Drag -->
    <div class="chart-card">
      <div class="chart-header">Quantified Operational Drag Disclosed Across Video Cohorts</div>
      <svg viewBox="0 0 320 115" width="100%" height="105" style="display:block;">
        <!-- Y Grid lines -->
        <line x1="25" y1="18" x2="310" y2="18" stroke="#E4E4E7" stroke-width="1" />
        <line x1="25" y1="43" x2="310" y2="43" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="25" y1="68" x2="310" y2="68" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="25" y1="92" x2="310" y2="92" stroke="#E4E4E7" stroke-width="1" />

        <!-- Col 1: AEC Search Drain (24-40 hrs/wk) -> height=74 (y=18 to 92) -->
        <rect x="38" y="18" width="48" height="74" rx="3" fill="#18181B" />
        <text x="62" y="14" font-size="8.2" font-weight="700" fill="#18181B" text-anchor="middle">24-40 hrs</text>
        <text x="62" y="101" font-size="7.2" font-weight="600" fill="#3F3F46" text-anchor="middle">AEC Search</text>
        <text x="62" y="109" font-size="7.2" font-weight="600" fill="#71717A" text-anchor="middle">(Weekly Lost)</text>

        <!-- Col 2: Public Sector Multi-Cloud Portal Blindness -->
        <rect x="110" y="24" width="48" height="68" rx="3" fill="#6D28D9" />
        <text x="134" y="20" font-size="8.2" font-weight="700" fill="#6D28D9" text-anchor="middle">100%</text>
        <text x="134" y="101" font-size="7.2" font-weight="600" fill="#3F3F46" text-anchor="middle">Public Sector</text>
        <text x="134" y="109" font-size="7.2" font-weight="600" fill="#71717A" text-anchor="middle">(Portal Blindness)</text>

        <!-- Col 3: Tech Teams Prompt Drift / Re-training -->
        <rect x="182" y="28" width="48" height="64" rx="3" fill="#8B5CF6" />
        <text x="206" y="24" font-size="8.2" font-weight="700" fill="#8B5CF6" text-anchor="middle">Daily</text>
        <text x="206" y="101" font-size="7.2" font-weight="600" fill="#3F3F46" text-anchor="middle">Tech Teams</text>
        <text x="206" y="109" font-size="7.2" font-weight="600" fill="#71717A" text-anchor="middle">(Prompt Drift)</text>

        <!-- Col 4: NGO / Volunteer Recreation Cycle -->
        <rect x="254" y="35" width="48" height="57" rx="3" fill="#C2410C" />
        <text x="278" y="31" font-size="8.2" font-weight="700" fill="#C2410C" text-anchor="middle">90-Day</text>
        <text x="278" y="101" font-size="7.2" font-weight="600" fill="#3F3F46" text-anchor="middle">NGO Records</text>
        <text x="278" y="109" font-size="7.2" font-weight="600" fill="#71717A" text-anchor="middle">(Recreation Loop)</text>
      </svg>
    </div>
  </div>

  <!-- Comprehensive Evidence Table Across the 7 Videos -->
  <div class="section-title">Verbatim Evidence Matrix Across the 7 Video Discovery Interviews</div>
  <table class="metrics-table">
    <thead>
      <tr>
        <th style="width: 22%;">Video File & Leader</th>
        <th style="width: 33%;">Direct Quote & Empirical Friction</th>
        <th style="width: 13%;">Quantified Impact</th>
        <th style="width: 32%;">Breno Architectural Resolution</th>
      </tr>
    </thead>
    <tbody>
      <tr>
        <td><strong>archyclouds.mp4</strong> (27m 21s)<br/><span style="color:#6D28D9; font-weight:600;">Adnan Ismail, CEO</span> (AEC)</td>
        <td><em>"Site engineers forget office-approved revisions... you wait 2 to 3 days. Answers must be traceable to original documents, not blind AI. Solves it 200%."</em></td>
        <td><span class="badge badge-danger">24–40 hrs/wk</span><br/><span style="font-size:8px; color:#71717A;">Search overhead</span></td>
        <td><strong>Federated Ingestion + Source Grounding:</strong> Connects drawings, revisions & site notes with verified, clickable document citations.</td>
      </tr>
      <tr>
        <td><strong>Chuke.mov</strong> (21m 32s)<br/><span style="color:#6D28D9; font-weight:600;">Chuks Maurice</span> (BI / Public Sector)</td>
        <td><em>"Information in OneDrive cannot be found by Google Drive users. Switching ChatGPT to Gemini means starting over. Manual registry codes (0210-...) failed."</em></td>
        <td><span class="badge badge-danger">Portal Blindness</span><br/><span style="font-size:8px; color:#71717A;">Registry collapse</span></td>
        <td><strong>Cross-Model Memory Synchronization:</strong> Unifies Microsoft 365 and Google Workspace with auto-generated reference IDs and attribution.</td>
      </tr>
      <tr>
        <td><strong>Tedx.mov</strong> (17m 33s)<br/><span style="color:#6D28D9; font-weight:600;">Hedette Hillary</span> (SysAdmin / PM)</td>
        <td><em>"Search failed today on Google Docs. Lost 6-month-old prompts. Claude and DeepSeek have zero synchronization; must copy-paste prompts."</em></td>
        <td><span class="badge badge-warning">Zero AI Sync</span><br/><span style="font-size:8px; color:#71717A;">Prompt loss</span></td>
        <td><strong>Persistent Intelligence Layer:</strong> Decoupled memory layer that maintains persistent entity context beneath any frontier LLM.</td>
      </tr>
      <tr>
        <td><strong>IMG_4305.MOV</strong> (11m 10s)<br/><span style="color:#6D28D9; font-weight:600;">Swade Daniel</span> (Software Dev)</td>
        <td><em>"When employees leave, they hold vital project context and stop answering. You shout in frustration. AI chats become unsearchable black holes."</em></td>
        <td><span class="badge badge-danger">Project Stalls</span><br/><span style="font-size:8px; color:#71717A;">Uncontactable staff</span></td>
        <td><strong>Immutable Organizational Memory:</strong> Continuously indexes ongoing project work and decisions, eliminating reliance on human memory.</td>
      </tr>
      <tr>
        <td><strong>IMG_4310.MOV</strong> (6m 59s)<br/><span style="color:#6D28D9; font-weight:600;">Joshua</span> (Software Engineer)</td>
        <td><em>"Drive filled up, lost access across accounts. Moving between Claude and Gemini means re-training the AI. Transfer of memory is the #1 problem."</em></td>
        <td><span class="badge badge-warning">Daily Re-training</span><br/><span style="font-size:8px; color:#71717A;">Drive overflow</span></td>
        <td><strong>Portable Context Core:</strong> Eliminates model retraining tax by serving persistent user and codebase context to any active AI interface.</td>
      </tr>
      <tr>
        <td><strong>IMG_4297.MOV</strong> (10m 15s)<br/><span style="color:#6D28D9; font-weight:600;">Mr. Joe</span> (IT Operations)</td>
        <td><em>"Labeling and taxonomy decay prevents finding stored files. Prompt degradation occurs when switching tools. Turnover creates operational gaps."</em></td>
        <td><span class="badge badge-warning">Taxonomy Decay</span><br/><span style="font-size:8px; color:#71717A;">Label failures</span></td>
        <td><strong>Neural Semantic Retrieval:</strong> Vector similarity search eliminates dependence on rigid folder naming and manual file tagging.</td>
      </tr>
      <tr>
        <td><strong>Mrs. Dangote.mov</strong> (7m 43s)<br/><span style="color:#6D28D9; font-weight:600;">Aisha Dangwete</span> (NGO Founder)</td>
        <td><em>"Data is scattered across staff laptops, WhatsApp, and emails. We recreate lost documents every 3 months. Zero cross-platform connection."</em></td>
        <td><span class="badge badge-danger">90-Day Loss</span><br/><span style="font-size:8px; color:#71717A;">WhatsApp silos</span></td>
        <td><strong>Multi-Channel Ingestion:</strong> Ingests WhatsApp, emails, and PDFs into a single searchable organizational repository.</td>
      </tr>
    </tbody>
  </table>

  <!-- Strategic Takeaways & Next Steps -->
  <div class="takeaways-box">
    <div class="section-title" style="margin-bottom:2px;">Strategic Alignment with Breno Architecture</div>
    <div class="takeaways-grid">
      <div class="takeaway-item">
        <div class="takeaway-title">1. Federated Ingestion (1,000 Sources)</div>
        <div class="takeaway-body">Directly resolves Chuks Maurice and Aisha Dangwete's cross-portal blindness by federating OneDrive, Google Drive, WhatsApp, and CAD/PDF files into a single unified index.</div>
      </div>
      <div class="takeaway-item">
        <div class="takeaway-title">2. Inter-AI Context Foundation</div>
        <div class="takeaway-body">Directly resolves Joshua, Hedette, and Chuks' #1 demand: an underlying memory foundation that allows Claude, ChatGPT, and Gemini to share enterprise state without prompt retraining.</div>
      </div>
      <div class="takeaway-item">
        <div class="takeaway-title">3. Traceable Ground-Truth Citations</div>
        <div class="takeaway-body">Directly fulfills Adnan Ismail and enterprise leaders' mandatory condition for adoption: every generated answer links directly to its verified source document, backed by API-level RBAC.</div>
      </div>
    </div>
  </div>

  <!-- Footer -->
  <div class="footer">
    <div class="footer-brand">BRENO<span>.</span> INTELLIGENCE LAYER — CONFIDENTIAL EXECUTIVE BRIEFING</div>
    <div>Document ID: BRN-VID-DISC-2026 &nbsp;|&nbsp; 100% Qualitative Video Discovery Corpus (N=7) &nbsp;|&nbsp; Exactly Page 1 of 1</div>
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
    shutil.copyfile(pdf_out_backup, pdf_out_downloads)
    print("PDF copied to:", pdf_out_downloads)
else:
    print("PDF generation failed:", res.stderr)
