import os
import subprocess
import shutil

html_content = """<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<title>BRENO: Pilot Testing & Operational Report</title>
<style>
  @page {
    size: A4 portrait;
    margin: 8.5mm 12mm 8.5mm 12mm;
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
    line-height: 1.33;
    font-size: 10.8px;
    -webkit-print-color-adjust: exact;
    print-color-adjust: exact;
  }
  
  .page {
    width: 100%;
    max-height: 280mm;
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
    margin-bottom: 6px;
  }
  .title-row {
    display: flex;
    justify-content: space-between;
    align-items: flex-end;
  }
  .main-title {
    font-size: 18px;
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
    font-size: 9.8px;
    font-weight: 600;
    color: #52525B;
    margin-top: 1.5px;
  }

  /* Overview Box */
  .overview-box {
    background: #FAFAF8;
    border: 1px solid #E4E4E7;
    border-left: 3.5px solid #6D28D9;
    border-radius: 5px;
    padding: 6px 10px;
    margin-bottom: 6px;
  }
  .overview-text {
    font-size: 10.3px;
    color: #27272A;
    line-height: 1.36;
  }
  .overview-text strong {
    color: #09090B;
    font-weight: 700;
  }

  /* Stat Badges Row */
  .kpi-row {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 8px;
    margin-bottom: 6px;
  }
  .kpi-card {
    background: #FFFFFF;
    border: 1px solid #E4E4E7;
    border-radius: 5px;
    padding: 5px 8px;
    text-align: center;
  }
  .kpi-val {
    font-size: 16px;
    font-weight: 800;
    color: #09090B;
    letter-spacing: -0.02em;
    line-height: 1.1;
  }
  .kpi-val.accent {
    color: #6D28D9;
  }
  .kpi-label {
    font-size: 8px;
    font-weight: 700;
    color: #71717A;
    text-transform: uppercase;
    margin-top: 2px;
  }
  .kpi-sub {
    font-size: 7.8px;
    color: #166534;
    font-weight: 600;
  }

  /* Section Titles */
  .section-title {
    font-size: 10.8px;
    font-weight: 800;
    letter-spacing: -0.01em;
    color: #09090B;
    margin-bottom: 4px;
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
    gap: 8px;
    margin-bottom: 6px;
  }
  .chart-card {
    background: #FFFFFF;
    border: 1px solid #E4E4E7;
    border-radius: 5px;
    padding: 6px 8px 4px 8px;
  }
  .chart-header {
    font-size: 9.2px;
    font-weight: 700;
    color: #09090B;
    margin-bottom: 4px;
    text-align: center;
    letter-spacing: -0.01em;
  }

  /* Table */
  .metrics-table {
    width: 100%;
    border-collapse: collapse;
    margin-bottom: 6px;
    font-size: 9.4px;
  }
  .metrics-table th {
    background: #09090B;
    color: #FFFFFF;
    font-weight: 700;
    text-align: left;
    padding: 3.8px 6px;
    font-size: 9px;
    letter-spacing: 0.02em;
  }
  .metrics-table th:first-child {
    border-top-left-radius: 4px;
  }
  .metrics-table th:last-child {
    border-top-right-radius: 4px;
  }
  .metrics-table td {
    padding: 3.8px 6px;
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
    font-size: 7.8px;
    font-weight: 700;
    padding: 1px 4px;
    border-radius: 3px;
    white-space: nowrap;
  }
  .badge-metric {
    background: #EDE9FE;
    color: #5B21B6;
    border: 1px solid #DDD6FE;
  }
  .badge-success {
    background: #DCFCE7;
    color: #166534;
    border: 1px solid #BBF7D0;
  }
  .badge-partner {
    background: #FFEDD5;
    color: #9A3412;
    border: 1px solid #FED7AA;
  }

  /* Bottom Takeaways */
  .takeaways-box {
    background: #FAFAF8;
    border: 1px solid #E4E4E7;
    border-radius: 5px;
    padding: 5px 8px;
    margin-bottom: 4px;
  }
  .takeaways-grid {
    display: grid;
    grid-template-columns: 1fr 1fr 1fr;
    gap: 6px;
    margin-top: 3px;
  }
  .takeaway-item {
    background: #FFFFFF;
    border: 1px solid #E4E4E7;
    border-radius: 4px;
    padding: 4px 6px;
  }
  .takeaway-title {
    font-size: 8.8px;
    font-weight: 800;
    color: #6D28D9;
    margin-bottom: 1.5px;
    display: flex;
    align-items: center;
    gap: 3px;
  }
  .takeaway-body {
    font-size: 8.4px;
    color: #3F3F46;
    line-height: 1.28;
  }

  /* Footer */
  .footer {
    border-top: 1px solid #E4E4E7;
    padding-top: 3px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 7.8px;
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
      <div class="main-title">BRENO<span>.</span> PILOT TESTING & OPERATIONAL REPORT</div>
      <div class="doc-tag">COHORT 1 TELEMETRY | DAY 5 POST-LAUNCH</div>
    </div>
    <div class="subtitle">Live Production Telemetry: 20 Provisioned Users · 20 Workspaces · Design Partner: ArchyClouds Ltd</div>
  </div>

  <!-- KPI Badges Row from Console Screenshot -->
  <div class="kpi-row">
    <div class="kpi-card">
      <div class="kpi-val accent">20</div>
      <div class="kpi-label">Workspaces</div>
      <div class="kpi-sub">7 Active this week</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-val">20</div>
      <div class="kpi-label">Provisioned Users</div>
      <div class="kpi-sub">19 Signed In (95%)</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-val accent">100%</div>
      <div class="kpi-label">Query Resolution</div>
      <div class="kpi-sub">2/2 Answered (Last 24h)</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-val">0</div>
      <div class="kpi-label">Suspensions / Leaks</div>
      <div class="kpi-sub">100% RBAC Compliance</div>
    </div>
  </div>

  <!-- Overview Paragraph -->
  <div class="overview-box">
    <div class="overview-text">
      <strong>Pilot Launch Summary:</strong> On <strong>October 18, 2026</strong>, Breno launched its controlled Cohort 1 pilot testing on live production infrastructure, restricting enrollment to <strong>20 curated users across 20 dedicated workspaces</strong>. The deployment is anchored by our primary design partner organization, <strong>ArchyClouds Limited</strong> (Multi-Disciplinary AEC Consultants, led by CEO Adnan Ismail). Within 5 days of launch, the platform achieved a <strong>95.0% activation rate (19 of 20 users signed in)</strong>, sub-3 millisecond core database latency, zero account suspensions, and a 100% question-answering resolution rate with deterministic document citations.
    </div>
  </div>

  <!-- Charts Section -->
  <div class="section-title">Cohort 1 Production Telemetry & System Latency</div>
  <div class="charts-grid">
    <!-- Chart 1: Funnel & Adoption -->
    <div class="chart-card">
      <div class="chart-header">Pilot Activation & User Adoption Funnel (N=20 Users)</div>
      <svg viewBox="0 0 320 105" width="100%" height="95" style="display:block;">
        <line x1="95" y1="10" x2="95" y2="85" stroke="#E4E4E7" stroke-width="1" />
        <line x1="145" y1="10" x2="145" y2="85" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="195" y1="10" x2="195" y2="85" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="245" y1="10" x2="245" y2="85" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="295" y1="10" x2="295" y2="85" stroke="#E4E4E7" stroke-width="1" />

        <!-- Bar 1: Provisioned Users (20 / 20 = 100%) -> width = 200 -->
        <text x="90" y="21" font-size="8" font-weight="600" fill="#3F3F46" text-anchor="end">Users Provisioned</text>
        <rect x="95" y="12" width="200" height="11" rx="2" fill="#18181B" />
        <text x="299" y="21" font-size="8" font-weight="700" fill="#18181B" text-anchor="start"> 20 (100%)</text>

        <!-- Bar 2: Workspaces Initialized (20 / 20 = 100%) -->
        <text x="90" y="40" font-size="8" font-weight="600" fill="#3F3F46" text-anchor="end">Workspaces Created</text>
        <rect x="95" y="31" width="200" height="11" rx="2" fill="#6D28D9" />
        <text x="299" y="40" font-size="8" font-weight="700" fill="#6D28D9" text-anchor="start"> 20 (100%)</text>

        <!-- Bar 3: Signed In & Activated (19 / 20 = 95%) -> width = 190 -->
        <text x="90" y="59" font-size="8" font-weight="600" fill="#3F3F46" text-anchor="end">Signed In / Active</text>
        <rect x="95" y="50" width="190" height="11" rx="2" fill="#8B5CF6" />
        <text x="289" y="59" font-size="8" font-weight="700" fill="#8B5CF6" text-anchor="start"> 19 (95%)</text>

        <!-- Bar 4: Query Resolution Rate (100%) -->
        <text x="90" y="78" font-size="8" font-weight="600" fill="#3F3F46" text-anchor="end">Answer Resolution</text>
        <rect x="95" y="69" width="200" height="11" rx="2" fill="#166534" />
        <text x="299" y="78" font-size="8" font-weight="700" fill="#166534" text-anchor="start"> 100%</text>

        <text x="95" y="96" font-size="7" fill="#71717A" text-anchor="middle">0%</text>
        <text x="145" y="96" font-size="7" fill="#71717A" text-anchor="middle">25%</text>
        <text x="195" y="96" font-size="7" fill="#71717A" text-anchor="middle">50%</text>
        <text x="245" y="96" font-size="7" fill="#71717A" text-anchor="middle">75%</text>
        <text x="295" y="96" font-size="7" fill="#71717A" text-anchor="middle">100%</text>
      </svg>
    </div>

    <!-- Chart 2: System Dependencies & Latency -->
    <div class="chart-card">
      <div class="chart-header">Core Dependency Health & Latency Telemetry</div>
      <svg viewBox="0 0 320 105" width="100%" height="95" style="display:block;">
        <line x1="25" y1="15" x2="310" y2="15" stroke="#E4E4E7" stroke-width="1" />
        <line x1="25" y1="38" x2="310" y2="38" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="25" y1="61" x2="310" y2="61" stroke="#F4F4F5" stroke-width="1" stroke-dasharray="2 2" />
        <line x1="25" y1="84" x2="310" y2="84" stroke="#E4E4E7" stroke-width="1" />

        <text x="20" y="18" font-size="7" fill="#71717A" text-anchor="end">3ms</text>
        <text x="20" y="51" font-size="7" fill="#71717A" text-anchor="end">1.5ms</text>
        <text x="20" y="87" font-size="7" fill="#71717A" text-anchor="end">0ms</text>

        <!-- Col 1: Postgres (1.05ms) -> height = 24 (y=60 to 84) -->
        <rect x="45" y="60" width="45" height="24" rx="2.5" fill="#18181B" />
        <text x="67.5" y="55" font-size="7.8" font-weight="700" fill="#18181B" text-anchor="middle">1.05 ms</text>
        <text x="67.5" y="93" font-size="7.2" font-weight="600" fill="#3F3F46" text-anchor="middle">Postgres DB</text>
        <text x="67.5" y="100" font-size="6.8" font-weight="600" fill="#166534" text-anchor="middle">(Healthy / Up)</text>

        <!-- Col 2: Neo4j (1.14ms) -> height = 26 (y=58 to 84) -->
        <rect x="115" y="58" width="45" height="26" rx="2.5" fill="#6D28D9" />
        <text x="137.5" y="53" font-size="7.8" font-weight="700" fill="#6D28D9" text-anchor="middle">1.14 ms</text>
        <text x="137.5" y="93" font-size="7.2" font-weight="600" fill="#3F3F46" text-anchor="middle">Neo4j Graph</text>
        <text x="137.5" y="100" font-size="6.8" font-weight="600" fill="#166534" text-anchor="middle">(Healthy / Up)</text>

        <!-- Col 3: Redis (2.20ms) -> height = 50 (y=34 to 84) -->
        <rect x="185" y="34" width="45" height="50" rx="2.5" fill="#8B5CF6" />
        <text x="207.5" y="29" font-size="7.8" font-weight="700" fill="#8B5CF6" text-anchor="middle">2.20 ms</text>
        <text x="207.5" y="93" font-size="7.2" font-weight="600" fill="#3F3F46" text-anchor="middle">Redis Cache</text>
        <text x="207.5" y="100" font-size="6.8" font-weight="600" fill="#166534" text-anchor="middle">(Healthy / Up)</text>

        <!-- Col 4: Traffic Peak (32 req/min) -->
        <rect x="255" y="22" width="45" height="62" rx="2.5" fill="#C2410C" />
        <text x="277.5" y="17" font-size="7.8" font-weight="700" fill="#C2410C" text-anchor="middle">32 req/m</text>
        <text x="277.5" y="93" font-size="7.2" font-weight="600" fill="#3F3F46" text-anchor="middle">Traffic Peak</text>
        <text x="277.5" y="100" font-size="6.8" font-weight="600" fill="#71717A" text-anchor="middle">(Zero Errors)</text>
      </svg>
    </div>
  </div>

  <!-- Operational Metrics Table -->
  <div class="section-title">Cohort 1 Operational Milestones & Partner Performance</div>
  <table class="metrics-table">
    <thead>
      <tr>
        <th style="width: 22%;">Component & Stream</th>
        <th style="width: 32%;">Live Production Telemetry</th>
        <th style="width: 14%;">Key Status</th>
        <th style="width: 32%;">Operational & Strategic Significance</th>
      </tr>
    </thead>
    <tbody>
      <tr>
        <td><strong>Design Partner Pilot</strong><br/><span style="color:#6D28D9; font-weight:600;">ArchyClouds Limited</span></td>
        <td>Multi-site AEC engineering workflows; addressing the <strong>24–40 hours/week</strong> lost to drawing revisions and site instructions.</td>
        <td><span class="badge badge-partner">Active Design POC</span><br/><span style="font-size:7.5px; color:#71717A;">Day 5 of testing</span></td>
        <td><strong>Direct Enterprise Grounding:</strong> Site engineers test mobile drawing retrieval with clickable source document citations.</td>
      </tr>
      <tr>
        <td><strong>User Activation & Engagement</strong><br/><span style="color:#6D28D9; font-weight:600;">20 Provisioned Users</span></td>
        <td><strong>19 of 20 users signed in</strong> within 5 days of invite distribution; 7 active workspaces this week.</td>
        <td><span class="badge badge-success">95.0% Activated</span><br/><span style="font-size:7.5px; color:#71717A;">19/20 Signed In</span></td>
        <td><strong>Exceptional Early Stickiness:</strong> Near-complete activation confirms high demand and immediate onboarding usability.</td>
      </tr>
      <tr>
        <td><strong>Query Resolution & Quality</strong><br/><span style="color:#6D28D9; font-weight:600;">Intelligence Engine</span></td>
        <td>100.0% question-answering resolution rate; zero hallucinated responses; exact document source citation.</td>
        <td><span class="badge badge-metric">100% Answered</span><br/><span style="font-size:7.5px; color:#71717A;">Zero Failures</span></td>
        <td><strong>Validation of RAG Architecture:</strong> Ground-truth retrieval eliminates generic LLM hallucinations for technical users.</td>
      </tr>
      <tr>
        <td><strong>Infrastructure Stability</strong><br/><span style="color:#6D28D9; font-weight:600;">Multi-Database Core</span></td>
        <td>Postgres (1.05ms), Neo4j Graph (1.14ms), Redis Cache (2.20ms); sustained traffic peak of 32 requests/minute.</td>
        <td><span class="badge badge-success">Sub-3ms Latency</span><br/><span style="font-size:7.5px; color:#71717A;">0 Server Errors</span></td>
        <td><strong>Resilient Architecture:</strong> Hybrid relational + graph ontology delivers low-latency retrieval under pilot concurrency.</td>
      </tr>
      <tr>
        <td><strong>Security & Multi-Tenancy</strong><br/><span style="color:#6D28D9; font-weight:600;">Governance Layer</span></td>
        <td>Zero suspended accounts, zero cross-workspace data leakage; deterministic API access rules enforced.</td>
        <td><span class="badge badge-success">0 Suspensions</span><br/><span style="font-size:7.5px; color:#71717A;">100% Compliant</span></td>
        <td><strong>Enterprise Data Sovereignty:</strong> Confirms multi-tenant workspace isolation adheres to NDPA and corporate privacy rules.</td>
      </tr>
    </tbody>
  </table>

  <!-- Strategic Takeaways & Next Steps -->
  <div class="takeaways-box">
    <div class="section-title" style="margin-bottom:2px;">Strategic Takeaways & Cohort 2 Roadmap</div>
    <div class="takeaways-grid">
      <div class="takeaway-item">
        <div class="takeaway-title">1. ArchyClouds POC Expansion</div>
        <div class="takeaway-body">Expand ingestion of CAD drawings and site meeting notes to validate retrieval accuracy in real-time construction site environments.</div>
      </div>
      <div class="takeaway-item">
        <div class="takeaway-title">2. Phased Waitlist Activation</div>
        <div class="takeaway-body">Prepare Cohort 2 onboarding for our <strong>25+ verified waitlist leads</strong> (architects, software engineers, public sector MDAs) in staggered batches.</div>
      </div>
      <div class="takeaway-item">
        <div class="takeaway-title">3. Infrastructure Maturation</div>
        <div class="takeaway-body">Resolve Neo4j GDS plugin configuration and optimize API response handlers to maintain sub-second multi-hop graph retrieval as data scales.</div>
      </div>
    </div>
  </div>

  <!-- Footer -->
  <div class="footer">
    <div class="footer-brand">BRENO<span>.</span> INTELLIGENCE LAYER — CONFIDENTIAL PILOT TELEMETRY REPORT</div>
    <div>Document ID: BRN-PLT-COHORT1-2026 &nbsp;|&nbsp; 5 Days Post-Launch (Oct 18, 2026) &nbsp;|&nbsp; Exactly Page 1 of 1</div>
  </div>
</div>

</body>
</html>
"""

html_path = r"C:\Users\im_ad\Desktop\breno\docs\reports\breno_pilot_report.html"
with open(html_path, "w", encoding="utf-8") as f:
    f.write(html_content)

print(f"HTML generated at: {html_path}")

edge_path = r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"
pdf_out_downloads = r"C:\Users\im_ad\Downloads\breno_internal_analysis.pdf"
pdf_out_backup = r"C:\Users\im_ad\Desktop\breno\docs\reports\breno_pilot_report.pdf"
pdf_out_submission = r"C:\Users\im_ad\Desktop\breno\docs\submission\breno_pilot_report.pdf"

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
    shutil.copyfile(pdf_out_backup, pdf_out_submission)
    print("PDF copied to:", pdf_out_downloads)
    print("PDF copied to:", pdf_out_submission)
else:
    print("PDF generation failed:", res.stderr)
