#!/usr/bin/env python3
"""P8 load ladder: retrieval baselines at 100 / 1,000 / 10,000 documents.

Method (declared honestly in docs/baselines/load-ladder.md):
  - rung 100: documents go through the FULL ingestion pipeline (upload API,
    real Qwen extraction) — measures true ingestion rate and quality.
  - rungs 1k/10k: documents + single-chunk evidence are seeded directly with
    REAL text-embedding-v3 vectors (pipeline bypass, declared) — measures
    retrieval quality and latency at scale, which is what changes with corpus
    size. The LLM stages are corpus-size-independent.
  - each rung gets its own org (tenant isolation makes rungs independent),
    N needle facts planted among the filler, and is scored on needle
    retrieval hit@1/hit@5 (semantic arm) plus end-to-end /search/ask checks.
  - latency is recorded per rung for the semantic arm alone (ms), for the
    product's own /search/query — the hybrid retriever plus ranking, which is
    what the 8E ≤200 ms target is about — and for /search/ask end to end
    (8E's ≤10 s target), as p50 and p95.

Stdlib only. Requires: docker (cb-backend, cb-postgres), QWEN creds in .env.
Usage: python3 ladder.py seed100 | seedbig | measure | all
"""
import hashlib
import json
import random
import statistics
import subprocess
import sys
import time
import urllib.request
import uuid

API = "http://localhost:8080/api/v1"
RUNGS = {"100": 100, "1k": 1000, "10k": 10000}
NEEDLES_PER_RUNG = 10
EMBED_BATCH = 10
RESULTS = "tools/loadladder/results.json"

TOPICS = [
    ("engineering", "The {team} team completed a review of the {sys} subsystem. Latency targets were {n1} ms at the 95th percentile and error budgets were {n2} percent for the quarter. Deployment cadence remains weekly with canary rollouts covering {n3} percent of traffic before full promotion."),
    ("sales", "Quarterly pipeline review for the {region} region: {n1} qualified opportunities were created, with an average deal size of {n2} thousand dollars. The {team} pod exceeded quota. Renewal risk is concentrated in {n3} accounts pending executive business reviews."),
    ("hr", "Onboarding cohort {n1} completed orientation. The {team} department requested {n2} additional headcount for the second half. Engagement survey participation reached {n3} percent, with manager effectiveness trending upward across the {region} offices."),
    ("finance", "Monthly close for the {region} entity finished in {n1} business days. Cloud spend was {n2} thousand dollars, {n3} percent under forecast. The {team} cost center submitted revised projections for the {sys} program."),
    ("product", "User research on the {sys} feature showed {n1} percent task completion. The {team} squad shipped {n2} experiments; {n3} reached significance. The {region} beta cohort requested deeper integration with existing workflow tooling."),
]
TEAMS = ["Atlas", "Borealis", "Cascade", "Dynamo", "Ember", "Falcon", "Granite", "Harbor"]
REGIONS = ["EMEA", "APAC", "LATAM", "Nordics", "DACH", "ANZ"]
SYSTEMS = ["billing", "search", "identity", "telemetry", "reporting", "scheduling"]
LEADS = ["Adaora Okafor", "Bengt Larsson", "Carmen Reyes", "Dmitri Volkov", "Efe Adeyemi",
         "Farah Nasser", "Goran Ilic", "Hana Sato", "Ines Costa", "Jonas Weber"]


def sh(cmd, inp=None):
    # timeout guards against docker-exec wedges observed on this host
    r = subprocess.run(cmd, shell=True, input=inp, capture_output=True, text=True, timeout=180)
    if r.returncode != 0:
        raise RuntimeError(f"cmd failed: {cmd}\n{r.stderr[:500]}")
    return r.stdout


def pctl(xs, p):
    """Nearest-rank percentile, on the same formula the semantic-arm numbers
    have always used, so the published baseline stays comparable."""
    if not xs:
        return None
    return sorted(xs)[max(0, int(len(xs) * p) - 1)]


