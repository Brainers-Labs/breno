#!/usr/bin/env python3
"""Gate G3 A/B: Context Orchestrator ON vs OFF (Master Plan P3).

Protocol: paraphrase pairs. For each pair, the SEED question is asked first,
then the PARAPHRASE. With the orchestrator ON, the seed's answer lands in
working memory and canonical identities join the context, so the paraphrase
answer should be measurably better (confidence / grounding). With it OFF the
pipeline is byte-identical to the legacy path.

Both arms run the identical question sequence; only the org's
`context_orchestrator` feature flag differs. Metrics per paraphrase answer:
confidence, processing_time_ms, retrieved chunk count.

Usage:
  BRAIN_EMAIL=... BRAIN_PASSWORD=... ORG_ID=... python3 scripts/orchestrator-ab.py
Requires docker access to cb-backend/cb-postgres (flag toggling + API calls).
"""
import json
import os
import statistics
import subprocess
import sys
import time

PAIRS = [
    ("What storage technologies does Company Brain use?",
     "Which databases and storage systems does the platform rely on?"),
    ("What are the git commit message conventions?",
     "How should commit messages be formatted in this project?"),
    ("What quality gates must code pass before merging?",
     "What checks are required before a pull request can merge?"),
    ("What is the canonical ontology specification?",
     "How does the platform define its entity and relationship vocabulary?"),
    ("Summarize the recent commits in the Brainers repository",
     "What changed recently in the Brainers codebase?"),
    ("What does the audit report say about observability?",
     "What were the audit findings on logging and tracing?"),
]


def sh(args, input_=None):
    return subprocess.run(args, capture_output=True, text=True, input=input_)


def psql(sql):
    return sh(["docker", "exec", "cb-postgres", "psql", "-U", "postgres",
               "-d", "company_brain_dev", "-t", "-A", "-c", sql]).stdout.strip()


def api_post(path, payload, token):
    r = sh(["docker", "exec", "cb-backend", "curl", "-sS", "-m", "120",
            "-X", "POST", f"http://localhost:8080/api/v1{path}",
            "-H", f"Authorization: Bearer {token}",
            "-H", "Content-Type: application/json",
            "-d", json.dumps(payload)])
    try:
        return json.loads(r.stdout, strict=False)
    except json.JSONDecodeError:
        return None


def login(email, password):
    d = api_post("/auth/login", {"email": email, "password": password}, "")
    return d["data"]["access_token"]


def set_flag(org, enabled):
    psql(f"UPDATE feature_flags SET enabled={'true' if enabled else 'false'} "
         f"WHERE org_id='{org}' AND key='context_orchestrator'")


def clear_working_memory(org):
    psql(f"DELETE FROM memory_records WHERE org_id='{org}' AND layer='working'")


def ask(question, token, retries=2):
    for _ in range(retries + 1):
        d = api_post("/search/ask", {"question": question}, token)
        if d and d.get("success"):
            e = d["data"]
            return {"confidence": e["confidence"],
                    "ms": e["processing_time_ms"],
                    "chunks": len(e.get("evidence") or [])}
        time.sleep(3)
    return None


def run_arm(label, org, email, password):
    print(f"\n=== ARM: orchestrator {label} ===")
    clear_working_memory(org)
    results = []
    token = login(email, password)
    for i, (seed, para) in enumerate(PAIRS, 1):
        token = login(email, password)  # 15-min token hygiene
        s = ask(seed, token)
        p = ask(para, token)
        if p is None:
            print(f" pair {i}: paraphrase failed, skipping")
            continue
        print(f" pair {i}: seed_conf={s['confidence'] if s else '?'} "
              f"para_conf={p['confidence']:.3f} ms={p['ms']} chunks={p['chunks']}")
        results.append(p)
    return results


def main():
    email = os.environ.get("BRAIN_EMAIL")
    password = os.environ.get("BRAIN_PASSWORD")
    org = os.environ.get("ORG_ID")
    if not (email and password and org):
        sys.exit("set BRAIN_EMAIL, BRAIN_PASSWORD, ORG_ID")

    set_flag(org, False)
    off = run_arm("OFF", org, email, password)
    set_flag(org, True)
    on = run_arm("ON", org, email, password)

    def agg(rows, key):
        vals = [r[key] for r in rows]
        return statistics.mean(vals) if vals else 0.0

    print("\n=== G3 A/B RESULT (paraphrase answers) ===")
    print(f"{'metric':22} {'OFF':>10} {'ON':>10}")
    for key, name in [("confidence", "avg confidence"), ("ms", "avg latency ms"),
                      ("chunks", "avg evidence chunks")]:
        print(f"{name:22} {agg(off, key):>10.3f} {agg(on, key):>10.3f}")
    recalls = psql("SELECT count(*) FROM reasoning_traces WHERE step_name='Memory Recall' "
                   "AND created_at > now() - interval '30 min'")
    print(f"\nMemory Recall trace steps in the ON arm window: {recalls}")


if __name__ == "__main__":
    main()
