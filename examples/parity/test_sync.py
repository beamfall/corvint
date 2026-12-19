# SPDX-License-Identifier: Apache-2.0
"""Exercise the opt-in Tasks boundary without a real queue."""
import argparse
import contextlib
import io
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import sync


class SyncTest(unittest.TestCase):
    def setUp(self):
        self.key = {"feature": "play", "target": "phone"}
        self.report = {"schema": "feature-parity/1", "project": "demo", "readyForReview": True,
                       "cells": [], "blockers": [], "proposals": [self.key], "revisions": {"ui": "a" * 40}}
        self.args = argparse.Namespace(docs="local", manifest="capture", map="screens.json", repo=["ui=/tmp"],
                                       queue="queue:demo:main", apply_reviewed=None)
        self.created = []
        self.labels = []
        self.template = {"source": {"sourceQueueId": "queue:demo:main"},
                         "effects": {"coverage": "INCOMPLETE"}, "order": "0", "dependencies": []}

    def tasks(self, *args, payload=None):
        if args[:2] == ("queue", "status"):
            return {"items": [{"queueId": "queue:demo:main"}]}
        if args[:2] == ("ticket", "list"):
            return {"items": [{"ticketId": "ticket:demo:main:APP-1",
                               "record": {"labels": self.labels}}]}
        if args[:2] == ("receipt", "audit"):
            return {"items": [{"structuralConsistency": "CONSISTENT", "projectionAgreement": "AGREES"}]}
        if args == ("ticket", "create", "--template", "--skeleton"):
            return {"items": [self.template]}
        if args[:2] == ("ticket", "create"):
            for field, value in self.template.items():
                self.assertEqual(payload[field], value)
            self.assertEqual(payload["executionClass"], "APPROVAL_REQUIRED")
            self.created.append(args)
            self.labels = payload["labels"]
        else:
            self.assertEqual(args[:2], ("ticket", "show"))
        return {"items": [{"ticketId": "ticket:demo:main:APP-1"}]}

    def run_client(self, stale=False):
        with patch.object(sync, "tasks", self.tasks), patch.object(sync.subprocess, "run") as run:
            run.return_value = argparse.Namespace(returncode=0, stdout=json.dumps(self.report))
            with patch.object(sync, "check_revisions", side_effect=ValueError if stale else None):
                with contextlib.redirect_stdout(io.StringIO()) as output:
                    self.assertEqual(sync.sync(self.args), 0)
                self.assertIn("--verify", run.call_args.args[0])
                self.assertIn("screens.json", run.call_args.args[0])
                return json.loads(output.getvalue().splitlines()[0])["reviewDigest"]

    def test_payload_drift_requires_review(self):
        self.args.apply_reviewed = self.run_client()
        self.template["order"] = "1"
        with self.assertRaisesRegex(ValueError, "changed"):
            self.run_client()
        self.assertFalse(self.created)

    def test_citations_use_pinned_blob(self):
        with tempfile.TemporaryDirectory() as folder:
            def git(*args):
                return subprocess.check_output(["git", "-C", folder, *args], text=True).strip()
            git("init", "-q")
            path = Path(folder) / "file"
            path.write_text("one\n")
            git("add", "file")
            # Write a tree in the disposable fixture, with no identity or hooks.
            self.report["revisions"]["ui"] = git("write-tree")
            evidence = {"repo": "ui", "path": "file", "line": 1}
            self.report["cells"] = [{"evidence": [evidence]}]
            path.write_text("one\ntwo\n")
            sync.check_citations({"ui": folder}, self.report)
            evidence["line"] = 2
            with self.assertRaisesRegex(ValueError, "line"):
                sync.check_citations({"ui": folder}, self.report)
            evidence["path"] = "absent"
            with self.assertRaisesRegex(ValueError, "tracked path"):
                sync.check_citations({"ui": folder}, self.report)

    def test_dry_run_review_and_deduplication(self):
        self.args.apply_reviewed = self.run_client()
        self.assertFalse(self.created)
        self.run_client()
        self.assertEqual(len(self.created), 1)
        with self.assertRaisesRegex(ValueError, "existing"):
            self.run_client()
        self.assertEqual(len(self.created), 1)

    def test_stale_review_or_missing_verification_never_writes(self):
        self.args.apply_reviewed = self.run_client()
        with self.assertRaises(ValueError):
            self.run_client(stale=True)
        self.report["revisions"]["ui"] = "b" * 40
        with self.assertRaisesRegex(ValueError, "changed"):
            self.run_client()
        self.report["readyForReview"] = False
        with self.assertRaisesRegex(ValueError, "unvalidated"):
            self.run_client()
        self.assertFalse(self.created)


if __name__ == "__main__":
    unittest.main()
