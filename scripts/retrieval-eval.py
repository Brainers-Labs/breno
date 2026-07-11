#!/usr/bin/env python3
"""Live retrieval-quality baseline (Master Plan P1.5 / Gate G1).

Runs a golden set of questions against POST /api/v1/search/query on a running
backend and scores whether the expected source document appears in the top
results (hit@1, hit@3, MRR). Publish the output in
docs/baselines/retrieval-baseline.md whenever the corpus or retrieval stack
changes materially.

Usage:
  BRAIN_EMAIL=... BRAIN_PASSWORD=... python3 scripts/retrieval-eval.py [base_url]

base_url defaults to http://localhost:8080.
"""
import json
import os
import sys
import urllib.request

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8080"

# Golden set: question → substring that must appear in the top result's
# document title (documents are looked up by the document_id the API returns).
GOLDEN = [
    {"q": "What storage technologies does Company Brain use and why?",              "doc": "Domain_Model"},
    {"q": "What are the core principles of the data architecture?",                 "doc": "Domain_Model"},
    {"q": "What is the canonical ontology specification?",                          "doc": "Domain_Model"},
    {"q": "What are the coding standards for Go backend code?",                     "doc": "Engineering_Standards"},
    {"q": "What are the git commit message conventions?",                           "doc": "Engineering_Standards"},
    {"q": "What quality gates must code pass before merging?",                      "doc": "Engineering_Standards"},
    {"q": "What API endpoints does the platform expose?",                           "doc": "API_Contract"},
    {"q": "Summarize the recent commits in the Brainers repository",                "doc": "github-commits"},
    {"q": "What is the Brainers repository about according to its README?",         "doc": "github-readme"},
]


def post(path, payload, token=None):
    req = urllib.request.Request(
        BASE + path,
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json",
                 **({"Authorization": f"Bearer {token}"} if token else {})})
    with urllib.request.urlopen(req, timeout=60) as r:
        return json.load(r)


def get(path, token):
    req = urllib.request.Request(
        BASE + path, headers={"Authorization": f"Bearer {token}"})
    with urllib.request.urlopen(req, timeout=60) as r:
        return json.load(r)


def main():
    email = os.environ.get("BRAIN_EMAIL")
    password = os.environ.get("BRAIN_PASSWORD")
    if not (email and password):
        sys.exit("set BRAIN_EMAIL and BRAIN_PASSWORD")

    token = post("/api/v1/auth/login", {"email": email, "password": password})["data"]["access_token"]

    # document_id → title lookup
    docs = get("/api/v1/documents/", token)["data"]
    titles = {d["id"]: d.get("title") or d.get("filename", "") for d in docs}

    hits1 = hits3 = 0
    mrr = 0.0
    rows = []
    for case in GOLDEN:
        res = post("/api/v1/search/query", {"query": case["q"]}, token)
        cands = res.get("data") or []
        rank = 0
        for i, c in enumerate(cands[:5], start=1):
            if case["doc"].lower() in titles.get(c.get("document_id", ""), "").lower():
                rank = i
                break
        hits1 += rank == 1
        hits3 += 1 <= rank <= 3
        mrr += (1.0 / rank) if rank else 0.0
        rows.append((case["q"][:58], case["doc"], rank if rank else "miss"))

    n = len(GOLDEN)
    print(f"\n{'question':60} {'expect':22} rank")
    for q, d, r in rows:
        print(f"{q:60} {d:22} {r}")
    print(f"\nn={n}  hit@1={hits1}/{n} ({100*hits1//n}%)  hit@3={hits3}/{n} ({100*hits3//n}%)  MRR={mrr/n:.3f}")


if __name__ == "__main__":
    main()
