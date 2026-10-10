#!/usr/bin/env python3
"""Print the span tree(s) in a raw OTLP/HTTP capture.

Why this exists: `strings spans.bin | grep rag.` tells you which spans were
*emitted*. It cannot tell you whether they belong to the request that caused
them — an uninjected `traceparent` produces two unrelated traces and looks
exactly like a joined one from the names alone. This decodes the trace id, span
id and parent span id and rebuilds the tree, which is the only thing that
actually settles it.

Two encodings arrive in one capture, and this is the trap it exists to avoid:
the Go SDK's otlptracehttp sends **protobuf**, and the JS
`@opentelemetry/exporter-trace-otlp-http` sends **JSON**. A protobuf-only walk
parses the start of the file and then stops dead at the first JSON body, so
every span after it — in practice, every span from the BFF — silently vanishes,
and a joined trace reads as two. Both are decoded here.

    python3 scripts/otlp-span-tree.py spans.bin                  # every trace
    python3 scripts/otlp-span-tree.py spans.bin 'search/ask'      # roots matching
    python3 scripts/otlp-span-tree.py spans.bin --by-service      # name services per trace
    python3 scripts/otlp-span-tree.py spans.bin --list            # counts only

The receiver in docs/runbooks/e2e-live.md writes each POST body verbatim, so
each body is a complete ExportTraceServiceRequest — `repeated ResourceSpans
resource_spans = 1` for protobuf, `{"resourceSpans":[…]}` for JSON.
"""
from __future__ import annotations

import collections
import json
import sys


# --- protobuf ---------------------------------------------------------------

def varint(buf: bytes, i: int) -> tuple[int, int]:
    shift = value = 0
    while True:
        b = buf[i]
        i += 1
        value |= (b & 0x7F) << shift
        if not b & 0x80:
            return value, i
        shift += 7


def fields(buf: bytes):
    """Yield (field_number, wire_type, value) for one message body."""
    i, n = 0, len(buf)
    while i < n:
        key, i = varint(buf, i)
        fn, wt = key >> 3, key & 7
        if wt == 0:
            value, i = varint(buf, i)
        elif wt == 2:
            length, i = varint(buf, i)
            value = buf[i:i + length]
            i += length
        elif wt == 5:
            value = buf[i:i + 4]
            i += 4
        elif wt == 1:
            value = buf[i:i + 8]
            i += 8
        else:
            raise ValueError(f"unexpected wire type {wt} at byte {i}")
        yield fn, wt, value


def string_field(buf: bytes, want: int, default: str = "") -> str:
    for fn, wt, value in fields(buf):
        if fn == want and wt == 2:
            return value.decode("utf-8", "replace")
    return default


def parse_protobuf(raw: bytes):
    """Spans in one protobuf stretch, plus whether it ended cleanly."""
    spans: list[tuple[str, str, str, str, str]] = []
    i = 0
    while i < len(raw):
        if len(raw) - i < 2:
            return spans, False
        try:
            key, j = varint(raw, i)
            if key >> 3 != 1 or key & 7 != 2:
                return spans, False
            length, j = varint(raw, j)
            if j + length > len(raw):
                return spans, False
            resource_spans, i = raw[j:j + length], j + length

            service = ""
            for fn, wt, resource in fields(resource_spans):
                if fn != 1 or wt != 2:  # Resource
                    continue
                for fn2, wt2, attr in fields(resource):
                    if fn2 != 1 or wt2 != 2:  # repeated KeyValue
                        continue
                    if string_field(attr, 1) == "service.name":
                        for fn3, wt3, value in fields(attr):
                            if fn3 == 2 and wt3 == 2:
                                service = string_field(value, 1)

            for fn, wt, scope_spans in fields(resource_spans):
                if fn != 2 or wt != 2:  # ScopeSpans
                    continue
                for fn2, wt2, span in fields(scope_spans):
                    if fn2 != 2 or wt2 != 2:  # Span
                        continue
                    trace_id = span_id = parent = name = ""
                    for fn3, wt3, value in fields(span):
                        if wt3 != 2:
                            continue
                        if fn3 == 1:
                            trace_id = value.hex()
                        elif fn3 == 2:
                            span_id = value.hex()
                        elif fn3 == 4:
                            parent = value.hex()
                        elif fn3 == 5:
                            name = value.decode("utf-8", "replace")
                    if name:
                        spans.append((trace_id, span_id, parent, name, service))
        except (IndexError, ValueError):
            return spans, False
    return spans, True


# --- OTLP/JSON --------------------------------------------------------------