def rounded(x, digits=1):
    return None if x is None else round(x, digits)


def psql(sql):
    out = sh("docker exec -i cb-postgres psql -U postgres -d company_brain_dev -tA -v ON_ERROR_STOP=1",
             inp="SET row_security = off;\n" + sql)
    # drop command tags (SET/COPY/INSERT) so callers get pure result rows
    return "\n".join(l for l in out.splitlines()
                      if l and not l.startswith(("SET", "COPY", "INSERT", "UPDATE", "DELETE")))


def api(path, payload=None, token=None, method=None):
    req = urllib.request.Request(API + path, method=method or ("POST" if payload else "GET"))
    req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    body = json.dumps(payload).encode() if payload is not None else None
    with urllib.request.urlopen(req, body, timeout=120) as r:
        return json.loads(r.read())


def env_key(name):
    for line in open(".env"):
        if line.startswith(name + "="):
            return line.split("=", 1)[1].split("#")[0].strip()
    raise RuntimeError(name + " not in .env")


QWEN_KEY = env_key("QWEN_API_KEY")
QWEN_BASE = env_key("QWEN_API_BASE").rstrip("/")


def embed(texts):
    req = urllib.request.Request(QWEN_BASE + "/embeddings")
    req.add_header("Authorization", "Bearer " + QWEN_KEY)
    req.add_header("Content-Type", "application/json")
    body = json.dumps({"model": "text-embedding-v3", "input": texts, "dimensions": 1024,
                       "encoding_format": "float"}).encode()
    for attempt in range(4):
        try:
            with urllib.request.urlopen(req, body, timeout=60) as r:
                d = json.loads(r.read())
            return [e["embedding"] for e in sorted(d["data"], key=lambda e: e["index"])]
        except Exception as e:  # noqa: BLE001 — retry rate limits
            if attempt == 3:
                raise
            time.sleep(2 ** attempt)


def org_for(rung):
    email = f"p8-load-{rung}@brainers.dev"
    pw = "P8LoadLadder!123"
    try:
        api("/auth/register", {"email": email, "password": pw, "name": f"P8 Load {rung}",
                               "organization_name": f"P8 Load Org {rung}"})
    except urllib.error.HTTPError:
        pass  # already registered
    d = api("/auth/login", {"email": email, "password": pw})["data"]
    org = psql(f"SELECT om.org_id FROM organization_members om JOIN users u ON u.id=om.user_id WHERE u.email='{email}';").strip()
    return d["access_token"], org


def gen_doc(rung, i, rnd):
    if i < NEEDLES_PER_RUNG:
        code = f"Zephyr{rung.upper()}{i:02d}"
        lead = LEADS[i]
        budget = rnd.randint(2, 40) / 10
        body = (f"# Initiative brief: {code}\n\nThe {code} initiative has an approved budget of "
                f"${budget}M for this fiscal year. Its program lead is {lead}. Scope covers the "
                f"{rnd.choice(SYSTEMS)} platform for the {rnd.choice(REGIONS)} region, with "
                f"quarterly checkpoints and an executive sponsor on the {rnd.choice(TEAMS)} council.")
        return f"[LOAD] needle {code}", body, {"code": code, "lead": lead,
                                               "q": f"Who is the program lead of the {code} initiative and what is its budget?"}
    topic, tpl = TOPICS[i % len(TOPICS)]
    body = "# " + topic + " note " + str(i) + "\n\n" + tpl.format(
        team=rnd.choice(TEAMS), region=rnd.choice(REGIONS), sys=rnd.choice(SYSTEMS),
        n1=rnd.randint(3, 97), n2=rnd.randint(5, 900), n3=rnd.randint(2, 60))
    return f"[LOAD] {topic} note {i}", body, None


