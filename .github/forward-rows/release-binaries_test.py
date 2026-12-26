# SPDX-License-Identifier: Apache-2.0
"""GHA-V1-040, GHA-V1-041 (V1-5236): bind the release-binaries tag workflow and run its publish steps.

Run: python3 -B .github/forward-rows/release-binaries_test.py
No hosted calls: `gh` is a local stub, so this is a workflow extract check, not evidence of a
hosted release run.
"""
import hashlib
import json
import os
import pathlib
import re
import stat
import subprocess
import tempfile
import textwrap
import unittest

WORKFLOW = pathlib.Path(__file__).resolve().parents[1] / "workflows" / "release-binaries.yml"


def job(text, name):
    return re.search(r"(?ms)^  %s:\n(.*?)(?=^  [\w-]+:\n|\Z)" % re.escape(name), text)[1]


def step_script(job_text, step_name):
    step = re.search(r"(?ms)^      - (?:&[\w-]+\n        )?name: %s\n(.*?)(?=^      - |\Z)" % re.escape(step_name), job_text)[1]
    return textwrap.dedent(step.split("        run: |\n", 1)[1])


class ReleaseBinaries(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.text = WORKFLOW.read_text()
        cls.attest = job(cls.text, "attest")
        cls.publish = job(cls.text, "publish")

    def test_tag_push_is_the_only_trigger(self):
        on = re.search(r"(?ms)^on:\n(.*?)(?=^\S)", self.text)[1]
        self.assertEqual(on, '  push:\n    tags:\n      - "v*"\n      - "*/v*"\n\n')

    def test_only_publish_writes_and_only_after_the_environment(self):
        self.assertIn("\npermissions:\n  contents: read\n", self.text)
        for name in ("test", "build"):
            self.assertNotIn("permissions:", job(self.text, name), name)
        self.assertEqual(re.findall(r"(?m)^ +contents: (\w+)$", self.text), ["read", "read", "write"])
        self.assertIn("    needs: [build, attest]\n", self.publish)
        # Publishing is off unless the owner sets the repository variable (P1 review, round 1).
        self.assertIn("    if: vars.RELEASE_PUBLISH_ENABLED == 'true'\n", self.publish)
        self.assertEqual(self.text.count("RELEASE_PUBLISH_ENABLED == 'true'"), 1)
        self.assertEqual(re.findall(r"(?m)^    if: .*$", self.publish), ["    if: vars.RELEASE_PUBLISH_ENABLED == 'true'"])
        self.assertIn("    environment: release\n", self.publish)
        self.assertIn("    permissions:\n      contents: write\n", self.publish)
        # The write job runs no repository code: no checkout, no go, no make, no script path.
        for forbidden in ("actions/checkout", "go run", "go build", "make ", "script/", "tools/"):
            self.assertNotIn(forbidden, self.publish, forbidden)
            self.assertNotIn(forbidden, self.attest, forbidden)

    def test_only_protected_tag_builds_can_attest(self):
        self.assertIn("    needs: build\n    if: github.ref_type == 'tag' && github.ref_protected\n",
                      self.attest)
        self.assertIn("    permissions:\n      contents: read\n      id-token: write\n"
                      "      attestations: write\n    outputs:", self.attest)
        for scope in ("id-token", "attestations"):
            self.assertEqual(self.text.count(scope + ":"), 1)
        self.assertIn("uses: actions/attest@1e69f48acb82d1966a394da916b4c1698aa569d6 ", self.attest)
        self.assertIn("subject-path: '${{ runner.temp }}/release/*'", self.attest)
        self.assertIn("create-storage-record: false", self.attest)
        self.assertIn("artifact-id: ${{ steps.assets.outputs.artifact-id }}", job(self.text, "build"))
        self.assertIn("artifact-ids: ${{ needs.build.outputs.artifact-id || '0' }}", self.attest)
        self.assertIn("bundle-id: ${{ steps.retain.outputs.artifact-id }}", self.attest)
        self.assertIn("BUNDLE: ${{ steps.provenance.outputs.bundle-path }}", self.attest)
        self.assertIn("artifact-ids: ${{ needs.attest.outputs.bundle-id || '0' }}", self.publish)
        for section, steps in (
                (self.attest, ("&download-release", "&check-release", "actions/attest@",
                               "&verify-provenance", "id: retain")),
                (self.publish, ("*download-release", "*check-release", "needs.attest.outputs.bundle-id",
                                "*verify-provenance", "gh release create"))):
            offsets = [section.index(step) for step in steps]
            self.assertEqual(sorted(offsets), offsets)
            self.assertNotIn("continue-on-error", section)

    def test_build_runs_release_binary_after_the_full_test(self):
        self.assertIn("    needs: test\n", job(self.text, "build"))
        self.assertIn('go run ./tools/release-binary release --tag "$TAG" --output "$out"', self.text)
        test = job(self.text, "test")
        for command in ("go test -count=1 -timeout 30m ./...", "go vet ./...",
                        "(cd interop/cem01-go && go test -count=1 -timeout 30m ./... && go vet ./...)"):
            self.assertIn(command, test)

    def test_build_binds_the_core_gate_report_and_release_writes_the_checksums(self):
        # ARTIFACT-BIN-V0-525, -526 (V1-5473): a tag that builds corvint runs the archive gate
        # before release, release binds it with --core-gate, and SHA256SUMS comes from release.
        build = job(self.text, "build")
        gate = build.index('go run ./conformance/release-artifact-v0 archive --revision "$SHA" --output "$RUNNER_TEMP/gate/core"')
        self.assertLess(gate, build.index("go run ./tools/release-binary release"))
        self.assertIn('gate=(--core-gate "$RUNNER_TEMP/gate/core")', build)
        self.assertIn('"${gate[@]}"', build)
        self.assertNotIn("> SHA256SUMS", build)

    def test_every_action_is_pinned_by_full_sha(self):
        uses = re.findall(r"(?m)^\s*(?:- )?uses: (\S+)", self.text)
        self.assertTrue(uses)
        for ref in uses:
            self.assertRegex(ref, r"^[\w.-]+/[\w.-]+@[0-9a-f]{40}$")

    def fixture(self, tmp):
        out = pathlib.Path(tmp) / "release"
        out.mkdir()
        rows = []
        for archive in ("corvint-docs_linux_amd64.tar.gz", "corvint-docs_darwin_arm64.tar.gz",
                        "corvint-docs_linux_arm64.tar.gz"):
            (out / archive).write_bytes(archive.encode())
            rows.append("%s  %s\n" % (hashlib.sha256(archive.encode()).hexdigest(), archive))
        (out / "corvint-docs.SHA256SUMS").write_text("".join(sorted(rows, key=lambda r: r.split()[1])))
        (out / "SHA256SUMS").write_text("".join(sorted(rows, key=lambda r: r.split()[1])))
        (out / "corvint-docs.release-entry.json").write_text("{}")
        (out / "release-run.json").write_text("{}")
        manifest = json.dumps({"binaries": {"corvint-docs": {
            "sourceCommit": "a" * 40, "version": "1.0.1"}}}).encode()
        (out / "release-manifest.json").write_bytes(manifest)
        (out / "release-manifest.json.sha256").write_text(
            "%s  release-manifest.json\n" % hashlib.sha256(manifest).hexdigest())
        (out.parent / "proof").mkdir()
        (out.parent / "proof/provenance.json").write_text("fixture")
        return out

    def run_step(self, name, out, tag="corvint-docs/v1.0.1", ref=None, tags=None, fail_asset=""):
        # The gh stub answers `gh api` for the tag ref and annotated tag objects (already in the
        # --jq form "TYPE SHA"; an empty answer is a failed lookup), logs each api path, and
        # records any other call's arguments.
        stub = out.parent / "bin"
        stub.mkdir(exist_ok=True)
        gh = stub / "gh"
        gh.write_text(textwrap.dedent('''\
            #!/bin/sh
            if [ "$1" = attestation ]; then
              printf '%s\\n' "$*" >> "$RUNNER_TEMP/verified"
              [ "$3" != "$FAIL_ASSET" ]
              exit $?
            fi
            if [ "$1" = api ]; then
              echo "$2" >> "$GH_API_LOG"
              case "$2" in
                repos/o/r/git/ref/tags/"$TAG") answer=$STUB_REF ;;
                repos/o/r/git/tags/*) eval "answer=\\${STUB_TAG_${2##*/}:-}" ;;
                *) answer= ;;
              esac
              [ -n "$answer" ] || exit 1
              echo "$answer"
              exit 0
            fi
            printf "%s\\n" "$@" > "$GH_ARGS"
            '''))
        gh.chmod(gh.stat().st_mode | stat.S_IXUSR)
        env = {"PATH": "%s:%s" % (stub, os.environ["PATH"]), "TAG": tag, "SHA": "a" * 40,
               "RUNNER_TEMP": str(out.parent), "GITHUB_REF": "refs/tags/" + tag,
               "FAIL_ASSET": fail_asset,
               "GH_ARGS": str(out.parent / "gh-args"), "GH_API_LOG": str(out.parent / "gh-api"),
               "GH_REPO": "o/r", "STUB_REF": "commit " + "a" * 40 if ref is None else ref,
               "GITHUB_SERVER_URL": "https://github.invalid",
               "GITHUB_REPOSITORY": "o/r", "GITHUB_RUN_ID": "1"}
        for obj, answer in (tags or {}).items():
            env["STUB_TAG_" + obj] = answer
        return subprocess.run(["bash", "--noprofile", "--norc", "-eo", "pipefail", "-c",
                               step_script(self.publish if name.startswith("Create ") else self.attest, name)],
                              cwd=out, env=env, capture_output=True, text=True)

    def test_inventory_rejects_extra_missing_and_linked_files(self):
        for defect in ("extra", "hidden", "directory", "missing", "symlink"):
            with self.subTest(defect=defect), tempfile.TemporaryDirectory() as tmp:
                out = self.fixture(tmp)
                if defect == "directory":
                    (out / "nested").mkdir()
                elif defect in ("missing", "symlink"):
                    (out / "release-run.json").unlink()
                    if defect == "symlink":
                        (out / "release-run.json").symlink_to("SHA256SUMS")
                else:
                    (out / (".hidden" if defect == "hidden" else "extra")).touch()
                result = self.run_step("Recheck the artifact's checksums", out)
                self.assertNotEqual(result.returncode, 0, defect)

    def test_recheck_refuses_incomplete_duplicate_or_unsafe_checksum_lists(self):
        step = "Recheck the artifact's checksums"
        with tempfile.TemporaryDirectory() as tmp:
            out = self.fixture(tmp)
            for filename in ("SHA256SUMS", "corvint-docs.SHA256SUMS", "release-manifest.json.sha256"):
                sums = out / filename
                original = sums.read_bytes()
                first = original.splitlines(keepends=True)[0]
                for bad in (original[len(first):], original + first,
                            original.replace(b"  ", b"  ../release/", 1)):
                    with self.subTest(filename=filename, bad=bad):
                        sums.write_bytes(bad)
                        result = self.run_step(step, out)
                        self.assertNotEqual(result.returncode, 0)
                        self.assertIn("checksum list mismatch", result.stderr)
                sums.write_bytes(original)
            wrong_tag = self.run_step(step, out, tag="v1.0.2")
            self.assertNotEqual(wrong_tag.returncode, 0)
            self.assertIn("does not match", wrong_tag.stderr)

    def test_verify_each_asset_and_stop_on_failure(self):
        step = "Verify every release asset against the signed bundle"
        with tempfile.TemporaryDirectory() as tmp:
            out = self.fixture(tmp)
            result = self.run_step(step, out)
            self.assertEqual(result.returncode, 0, result.stderr)
            lines = (out.parent / "verified").read_text().splitlines()
            self.assertEqual(sorted(line.split()[2] for line in lines),
                             sorted("./" + p.name for p in out.iterdir()))
            for line in lines:
                self.assertIn("--bundle " + str(out.parent / "proof/provenance.json"), line)
                self.assertIn("--repo o/r --source-digest " + "a" * 40, line)
                self.assertIn("--source-ref refs/tags/corvint-docs/v1.0.1", line)
                self.assertIn("--signer-workflow o/r/.github/workflows/release-binaries.yml", line)
                self.assertIn("--deny-self-hosted-runners", line)
            self.assertNotEqual(self.run_step(step, out, fail_asset="./SHA256SUMS").returncode, 0)
            (out.parent / "proof/provenance.json").unlink()
            self.assertNotEqual(self.run_step(step, out).returncode, 0)

    def test_recheck_passes_intact_files_and_refuses_a_changed_archive(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = self.fixture(tmp)
            result = self.run_step("Recheck the artifact's checksums", out)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            (out / "corvint-docs_darwin_arm64.tar.gz").write_bytes(b"changed")
            result = self.run_step("Recheck the artifact's checksums", out)
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_recheck_refuses_a_changed_manifest(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = self.fixture(tmp)
            (out / "release-manifest.json").write_bytes(b"{}\n")
            result = self.run_step("Recheck the artifact's checksums", out)
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_release_uploads_every_file_and_marks_only_prereleases(self):
        step = "Create the GitHub release from the stopped run's artifact (GHA-V1-041)"
        for tag, prerelease in (("v1.0.0", False), ("v1.0.0-rc.1", True),
                                ("corvint-docs/v1.0.1", False), ("corvint-docs/v1.0.1-rc.2", True),
                                ("core/v1.0.0", False)):
            with self.subTest(tag=tag), tempfile.TemporaryDirectory() as tmp:
                out = self.fixture(tmp)
                result = self.run_step(step, out, tag)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                args = (out.parent / "gh-args").read_text().splitlines()
                self.assertEqual(args[:4], ["release", "create", tag, "--verify-tag"])
                self.assertEqual("--prerelease" in args, prerelease)
                self.assertIn(str(out.parent / "proof/provenance.json"), args)
                files = sorted(a[2:] for a in args if a.startswith("./"))
                self.assertEqual(files, sorted(p.name for p in out.iterdir()))

    def test_release_refuses_unless_the_remote_tag_names_the_tested_commit(self):
        # P2 review, round 1: the remote tag, peeled through annotated tags, must equal $SHA.
        step = "Create the GitHub release from the stopped run's artifact (GHA-V1-041)"
        tested, other = "a" * 40, "b" * 40
        t1, t2 = "1" * 40, "2" * 40
        nine = {("%d" % i) * 40: "tag " + ("%d" % (i + 1)) * 40 for i in range(1, 9)}
        nine["9" * 40] = "commit " + tested
        for label, ref, tags, ok in (
                ("lightweight at the tested commit", "commit " + tested, {}, True),
                ("annotated at the tested commit", "tag " + t1, {t1: "commit " + tested}, True),
                ("annotated twice at the tested commit", "tag " + t1, {t1: "tag " + t2, t2: "commit " + tested}, True),
                ("moved to another commit", "commit " + other, {}, False),
                ("annotated at another commit", "tag " + t1, {t1: "commit " + other}, False),
                ("names a tree", "tree " + tested, {}, False),
                ("lookup fails", "", {}, False),
                ("annotated object lookup fails", "tag " + t1, {}, False),
                ("deeper than eight tag objects", "tag " + "1" * 40, nine, False)):
            with self.subTest(label), tempfile.TemporaryDirectory() as tmp:
                out = self.fixture(tmp)
                result = self.run_step(step, out, "corvint-docs/v1.0.1", ref, tags)
                created = (out.parent / "gh-args").exists()
                self.assertEqual(result.returncode == 0, ok, result.stdout + result.stderr)
                self.assertEqual(created, ok, "gh release create ran: %s" % created)
                api = (out.parent / "gh-api").read_text().splitlines()
                self.assertEqual(api[0], "repos/o/r/git/ref/tags/corvint-docs/v1.0.1")
                if not ok:
                    self.assertIn("nothing is published", result.stdout)


if __name__ == "__main__":
    unittest.main()