def parse_json_payloads(raw: bytes):
    """Spans in every OTLP/JSON body, and the byte ranges they occupy."""
    decoder = json.JSONDecoder()
    spans: list[tuple[str, str, str, str, str]] = []
    ranges: list[tuple[int, int]] = []
    i = 0
    while True:
        start = raw.find(b'{"resourceSpans"', i)
        if start < 0:
            break
        try:
            obj, end = decoder.raw_decode(raw[start:].decode("utf-8", "replace"))
        except ValueError:
            break
        ranges.append((start, start + end))
        i = start + end
        for resource_spans in obj.get("resourceSpans", []):
            service = ""
            for attr in resource_spans.get("resource", {}).get("attributes", []):
                if attr.get("key") == "service.name":
                    service = attr.get("value", {}).get("stringValue", "")
            for scope_spans in resource_spans.get("scopeSpans", []):
                for span in scope_spans.get("spans", []):
                    spans.append((
                        span.get("traceId", ""),
                        span.get("spanId", ""),
                        span.get("parentSpanId", ""),
                        span.get("name", ""),
                        service,
                    ))
    return spans, ranges


def parse(path: str):
    """Decode a capture holding protobuf and/or JSON OTLP bodies."""
    raw = open(path, "rb").read()
    json_spans, json_ranges = parse_json_payloads(raw)

    # Protobuf lives in the gaps between the JSON bodies. Walking the gaps
    # rather than the whole file is what keeps a JSON body from truncating the
    # protobuf walk — the bug that made a joined trace look like two.
    spans = list(json_spans)
    previous, dropped = 0, 0
    for start, end in json_ranges + [(len(raw), len(raw))]:
        if start > previous:
            chunk_spans, clean = parse_protobuf(raw[previous:start])
            spans.extend(chunk_spans)
            if not clean:
                dropped += 1
        previous = max(previous, end)
    if dropped:
        print(f"note: {dropped} protobuf stretch(es) ended mid-message "
              f"(a killed receiver); their spans are partial", file=sys.stderr)
    return spans, len(json_spans), len(spans) - len(json_spans)


# --- rendering --------------------------------------------------------------

def main() -> int:
    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    if not args:
        print(__doc__)
        return 2
    spans, n_json, n_pb = parse(args[0])
    match = args[1] if len(args) > 1 else ""
    by_service = "--by-service" in sys.argv

    traces: dict[str, list] = collections.defaultdict(list)
    for span in spans:
        traces[span[0]].append(span)

    if "--list" in sys.argv or not match:
        services = collections.Counter(s[4] for s in spans)
        joined = sum(1 for g in traces.values() if len({s[4] for s in g}) > 1)
        print(f"spans={len(spans)} (json={n_json}, protobuf={n_pb}) "
              f"traces={len(traces)} spanning-more-than-one-service={joined}")
        print("services: " + ", ".join(f"{k}={v}" for k, v in sorted(services.items())))
        if "--list" in sys.argv:
            return 0

    shown = 0
    for trace_id, group in traces.items():
        children = collections.defaultdict(list)
        roots = []
        for _, span_id, parent, name, service in group:
            if parent in ("", "0" * 16):
                roots.append((span_id, name))
            else:
                children[parent].append((span_id, name))
        if not roots:
            continue
        root = roots[0]
        # Match anywhere in the trace, not just at the root: in a joined trace
        # the root belongs to whichever service was called first, so a reader
        # looking for the API route would otherwise never find it.
        if match and not any(match in n for _, _, _, n, _ in group):
            continue
        shown += 1
        services = sorted({s for *_, s in group})
        header = f"\ntrace {trace_id}  root={root[1]}  spans={len(group)}"
        if by_service:
            header += f"  services={','.join(services)}"
        print(header)
        def render(span_id: str, name: str, depth: int) -> None:
            print("  " * depth + f"- {name}")
            by_name: dict[str, list[str]] = collections.defaultdict(list)
            for child_id, child_name in children[span_id]:
                by_name[child_name].append(child_id)
            for child_name in sorted(by_name):
                ids = by_name[child_name]
                # Collapse a repeated *leaf* name into one line (db.SELECT x20);
                # a repeated name that owns a subtree is expanded, since
                # collapsing it would hide the subtree.
                if len(ids) > 1 and not any(children[i] for i in ids):
                    print("  " * (depth + 1) + f"- {child_name} x{len(ids)}")
                    continue
                for child_id in ids:
                    render(child_id, child_name, depth + 1)

        render(root[0], root[1], 1)

    if match and not shown:
        print(f"no trace matched {match!r} ({len(spans)} spans, {len(traces)} traces)")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