def seed_100():
    token, org = org_for("100")
    rnd = random.Random(100)
    needles = []
    t0 = time.time()
    for i in range(RUNGS["100"]):
        title, body, needle = gen_doc("100", i, rnd)
        if needle:
            needles.append(needle)
        safe = (f"needle_{needle['code']}.md" if needle else f"load_note_{i}.md")
        fn = f"/tmp/{safe}"
        open("/tmp/upload.md", "w").write(body)
        sh(f"docker cp /tmp/upload.md cb-backend:{fn}")
        for attempt in range(10):
            code = sh(f"docker exec cb-backend curl -s -o /dev/null -w '%{{http_code}}' -X POST {API}/documents/upload "
                      f"-H 'Authorization: Bearer {token}' -F 'file=@{fn};type=text/markdown'").strip()
            if code.startswith("2"):
                break
            if code == "401":  # 15-min token expiry mid-run
                token, _ = org_for("100")
                continue
            if attempt == 9:
                raise RuntimeError(f"upload {safe} kept failing: HTTP {code}")
            time.sleep(min(3 * (attempt + 1), 20))  # 429 backoff — the rate limit is platform config
    upload_s = time.time() - t0
    # wait for the pipeline to finish all docs
    for tick in range(240):
        left = [l for l in psql(f"SELECT count(*) FROM documents WHERE org_id='{org}' AND status NOT IN ('completed','processed','failed');").splitlines() if l and l != "SET"][0].strip()
        if left == "0":
            break
        if tick % 6 == 0:
            print(f"rung100: {left} docs still in pipeline", flush=True)
        time.sleep(10)
    total_s = time.time() - t0
    done = psql(f"SELECT status, count(*) FROM documents WHERE org_id='{org}' GROUP BY status;")
    json.dump({"org": org, "needles": needles, "upload_s": upload_s, "pipeline_total_s": total_s,
               "status_counts": done.strip()}, open("tools/loadladder/rung100.json", "w"))
    print(f"rung100: uploaded in {upload_s:.0f}s, pipeline done in {total_s:.0f}s\n{done}")


def seed_big(rung):
    token, org = org_for(rung)
    rnd = random.Random(hash(rung) & 0xffff)
    n = RUNGS[rung]
    needles, rows = [], []
    t0 = time.time()
    for i in range(n):
        title, body, needle = gen_doc(rung, i, rnd)
        if needle:
            needles.append(needle)
        rows.append((str(uuid.uuid4()), str(uuid.uuid4()), title, body))
    # documents + evidence via COPY
    doc_copy = "\n".join(f"{d}\t{org}\t{t}\t{hashlib.sha256(b.encode()).hexdigest()}\tcompleted"
                         for d, e, t, b in rows)
    psql("COPY documents (id, org_id, title, content_hash, status) FROM STDIN;\n" + doc_copy + "\n\\.\n")
    ev_copy = "\n".join(f"{e}\t{d}\t{b.replace(chr(10), ' ').replace(chr(9), ' ')}\t0.9"
                        for d, e, t, b in rows)
    psql("COPY evidence (id, doc_id, extracted_text, confidence_score) FROM STDIN;\n" + ev_copy + "\n\\.\n")
    # real embeddings, batched
    for start in range(0, n, EMBED_BATCH):
        chunk = rows[start:start + EMBED_BATCH]
        vecs = embed([b[:2000] for _, _, _, b in chunk])
        vals = ",".join(
            f"(gen_random_uuid(), '{e}', 0, '[{','.join(f'{x:.6f}' for x in v)}]', $${b.replace(chr(10),' ')[:2000]}$$, 'text-embedding-v3')"
            for (d, e, t, b), v in zip(chunk, vecs))
        psql("INSERT INTO evidence_chunk_embeddings (id, evidence_id, chunk_index, embedding_vec, chunk_text, model_name) VALUES " + vals + ";")
        if start % 500 == 0:
            print(f"{rung}: embedded {start + len(chunk)}/{n} ({time.time()-t0:.0f}s)", flush=True)
    json.dump({"org": org, "needles": needles, "seed_s": time.time() - t0},
              open(f"tools/loadladder/rung{rung}.json", "w"))
    print(f"rung{rung}: seeded {n} docs in {time.time()-t0:.0f}s")


