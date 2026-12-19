# SPDX-License-Identifier: Apache-2.0
"""Review confirmed platform gaps and file them through the native Tasks CLI.

Run in an initialized Tasks checkout. Without --apply-reviewed this cannot write.
Project adapters own the inventory. Every --repo alias must name a local Git root.
"""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile


def digest(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def tasks(*args, payload=None):
    result = subprocess.run(["corvint-tasks", *args], capture_output=True, text=True,
                            input=None if payload is None else json.dumps(payload), timeout=300)
    data = json.loads(result.stdout)
    if result.returncode or data.get("outcome") != "OK":
        raise ValueError(f"Tasks {args[:2]} refused: {data.get('codes')}")
    return data


def check_revisions(repos, revisions):
    if not revisions or set(repos) != set(revisions):
        raise ValueError("supply exactly the repositories listed by the capture")
    for alias, root in repos.items():
        result = subprocess.run(["git", "--no-replace-objects", "--no-lazy-fetch", "-C", root,
                                 "rev-parse", "--show-toplevel", "--verify", "HEAD^{commit}"],
                                capture_output=True, check=True, text=True, timeout=20)
        top, head = result.stdout.splitlines()
        if Path(top).resolve() != Path(root).resolve() or head != revisions[alias]:
            raise ValueError(f"stale or incorrect checkout for {alias}")


def check_citations(repos, report):
    """Validate the exact regular blobs before accepting a review digest."""
    required = {}
    for cell in report["cells"]:
        for finding in cell.get("evidence", []):
            key = finding["repo"], finding["path"]
            required[key] = max(required.get(key, 0), finding["line"])
    total = 0
    for (alias, path), line in required.items():
        git = ["git", "--no-replace-objects", "--no-lazy-fetch", "--literal-pathspecs",
               "-C", repos[alias]]
        entry = subprocess.run(git + ["ls-tree", "-zl", report["revisions"][alias], "--", path],
                               capture_output=True, timeout=20, check=True).stdout
        metadata, _, name = entry.partition(b"\t")
        if name != path.encode() + b"\0":
            raise ValueError("citation does not identify a tracked path")
        mode, kind, blob, size = metadata.split()
        if mode not in (b"100644", b"100755") or kind != b"blob" or int(size) > 5 << 20:
            raise ValueError("citation must identify a bounded regular blob")
        total += int(size)
        if total > 100 << 20:
            raise ValueError("citation byte limit exceeded")
        content = subprocess.run(git + ["cat-file", "blob", blob.decode("ascii")],
                                 capture_output=True, timeout=20, check=True).stdout
        if b"\0" in content or len(content) != int(size) or line > len(content.splitlines()):
            raise ValueError("invalid evidence line or non-text blob")


def plan(report, queue_id, labels):
    if (report.get("schema") != "feature-parity/1" or report.get("readyForReview") is not True
            or report.get("blockers") != [] or report.get("candidates")):
        raise ValueError("unvalidated parity report")
    if not report.get("proposals"):
        return []
    template = tasks("ticket", "create", "--template", "--skeleton")["items"][0]
    if template["source"]["sourceQueueId"] != queue_id:
        raise ValueError("ticket template belongs to another queue")
    report_id = digest(report)
    actions = []
    for key in report.get("proposals", []):
        label = "parity-" + digest([queue_id, report["project"], key])[:24]
        if label in labels:
            # Never silently replace closed work or guess a link to an unrelated record.
            raise ValueError(f"link the existing {labels[label]} for {label} in the registry")
        payload = dict(template, title=f"Parity gap on {key['target']} for {key['feature']}",
                       body=f"Parity report {report_id}. Project {report['project']}.",
                       acceptanceCriteria=["Verify the feature on the target and refresh the parity report."],
                       kind="FEATURE", priority="P3", labels=["parity", label],
                       executionClass="APPROVAL_REQUIRED")
        actions.append(dict(key=key, label=label, payload=payload))
    return actions


def audit_queue():
    audit = tasks("receipt", "audit")["items"][0]
    if audit["structuralConsistency"] != "CONSISTENT" or audit["projectionAgreement"] != "AGREES":
        raise ValueError("Tasks receipt audit failed")


def sync(args):
    status = tasks("queue", "status")["items"][0]
    if status["queueId"] != args.queue or status.get("barrier"):
        raise ValueError("wrong or blocked Tasks queue")
    listing = tasks("ticket", "list", "--fields", "ticketId,status,record.labels", "--limit", "all")
    labels = {}
    for item in listing["items"]:
        for label in item.pop("record")["labels"]:
            labels[label] = item["ticketId"]
    with tempfile.TemporaryDirectory() as temp:
        tickets = Path(temp) / "tickets.json"
        tickets.write_text(json.dumps(listing), encoding="utf-8")
        command = [args.docs, "flows", "parity", "--manifest", args.manifest,
                   "--tickets", str(tickets), "--verify"]
        if args.map:
            command.extend(["--map", args.map])
        proc = subprocess.run(command,
                              stdout=subprocess.PIPE, timeout=90)
    if proc.returncode:
        if proc.returncode == 1:
            print(json.dumps({"blocked": json.loads(proc.stdout)["blockers"]}))
        return proc.returncode
    report = json.loads(proc.stdout)
    actions = plan(report, args.queue, labels)
    repos = dict(pair.split("=", 1) for pair in args.repo)
    check_revisions(repos, report["revisions"])
    check_citations(repos, report)
    reviewed = digest([args.queue, report, actions])
    print(json.dumps({"reviewDigest": reviewed, "actions": actions}), flush=True)
    if args.apply_reviewed is None:
        return 0
    if args.apply_reviewed != reviewed:
        raise ValueError("comparison changed or review missing")
    audit_queue()
    for action in actions:
        check_revisions(repos, report["revisions"])
        key, label = action["key"], action["label"]
        created = tasks("ticket", "create", "--request-id", label, "--payload-stdin", payload=action["payload"])
        ticket = created["items"][0]["ticketId"]
        print(json.dumps({"key": key, "ticketId": ticket}), flush=True)
        if tasks("ticket", "show", ticket)["items"][0]["ticketId"] != ticket:
            raise ValueError("ticket readback failed")
        audit_queue()
    return 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", required=True)
    parser.add_argument("--map", help="pinned application map for an appmap inventory")
    parser.add_argument("--docs", default="corvint-docs", help="trusted corvint-docs executable")
    parser.add_argument("--queue", required=True, help="expected full queue ID")
    parser.add_argument("--repo", action="append", default=[], help="alias=checkout")
    parser.add_argument("--apply-reviewed", help="independently reviewed dry-run digest")
    try:
        return sync(parser.parse_args())
    except (KeyError, OSError, ValueError, subprocess.SubprocessError) as exc:
        sys.exit(f"parity sync refused: {exc}")


if __name__ == "__main__":
    sys.exit(main())
