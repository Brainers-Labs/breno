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

# Class B — memory-dependent questions: answerable ONLY from conversational
# memory (the orchestrator's designed use case). The seed plants the memory;
# the follow-up references the conversation, not the documents. With the
# orchestrator OFF there is no memory, so a refusal is the correct behavior —
# the A/B measures the capability the flag adds.
MEMORY_PAIRS = [
    ("What storage technologies does Company Brain use?",
     "What did I previously ask you about storage?"),
    ("What quality gates must code pass before merging?",
     "Summarize the questions I have asked you so far in this session."),
    ("Summarize the recent commits in the Brainers repository",
     "Earlier I asked about recent repository activity — what did you tell me?"),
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


REPS = 2  # paraphrase repetitions per pair, to average retrieval variance


def run_arm(label, org, email, password):
    print(f"\n=== ARM: orchestrator {label} ===")
    clear_working_memory(org)
    results = {}  # pair index -> list of paraphrase results
    for i, (seed, para) in enumerate(PAIRS, 1):
        token = login(email, password)  # 15-min token hygiene
        s = ask(seed, token)
        runs = []
        for _ in range(REPS):
            p = ask(para, token)
            if p:
                runs.append(p)
        if not runs:
            print(f" pair {i}: paraphrase failed, skipping")
            continue
        conf = statistics.mean(r["confidence"] for r in runs)
        print(f" pair {i}: seed_conf={s['confidence'] if s else '?'} "
              f"para_conf={conf:.3f} (n={len(runs)}) "
              f"refusals={sum(1 for r in runs if r['confidence'] == 0)}")
        results[i] = runs
    return results


def main():
    email = os.environ.get("BRAIN_EMAIL")
    password = os.environ.get("BRAIN_PASSWORD")
    org = os.environ.get("ORG_ID")
    if not (email and password and org):
        sys.exit("set BRAIN_EMAIL, BRAIN_PASSWORD, ORG_ID")

    global PAIRS
    base_pairs = PAIRS
    set_flag(org, False)
    off = run_arm("OFF", org, email, password)
    set_flag(org, True)
    on = run_arm("ON", org, email, password)

    # Class B: memory-dependent capability check.
    print("\n=== CLASS B: memory-dependent questions ===")
    PAIRS = MEMORY_PAIRS
    set_flag(org, False)
    off_b = run_arm("OFF (class B)", org, email, password)
    set_flag(org, True)
    on_b = run_arm("ON (class B)", org, email, password)
    PAIRS = base_pairs

    def answered(arm):
        rows = [r for runs in arm.values() for r in runs]
        return sum(1 for r in rows if r["confidence"] > 0), len(rows)

    ao, no = answered(off_b)
    an, nn = answered(on_b)
    print(f"\nclass B answered: OFF {ao}/{no}  ON {an}/{nn}")

    def flat(arm):
        return [r for runs in arm.values() for r in runs]

    def agg(rows, key):
        vals = [r[key] for r in rows]
        return statistics.mean(vals) if vals else 0.0

    print("\n=== G3 A/B RESULT (paraphrase answers) ===")
    print(f"{'metric':26} {'OFF':>10} {'ON':>10}")
    for key, name in [("confidence", "avg confidence"), ("ms", "avg latency ms"),
                      ("chunks", "avg evidence chunks")]:
        print(f"{name:26} {agg(flat(off), key):>10.3f} {agg(flat(on), key):>10.3f}")
    r_off = sum(1 for r in flat(off) if r["confidence"] == 0)
    r_on = sum(1 for r in flat(on) if r["confidence"] == 0)
    print(f"{'refusals':26} {r_off:>10} {r_on:>10}")

    # Paired comparison on pairs answered by BOTH arms (refusal runs excluded):
    # this is the honest per-question effect, insulated from retrieval variance.
    wins = losses = ties = 0
    for i in sorted(set(off) & set(on)):
        o = [r["confidence"] for r in off[i] if r["confidence"] > 0]
        n = [r["confidence"] for r in on[i] if r["confidence"] > 0]
        if not o or not n:
            continue
        do, dn = statistics.mean(o), statistics.mean(n)
        delta = dn - do
        print(f" pair {i}: OFF={do:.3f} ON={dn:.3f} delta={delta:+.3f}")
        if delta > 0.02: wins += 1
        elif delta < -0.02: losses += 1
        else: ties += 1
    print(f"paired verdict: ON wins={wins} losses={losses} ties={ties}")
    recalls = psql("SELECT count(*) FROM reasoning_traces WHERE step_name='Memory Recall' "
                   "AND created_at > now() - interval '30 min'")
    print(f"\nMemory Recall trace steps in the ON arm window: {recalls}")


if __name__ == "__main__":
    main()