def measure():
    out = {}
    for rung in RUNGS:
        meta = json.load(open(f"tools/loadladder/rung{rung}.json"))
        org, needles = meta["org"], meta["needles"]
        token, _ = org_for(rung)
        # semantic-arm latency + hit@k: embed each needle query, run the arm's SQL
        lat, hit1, hit5 = [], 0, 0
        for nd in needles:
            v = embed([nd["q"]])[0]
            vec = "[" + ",".join(f"{x:.6f}" for x in v) + "]"
            sql = (f"\\timing on\nSELECT e.doc_id, d.title FROM evidence_chunk_embeddings ce "
                   f"JOIN evidence e ON ce.evidence_id = e.id JOIN documents d ON e.doc_id = d.id "
                   f"WHERE d.deleted_at IS NULL AND d.org_id = '{org}' AND (d.space_id IS NULL) "
                   f"ORDER BY ce.embedding_vec <=> '{vec}'::vector LIMIT 5;")
            r = psql(sql)
            titles = [l.split("|")[1] for l in r.splitlines() if "|" in l]
            ms = [float(l.split(" ")[1]) for l in r.splitlines() if l.startswith("Time:")]
            lat.extend(ms)
            ranked = [t for t in titles if nd["code"] in t]
            if ranked and nd["code"] in titles[0]:
                hit1 += 1
            if ranked:
                hit5 += 1
        # end-to-end ask on 5 needles
        ask_lat, ask_ok = [], 0
        for nd in needles[:5]:
            t0 = time.time()
            try:
                d = api("/search/ask", {"question": nd["q"]}, token)["data"]
                ask_lat.append(time.time() - t0)
                if nd["lead"].split()[0] in d.get("answer", ""):
                    ask_ok += 1
            except Exception as ex:  # noqa: BLE001
                print(f"ask failed on {nd['code']}: {ex}")
        # retrieval through the product's own endpoint (8E's ≤200 ms target).
        # The semantic-arm SQL timed above is one arm of four, run outside the
        # API; the hybrid retriever plus ranking, with the read predicate and
        # the filters applied in SQL, is what actually answers a query.
        retrieval_lat = []
        for nd in needles:
            t0 = time.time()
            try:
                api("/search/query", {"query": nd["q"], "limit": 10}, token)
                retrieval_lat.append((time.time() - t0) * 1000)
            except Exception as ex:  # noqa: BLE001
                print(f"retrieval failed on {nd['code']}: {ex}")
        out[rung] = {
            "corpus": RUNGS[rung],
            "semantic_ms_p50": rounded(statistics.median(lat)) if lat else None,
            "semantic_ms_p95": rounded(pctl(lat, 0.95)),
            "retrieval_ms_p50": rounded(statistics.median(retrieval_lat)) if retrieval_lat else None,
            "retrieval_ms_p95": rounded(pctl(retrieval_lat, 0.95)),
            "needle_hit1": f"{hit1}/{len(needles)}",
            "needle_hit5": f"{hit5}/{len(needles)}",
            "ask_s_p50": round(statistics.median(ask_lat), 1) if ask_lat else None,
            "ask_s_p95": rounded(pctl(ask_lat, 0.95)),
            "ask_grounded_correct": f"{ask_ok}/5",
        }
        print(rung, out[rung], flush=True)
    json.dump(out, open(RESULTS, "w"), indent=2)
    print("wrote", RESULTS)


if __name__ == "__main__":
    cmd = sys.argv[1] if len(sys.argv) > 1 else "all"
    if cmd in ("seed100", "all"):
        seed_100()
    if cmd in ("seedbig", "all"):
        seed_big("1k")
        seed_big("10k")
    if cmd == "seed1k":
        seed_big("1k")
    if cmd == "seed10k":
        seed_big("10k")
    if cmd in ("measure", "all"):
        measure()
