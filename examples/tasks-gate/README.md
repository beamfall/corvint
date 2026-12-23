# Corvint tests as a Tasks gate

A `corvint-tasks` gate that runs the tests Corvint selects for a change and keeps the test receipt.
Corvint stays optional: a queue policy without this gate needs no Corvint installed.

1. Copy [`corvint-test-gate.sh`](corvint-test-gate.sh) into your repository as
   `script/corvint-test-gate.sh` and commit it.
2. Add this object to the `gates` list of your queue policy. The worktree is the directory the gate
   runs in, and `{attempt.baseCommit}` becomes the commit the attempt started from.

   ```json
   {
     "argv": ["/bin/sh", "script/corvint-test-gate.sh", "{attempt.baseCommit}"],
     "cwd": "WORKTREE",
     "env": ["GOCACHE", "GOTOOLCHAIN", "HOME", "PATH", "TMPDIR"],
     "evidence": ["output"],
     "expected": {"exitCode": "0", "reducer": null},
     "gateId": "corvint-test",
     "inputs": [],
     "kind": "COMMAND",
     "required": true,
     "reusable": false,
     "sharedResource": null,
     "timeoutSeconds": "1800"
   }
   ```

3. Name each entry of the gate's `env` in the policy's `environment.allowedEnvKeys` too.
   `corvint-tasks` refuses a policy whose gate asks for another name.

The gate runs `corvint affected` and `corvint test` against the base commit, then stores the receipt
with `corvint-tasks receipt put`. It passes only when `corvint test` passes. A failed run stores its
receipt too. These reasons, printed on stderr with exit status 2, never pass the gate:

| Reason | Meaning |
|---|---|
| `corvint-not-installed` | There is no `corvint` on `PATH` |
| `corvint-receipt-missing` | `corvint test` wrote no receipt file |
| `corvint-receipt-not-stored` | `corvint-tasks` refused the receipt |

The receipt ID is the SHA-256 of the receipt file as `corvint test` wrote it. `receipt put` prints
it as `sha256`, with the stored file as `path`. The stored file is named by its ID, so any SHA-256
tool can check it later, with or without Corvint installed:

```sh
shasum -a 256 "$(git rev-parse --git-common-dir)"/taskman/witness-receipts/*
corvint-tasks receipt audit --witness-receipts
```

The audit counts these receipts in `storedFiles` but does not hash them. It hashes only the
Playwright reports that tickets cite. Pruning the Tasks receipt store deletes receipts that no
ticket cites, so copy the ones you need first.
